package scan

import (
	"bufio"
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
