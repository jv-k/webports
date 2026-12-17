// Package scan finds the TCP sockets on the local machine that are listening for
// connections, and the process behind each one.
//
// Each platform has its own Listeners: scan_lsof.go runs lsof and ps on
// macOS and the BSDs, scan_linux.go reads /proc without running anything,
// and scan_windows.go returns an error. parse.go holds the parsers, which
// build on every platform so their tests run everywhere.
package scan

import (
	"net"
	"sort"
	"strconv"
	"strings"
)

// Listener is one process listening on one TCP port. A process that listens
// on the same port over IPv4 and IPv6 is still one Listener, with both
// addresses in Addrs.
type Listener struct {
	PID     int      // 0 when the owner cannot be read (another user's process)
	Port    int      // the TCP port
	Addrs   []string // listen addresses, such as "127.0.0.1", "::1" or "*"
	Command string   // short process name
	Args    string   // full command line, when it can be read
	Cwd     string   // working directory, when it can be read
}

// Wildcard reports whether the listener accepts connections on every
// interface, so other machines on the network can reach it too.
func (l Listener) Wildcard() bool {
	for _, a := range l.Addrs {
		if isWildcard(a) {
			return true
		}
	}
	return false
}

// DialHosts lists the hosts to try, in order, when probing the listener:
// IPv4 loopback, then IPv6 loopback, then any address the socket is bound
// to. A probe uses the first host that accepts the connection.
func (l Listener) DialHosts() []string {
	var v4, v6 bool
	var others []string
	for _, a := range l.Addrs {
		switch {
		case a == "*" || a == "0.0.0.0" || strings.HasPrefix(a, "127."):
			v4 = true
		case a == "::" || a == "::1":
			v6 = true
		default:
			others = append(others, a)
		}
	}
	var out []string
	if v4 {
		out = append(out, "127.0.0.1")
	}
	if v6 {
		out = append(out, "::1")
	}
	out = append(out, others...)
	if len(out) == 0 {
		out = []string{"127.0.0.1", "::1"}
	}
	return out
}

// isWildcard reports whether a listen address means "every interface".
func isWildcard(a string) bool {
	return a == "*" || a == "0.0.0.0" || a == "::"
}

// socket is one raw listening socket before sockets are grouped.
type socket struct {
	pid  int
	cmd  string
	addr string
	port int
}

// group merges sockets that share a process and a port, and sorts the result
// by port, then by PID.
func group(socks []socket) []Listener {
	type key struct{ pid, port int }
	idx := map[key]int{}
	var out []Listener
	for _, s := range socks {
		k := key{s.pid, s.port}
		i, ok := idx[k]
		if !ok {
			idx[k] = len(out)
			out = append(out, Listener{PID: s.pid, Port: s.port, Command: s.cmd})
			i = len(out) - 1
		}
		if !contains(out[i].Addrs, s.addr) {
			out[i].Addrs = append(out[i].Addrs, s.addr)
		}
	}
	sort.SliceStable(out, func(a, b int) bool {
		if out[a].Port != out[b].Port {
			return out[a].Port < out[b].Port
		}
		return out[a].PID < out[b].PID
	})
	return out
}

// contains reports whether list holds s.
func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// splitHostPort splits a listen address such as "*:3000", "127.0.0.1:80",
// "[::1]:5173" or "[::]:8080" into its host and port. IPv6 hosts come back
// without brackets.
func splitHostPort(s string) (string, int, bool) {
	i := strings.LastIndexByte(s, ':')
	if i < 0 {
		return "", 0, false
	}
	port, err := strconv.Atoi(s[i+1:])
	if err != nil || port <= 0 || port > 65535 {
		return "", 0, false
	}
	host := strings.TrimSuffix(strings.TrimPrefix(s[:i], "["), "]")
	if host == "" {
		host = "*"
	}
	// Drop an IPv6 zone such as fe80::1%lo0: it is not needed to tell
	// listeners apart, and the dial host only uses loopback addresses.
	if ip := net.ParseIP(strings.SplitN(host, "%", 2)[0]); ip != nil && ip.IsUnspecified() {
		if ip.To4() != nil {
			host = "0.0.0.0"
		} else {
			host = "::"
		}
	}
	return host, port, true
}
