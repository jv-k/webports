package scan

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"net"
	"strconv"
	"strings"
)

// parseLsofListen reads the output of
//
//	lsof -nP -iTCP -sTCP:LISTEN -Fpctn
//
// Each process starts with a "p<pid>" line and a "c<command>" line. Each of
// its open files then has an "f<fd>" line, a "t<type>" line (IPv4 or IPv6)
// and an "n<address>" line.
func parseLsofListen(out string) []socket {
	var socks []socket
	var pid int
	var cmd, typ string
	sc := bufio.NewScanner(strings.NewReader(out))
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			continue
		}
		v := line[1:]
		switch line[0] {
		case 'p':
			pid, _ = strconv.Atoi(v)
			cmd, typ = "", ""
		case 'c':
			cmd = v
		case 'f':
			typ = ""
		case 't':
			typ = v
		case 'n':
			// A listening socket has no "->" peer part, but guard anyway.
			if strings.Contains(v, "->") {
				continue
			}
			host, port, ok := splitHostPort(v)
			if !ok {
				continue
			}
			if host == "*" && typ == "IPv6" {
				host = "::"
			}
			socks = append(socks, socket{pid: pid, cmd: cmd, addr: host, port: port})
		}
	}
	return socks
}

// parseLsofCwd reads the output of "lsof -a -p <pids> -d cwd -Fpn" into a
// map from PID to working directory.
func parseLsofCwd(out string) map[int]string {
	m := map[int]string{}
	var pid int
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		switch line[0] {
		case 'p':
			pid, _ = strconv.Atoi(line[1:])
		case 'n':
			if pid != 0 {
				m[pid] = line[1:]
			}
		}
	}
	return m
}

// parsePS reads the output of "ps -ww -o pid=,command= -p <pids>" into a
// map from PID to full command line.
func parsePS(out string) map[int]string {
	m := map[int]string{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		f := strings.SplitN(line, " ", 2)
		pid, err := strconv.Atoi(f[0])
		if err != nil {
			continue
		}
		if len(f) == 2 {
			m[pid] = strings.TrimSpace(f[1])
		}
	}
	return m
}

// procSocket is one listening row of /proc/net/tcp or /proc/net/tcp6.
type procSocket struct {
	addr  string
	port  int
	inode string
}

// tcpListen is the state code of a listening socket in /proc/net/tcp.
const tcpListen = "0A"

// parseProcNetTCP reads /proc/net/tcp or /proc/net/tcp6 and returns the
// sockets in the listening state.
func parseProcNetTCP(data string) []procSocket {
	var out []procSocket
	lines := strings.Split(data, "\n")
	for _, line := range lines[min(1, len(lines)):] { // the first line is a header
		f := strings.Fields(line)
		if len(f) < 10 || f[3] != tcpListen {
			continue
		}
		hexIP, hexPort, ok := strings.Cut(f[1], ":")
		if !ok {
			continue
		}
		port, err := strconv.ParseUint(hexPort, 16, 16)
		if err != nil || port == 0 {
			continue
		}
		ip, ok := decodeProcIP(hexIP)
		if !ok {
			continue
		}
		addr := ip.String()
		if ip.IsUnspecified() {
			if ip.To4() != nil {
				addr = "0.0.0.0"
			} else {
				addr = "::"
			}
		}
		out = append(out, procSocket{addr: addr, port: int(port), inode: f[9]})
	}
	return out
}

// decodeProcIP decodes an address from /proc/net/tcp. The kernel prints each
// 32-bit word of the address in host byte order, which is little-endian on
// the machines Linux runs on today, so each 4-byte group is reversed.
func decodeProcIP(s string) (net.IP, bool) {
	b, err := hex.DecodeString(s)
	if err != nil || (len(b) != 4 && len(b) != 16) {
		return nil, false
	}
	for i := 0; i < len(b); i += 4 {
		b[i], b[i+1], b[i+2], b[i+3] = b[i+3], b[i+2], b[i+1], b[i]
	}
	ip := net.IP(b)
	if v4 := ip.To4(); v4 != nil && len(b) == 16 && !ip.IsUnspecified() {
		// An IPv4-mapped IPv6 address such as ::ffff:127.0.0.1.
		return v4, true
	}
	return ip, true
}

// The Windows parsers below read the tables that GetExtendedTcpTable fills
// with TCP_TABLE_OWNER_PID_LISTENER. They are here, not in scan_windows.go,
// so their tests run on every platform. Windows runs only on little-endian
// machines, so the DWORD fields are little-endian; addresses and ports are
// in network byte order, as in the sockets API.

// mibTCPStateListen is MIB_TCP_STATE_LISTEN.
const mibTCPStateListen = 2

// parseTCPTable reads a MIB_TCPTABLE_OWNER_PID: a DWORD row count, then
// rows of MIB_TCPROW_OWNER_PID, six DWORDs each: state, local address,
// local port, remote address, remote port and owning PID.
func parseTCPTable(b []byte) []socket {
	const rowSize = 24
	return parseTable(b, rowSize, func(r []byte) (socket, bool) {
		return socket{
			pid:  int(binary.LittleEndian.Uint32(r[20:24])),
			addr: tableAddr(net.IP(r[4:8])),
			port: tablePort(r[8:12]),
		}, binary.LittleEndian.Uint32(r[0:4]) == mibTCPStateListen
	})
}

// parseTCP6Table reads a MIB_TCP6TABLE_OWNER_PID. Each MIB_TCP6ROW_OWNER_PID
// is the local address (16 bytes), its scope ID, the local port, the remote
// address, its scope ID, the remote port, the state and the owning PID.
func parseTCP6Table(b []byte) []socket {
	const rowSize = 56
	return parseTable(b, rowSize, func(r []byte) (socket, bool) {
		return socket{
			pid:  int(binary.LittleEndian.Uint32(r[52:56])),
			addr: tableAddr(net.IP(r[0:16])),
			port: tablePort(r[20:24]),
		}, binary.LittleEndian.Uint32(r[48:52]) == mibTCPStateListen
	})
}

// parseTable walks the rows of a table that starts with a DWORD row count.
// It stops at the end of b, so a short or corrupt table cannot be read past
// its end.
func parseTable(b []byte, rowSize int, row func([]byte) (socket, bool)) []socket {
	if len(b) < 4 {
		return nil
	}
	n := int(binary.LittleEndian.Uint32(b))
	var out []socket
	for i := 0; i < n; i++ {
		off := 4 + i*rowSize
		if off+rowSize > len(b) {
			break
		}
		if s, ok := row(b[off : off+rowSize]); ok && s.port > 0 {
			out = append(out, s)
		}
	}
	return out
}

// tablePort reads a port from a DWORD whose low 16 bits hold it in network
// byte order: the first two bytes in memory, big-endian.
func tablePort(b []byte) int { return int(binary.BigEndian.Uint16(b[0:2])) }

// tableAddr writes an address the way splitHostPort does, so the listeners
// of every platform look the same: "0.0.0.0" and "::" for every interface.
func tableAddr(ip net.IP) string {
	if ip.IsUnspecified() {
		if ip.To4() != nil && len(ip) == net.IPv4len {
			return "0.0.0.0"
		}
		return "::"
	}
	return ip.String()
}
