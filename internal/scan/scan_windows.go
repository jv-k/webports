//go:build windows

package scan

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Listeners returns every listening TCP socket on the local machine, grouped by
// process and port. It reads them from the IP Helper API, the tables that
// `netstat -ano` prints, which name each socket's owning PID and, unlike netstat's
// output, do not change with the language of Windows.
//
// The command line and working folder of each process are read from its
// memory. Without Administrator rights, that works for your own processes
// only: the others are listed with their PID and, where Windows allows it,
// their program name.
func Listeners(ctx context.Context) ([]Listener, error) {
	var socks []socket
	for _, af := range []uint32{windows.AF_INET, windows.AF_INET6} {
		b, err := tcpTable(af)
		if err != nil {
			if af == windows.AF_INET6 {
				continue // IPv6 can be turned off
			}
			return nil, err
		}
		if af == windows.AF_INET {
			socks = append(socks, parseTCPTable(b)...)
		} else {
			socks = append(socks, parseTCP6Table(b)...)
		}
	}
	ls := group(socks)
	for i := range ls {
		if ctx.Err() != nil {
			break
		}
		ls[i].Command, ls[i].Args, ls[i].Cwd = processInfo(uint32(ls[i].PID))
	}
	return ls, nil
}

var procGetExtendedTcpTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

// tcpTableOwnerPIDListener is TCP_TABLE_OWNER_PID_LISTENER: listening
// sockets only, each with its owning PID.
const tcpTableOwnerPIDListener = 3

// tcpTable returns the raw listener table for one address family. The
// first call returns the required size; the table can grow between calls,
// so the call is repeated a few times with the size that Windows returns.
func tcpTable(af uint32) ([]byte, error) {
	if err := procGetExtendedTcpTable.Find(); err != nil {
		return nil, fmt.Errorf("listing sockets: %w", err)
	}
	size := uint32(16 << 10)
	for range 5 {
		buf := make([]byte, size)
		r, _, _ := procGetExtendedTcpTable.Call(
			uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)),
			0, // unsorted: group sorts the result
			uintptr(af), tcpTableOwnerPIDListener, 0)
		switch errno := windows.Errno(r); errno {
		case 0:
			return buf, nil
		case windows.ERROR_INSUFFICIENT_BUFFER:
			size += 4 << 10 // room for sockets opened since the last call
		default:
			return nil, fmt.Errorf("listing sockets: GetExtendedTcpTable: %w", errno)
		}
	}
	return nil, errors.New("listing sockets: the socket table kept growing")
}

// processInfo returns a process's program name (without ".exe"), its
// command line and its working folder. Each is "" when it cannot be read.
func processInfo(pid uint32) (command, args, cwd string) {
	switch pid {
	case 0:
		return "", "", ""
	case 4:
		// The kernel. Its sockets belong to http.sys, which serves IIS,
		// WinRM and other services that register a URL with it.
		return "System", "", ""
	}
	// The program name needs only the limited query right, which Windows
	// grants for most processes, even other users'.
	if h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid); err == nil {
		buf := make([]uint16, windows.MAX_LONG_PATH)
		n := uint32(len(buf))
		if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) == nil {
			command = trimExe(filepath.Base(windows.UTF16ToString(buf[:n])))
		}
		_ = windows.CloseHandle(h)
	}
	args, cwd = processParams(pid)
	return command, args, cwd
}

// trimExe removes a ".exe" suffix in any case.
func trimExe(name string) string {
	if strings.EqualFold(filepath.Ext(name), ".exe") {
		return name[:len(name)-len(".exe")]
	}
	return name
}

// Zero values whose field offsets describe the structures read from another
// process. Only their layout is used: the structures themselves are read
// as bytes, because their pointers point into the other process, and a Go
// struct holding them could confuse the garbage collector.
var (
	zeroBasicInfo windows.PROCESS_BASIC_INFORMATION
	zeroPEB       windows.PEB
	zeroParams    windows.RTL_USER_PROCESS_PARAMETERS
	zeroString    windows.NTUnicodeString
)

const ptrSize = unsafe.Sizeof(uintptr(0))

// processParams reads a process's command line and working folder from its
// RTL_USER_PROCESS_PARAMETERS, found through its PEB (process environment
// block). This is how Task Manager and Process Explorer show them; Windows
// has no simpler API for another process's working folder.
func processParams(pid uint32) (args, cwd string) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION|windows.PROCESS_VM_READ, false, pid)
	if err != nil {
		return "", ""
	}
	defer windows.CloseHandle(h)

	info := make([]byte, unsafe.Sizeof(zeroBasicInfo))
	if err := windows.NtQueryInformationProcess(h, windows.ProcessBasicInformation,
		unsafe.Pointer(&info[0]), uint32(len(info)), nil); err != nil {
		return "", ""
	}
	peb := readPtr(info, unsafe.Offsetof(zeroBasicInfo.PebBaseAddress))

	paramsOff := unsafe.Offsetof(zeroPEB.ProcessParameters)
	pebBytes, err := readMemory(h, peb, paramsOff+ptrSize)
	if err != nil {
		return "", ""
	}
	params := readPtr(pebBytes, paramsOff)

	// Read up to the end of CommandLine only: the structure has grown
	// over Windows versions, and an older one may end soon after.
	n := unsafe.Offsetof(zeroParams.CommandLine) + unsafe.Sizeof(zeroString)
	p, err := readMemory(h, params, n)
	if err != nil {
		return "", ""
	}
	args = strings.TrimSpace(readString(h, p, unsafe.Offsetof(zeroParams.CommandLine)))
	// CurrentDirectory starts with its DosPath, such as `C:\code\api\`.
	cwd = readString(h, p, unsafe.Offsetof(zeroParams.CurrentDirectory))
	if len(cwd) > 3 { // keep the backslash of a drive root, such as `C:\`
		cwd = strings.TrimSuffix(cwd, `\`)
	}
	return args, cwd
}

// readString reads the UNICODE_STRING at off in b, whose text is in the
// other process's memory.
func readString(h windows.Handle, b []byte, off uintptr) string {
	length := binary.LittleEndian.Uint16(b[off:]) // in bytes, not characters
	addr := readPtr(b, off+unsafe.Offsetof(zeroString.Buffer))
	if length == 0 || addr == 0 {
		return ""
	}
	raw, err := readMemory(h, addr, uintptr(length))
	if err != nil {
		return ""
	}
	u := make([]uint16, len(raw)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(raw[2*i:])
	}
	return string(utf16.Decode(u))
}

// readMemory copies n bytes at addr in another process.
func readMemory(h windows.Handle, addr, n uintptr) ([]byte, error) {
	if addr == 0 || n == 0 {
		return nil, errors.New("nothing to read")
	}
	b := make([]byte, n)
	var got uintptr
	if err := windows.ReadProcessMemory(h, addr, &b[0], n, &got); err != nil {
		return nil, err
	}
	if got != n {
		return nil, errors.New("short read")
	}
	return b, nil
}

// readPtr reads a pointer-sized value at off in b.
func readPtr(b []byte, off uintptr) uintptr {
	if ptrSize == 8 {
		return uintptr(binary.LittleEndian.Uint64(b[off:]))
	}
	return uintptr(binary.LittleEndian.Uint32(b[off:]))
}
