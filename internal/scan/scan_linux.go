//go:build linux

package scan

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Listeners returns every listening TCP socket in /proc/net/tcp and
// /proc/net/tcp6, grouped by process and port. A socket whose owner cannot
// be read (another user's process, without root) has PID 0.
func Listeners(ctx context.Context) ([]Listener, error) {
	var socks []procSocket
	for _, f := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		data, err := os.ReadFile(f)
		if err != nil {
			continue // tcp6 is missing when IPv6 is off
		}
		socks = append(socks, parseProcNetTCP(string(data))...)
	}
	if len(socks) == 0 {
		return nil, nil
	}

	// /proc/net/tcp names the socket's inode but not its process. Each
	// process's open sockets are links to "socket:[inode]" in /proc/PID/fd,
	// so the owners are found by reading those links.
	want := map[string]bool{}
	for _, s := range socks {
		want[s.inode] = true
	}
	owner := socketOwners(ctx, want)

	raw := make([]socket, 0, len(socks))
	for _, s := range socks {
		pid := owner[s.inode]
		raw = append(raw, socket{pid: pid, cmd: comm(pid), addr: s.addr, port: s.port})
	}
	ls := group(raw)
	for i := range ls {
		if ls[i].PID == 0 {
			continue
		}
		dir := filepath.Join("/proc", strconv.Itoa(ls[i].PID))
		ls[i].Cwd, _ = os.Readlink(filepath.Join(dir, "cwd"))
		// cmdline separates the arguments with NUL bytes.
		if b, err := os.ReadFile(filepath.Join(dir, "cmdline")); err == nil {
			ls[i].Args = strings.TrimSpace(strings.ReplaceAll(string(b), "\x00", " "))
		}
	}
	return ls, nil
}

// socketOwners maps each wanted socket inode to the PID that holds it, by
// reading the file descriptors of every process it can read.
func socketOwners(ctx context.Context, want map[string]bool) map[string]int {
	owner := map[string]int{}
	procs, _ := os.ReadDir("/proc")
	for _, p := range procs {
		if ctx.Err() != nil {
			break
		}
		pid, err := strconv.Atoi(p.Name())
		if err != nil {
			continue
		}
		fdDir := filepath.Join("/proc", p.Name(), "fd")
		fds, err := os.ReadDir(fdDir)
		if err != nil {
			continue
		}
		for _, fd := range fds {
			link, err := os.Readlink(filepath.Join(fdDir, fd.Name()))
			if err != nil || !strings.HasPrefix(link, "socket:[") {
				continue
			}
			inode := strings.TrimSuffix(strings.TrimPrefix(link, "socket:["), "]")
			if want[inode] {
				if _, seen := owner[inode]; !seen {
					owner[inode] = pid
				}
			}
		}
	}
	return owner
}

// comm is the short process name from /proc/PID/comm, or "" for PID 0 or a
// process that has exited.
func comm(pid int) string {
	if pid == 0 {
		return ""
	}
	b, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "comm"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
