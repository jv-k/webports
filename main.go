// Command webports lists the web servers running on this machine: every
// listening TCP port that answers HTTP or HTTPS, with its process, the kind
// of server, its addresses, the page title and the project folder it runs
// from. The table fits the terminal, down to very narrow widths.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/term"

	"github.com/jv-k/webports/internal/kind"
	"github.com/jv-k/webports/internal/probe"
	"github.com/jv-k/webports/internal/render"
	"github.com/jv-k/webports/internal/scan"
)

// version is set at build time by the release build. A plain
// "go install ...@vX.Y.Z" reads it from the module's build info instead.
var version = ""

const usage = `webports lists the web servers running on this machine.

It finds every listening TCP port, sends each one a GET / request, and keeps
the ports that answer HTTP or HTTPS. Each row shows the port, the process ID,
the kind of server, its local and network addresses, the page title and the
folder the server runs from. The table fits the terminal width.

Usage:
  webports [flags]

Flags:
  -a, --all            also list ports that do not answer HTTP, and the web
                       servers that are part of the operating system
      --json           print JSON instead of a table
  -w, --width N        lay out for N columns (0 means no limit); the default
                       is the terminal width, or no limit when piped
  -t, --timeout D      time to wait for each port to answer (default 800ms)
      --no-color       print without colour (NO_COLOR also turns it off)
  -v, --version        print the version
  -h, --help           print this help

Without root, webports sees only your own processes. Run it with sudo to see
servers that other users run.
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

type config struct {
	all     bool
	json    bool
	width   int
	timeout time.Duration
	noColor bool
	version bool
}

// errShown is a flag error that has already been printed with the usage.
var errShown = errors.New("usage error")

func parseFlags(args []string, stderr io.Writer) (config, error) {
	var c config
	fs := flag.NewFlagSet("webports", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usage) }
	fs.BoolVar(&c.all, "all", false, "")
	fs.BoolVar(&c.all, "a", false, "")
	fs.BoolVar(&c.json, "json", false, "")
	fs.IntVar(&c.width, "width", -1, "")
	fs.IntVar(&c.width, "w", -1, "")
	fs.DurationVar(&c.timeout, "timeout", 800*time.Millisecond, "")
	fs.DurationVar(&c.timeout, "t", 800*time.Millisecond, "")
	fs.BoolVar(&c.noColor, "no-color", false, "")
	fs.BoolVar(&c.version, "version", false, "")
	fs.BoolVar(&c.version, "v", false, "")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return c, err
		}
		return c, errShown // the flag package printed the error and the usage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "webports: unexpected argument %q\n\n", fs.Arg(0))
		fs.Usage()
		return c, errShown
	}
	if c.timeout <= 0 {
		return c, errors.New("--timeout must be more than 0")
	}
	return c, nil
}

func run(args []string, stdout, stderr io.Writer) int {
	cfg, err := parseFlags(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		if !errors.Is(err, errShown) {
			fmt.Fprintln(stderr, "webports:", err)
		}
		return 2
	}
	if cfg.version {
		fmt.Fprintln(stdout, "webports", versionString())
		return 0
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	listeners, err := scan.Listeners(ctx)
	if err != nil {
		fmt.Fprintln(stderr, "webports:", err)
		return 1
	}
	servers := probeAll(ctx, listeners, cfg.timeout)

	shown := servers[:0:0]
	hidden := 0
	for _, s := range servers {
		if cfg.all || (s.HTTP && !isSystem(s.Args)) {
			shown = append(shown, s)
		} else {
			hidden++
		}
	}

	if cfg.json {
		return writeJSON(stdout, stderr, shown)
	}

	tty := isTerminal(stdout)
	width := cfg.width
	if width < 0 {
		width = terminalWidth(stdout, tty)
	}
	color := tty && !cfg.noColor && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
	dim := func(s string) string {
		if color {
			return "\x1b[2m" + s + "\x1b[0m"
		}
		return s
	}

	if len(shown) == 0 {
		msg := "No web servers found."
		if hidden > 0 {
			msg += fmt.Sprintf(" %d more listening %s; use --all to list %s.",
				hidden, plural(hidden, "port", "ports"), plural(hidden, "it", "them"))
		}
		fmt.Fprintln(stdout, render.Fit(msg, width))
		return 0
	}

	home, _ := os.UserHomeDir()
	lan := lanIP()
	rows := make([]render.Row, len(shown))
	for i, s := range shown {
		rows[i] = toRow(s, home, lan)
	}
	if err := render.Render(stdout, rows, render.Options{Width: width, Color: color}); err != nil {
		fmt.Fprintln(stderr, "webports:", err)
		return 1
	}
	if tty {
		summary := fmt.Sprintf("%d web %s.", countHTTP(shown), plural(countHTTP(shown), "server", "servers"))
		if hidden > 0 {
			summary += fmt.Sprintf(" %d more listening %s not shown; --all lists %s.",
				hidden, plural(hidden, "port", "ports"), plural(hidden, "it", "them"))
		}
		fmt.Fprintln(stdout, dim(render.Fit(summary, width)))
		fmt.Fprintln(stdout, dim(render.Fit("Stop one with: kill <PID>", width)))
	}
	return 0
}

// server is one listener with what the probe and detection found.
type server struct {
	scan.Listener
	probe.Result
	Kind string
}

func probeAll(ctx context.Context, ls []scan.Listener, timeout time.Duration) []server {
	out := make([]server, len(ls))
	ua := "webports/" + versionString() + " (+https://github.com/jv-k/webports)"
	sem := make(chan struct{}, 32)
	var wg sync.WaitGroup
	for i, l := range ls {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			res := probe.Probe(ctx, l.DialHosts(), l.Port, timeout, ua)
			if res.TimedOut && kind.Framework(l.Args) {
				// A known dev server that is busy, for example building
				// the page on its first request. It is a web server.
				res.HTTP, res.Scheme = true, "http"
			}
			out[i] = server{
				Listener: l,
				Result:   res,
				Kind: kind.Detect(kind.Input{
					Command: l.Command, Args: l.Args, Server: res.Server, PoweredBy: res.PoweredBy,
				}),
			}
		}()
	}
	wg.Wait()
	return out
}

func toRow(s server, home, lan string) render.Row {
	r := render.Row{
		Port:  strconv.Itoa(s.Port),
		Kind:  s.Kind,
		Title: s.Title,
		Dir:   shortPath(s.Cwd, home),
	}
	if s.PID != 0 {
		r.PID = strconv.Itoa(s.PID)
	}
	host := s.Host
	if host == "" {
		host = s.DialHosts()[0]
	}
	if host == "127.0.0.1" || host == "::1" {
		host = "localhost"
	}
	hostPort := net.JoinHostPort(host, r.Port)
	if s.HTTP {
		r.URL = s.Scheme + "://" + hostPort
		if lan != "" && s.Wildcard() {
			r.Network = s.Scheme + "://" + net.JoinHostPort(lan, r.Port)
		}
	} else {
		r.URL = hostPort
	}
	return r
}

func shortPath(p, home string) string {
	if home != "" && (p == home || strings.HasPrefix(p, home+"/")) {
		return "~" + p[len(home):]
	}
	return p
}

type jsonServer struct {
	Port      int      `json:"port"`
	PID       int      `json:"pid,omitempty"`
	Kind      string   `json:"kind,omitempty"`
	HTTP      bool     `json:"http"`
	URL       string   `json:"url,omitempty"`
	Network   string   `json:"network_url,omitempty"`
	Status    int      `json:"status,omitempty"`
	Server    string   `json:"server,omitempty"`
	Title     string   `json:"title,omitempty"`
	Dir       string   `json:"dir,omitempty"`
	Command   string   `json:"command,omitempty"`
	Args      string   `json:"args,omitempty"`
	Addresses []string `json:"addresses"`
}

func writeJSON(stdout, stderr io.Writer, servers []server) int {
	lan := lanIP()
	out := make([]jsonServer, len(servers))
	for i, s := range servers {
		row := toRow(s, "", lan)
		out[i] = jsonServer{
			Port: s.Port, PID: s.PID, Kind: s.Kind, HTTP: s.HTTP, Status: s.Status,
			Server: s.Server, Title: s.Title, Dir: s.Cwd, Command: s.Command, Args: s.Args,
			Addresses: s.Addrs, Network: row.Network,
		}
		if s.HTTP {
			out[i].URL = row.URL
		}
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(out); err != nil {
		fmt.Fprintln(stderr, "webports:", err)
		return 1
	}
	return 0
}

// systemDirs hold the operating system's own programs. Their web servers,
// such as AirPlay on macOS or CUPS on Linux, are hidden unless --all is set.
var systemDirs = []string{"/System/", "/usr/libexec/", "/usr/sbin/", "/sbin/", "/Library/Apple/"}

func isSystem(args string) bool {
	return hasAnyPrefix(args, systemDirs)
}

func countHTTP(ss []server) int {
	n := 0
	for _, s := range ss {
		if s.HTTP {
			n++
		}
	}
	return n
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

// terminalWidth is the width to lay out for: the terminal's width, then
// $COLUMNS, then no limit, which suits output sent to a pipe or a file.
func terminalWidth(w io.Writer, tty bool) int {
	if tty {
		if f, ok := w.(*os.File); ok {
			if cols, _, err := term.GetSize(int(f.Fd())); err == nil && cols > 0 {
				return cols
			}
		}
	}
	if n, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && n > 0 {
		return n
	}
	return 0
}

// lanIP returns this machine's private IPv4 address on its main network
// interface, or "" if it has none. Virtual interfaces for VPNs, containers
// and VMs are skipped.
func lanIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	skip := []string{"lo", "utun", "bridge", "docker", "br-", "veth", "vmnet", "vboxnet",
		"awdl", "llw", "anpi", "ap", "gif", "stf", "tun", "tap", "zt", "tailscale", "wg", "virbr", "cni", "flannel"}
	var best string
	bestRank := 99
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 || hasAnyPrefix(ifc.Name, skip) {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipn.IP.To4()
			if ip == nil || !ip.IsPrivate() {
				continue
			}
			rank := ifaceRank(ifc.Name)
			if rank < bestRank {
				best, bestRank = ip.String(), rank
			}
		}
	}
	return best
}

// ifaceRank prefers the usual names of wired and Wi-Fi interfaces.
func ifaceRank(name string) int {
	for i, p := range []string{"en0", "en1", "eth0", "wlan0", "en", "eth", "wl"} {
		if name == p || (len(p) <= 3 && strings.HasPrefix(name, p)) {
			return i
		}
	}
	return 50
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

func versionString() string {
	if version != "" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return strings.TrimPrefix(bi.Main.Version, "v")
	}
	return "dev"
}
