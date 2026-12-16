// Command webports lists the HTTP and HTTPS servers listening on this
// machine: every listening TCP port whose GET / response has a status below
// 400 or an HTML body, with its process, the kind of server, its addresses,
// the page title and the project folder it runs from. The table fits the terminal, down to very
// narrow widths.
//
// A run has four steps, each in its own package:
//
//  1. internal/scan lists the listening TCP sockets and their processes.
//  2. internal/probe sends each port one GET / and records the answer.
//  3. internal/kind names the server, such as "Vite" or "nginx".
//  4. internal/render draws the table, or cards on a narrow terminal.
//
// This file wires the steps together and handles the flags. help.go draws
// the help screen and update.go runs "webports update".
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
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"golang.org/x/term"

	"github.com/jv-k/webports/internal/kind"
	"github.com/jv-k/webports/internal/probe"
	"github.com/jv-k/webports/internal/render"
	"github.com/jv-k/webports/internal/scan"
)

// version is set at build time by the release build. A plain
// "go install ...@vX.Y.Z" reads it from the module's build info instead.
var version = ""

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// config holds the parsed command-line flags.
type config struct {
	all     bool          // --all: list every listener, not only web servers
	json    bool          // --json: print JSON instead of a table
	width   int           // --width: -1 means "use the terminal width"
	timeout time.Duration // --timeout: how long each probe waits for an answer
	noColor bool          // --no-color
	version bool          // --version
}

// errShown is an error that has already been printed.
var errShown = errors.New("usage error")

// parseFlags reads the flags for a listing run. It returns flag.ErrHelp for
// -h or --help, errShown after it has printed a usage error, or nil. Each
// long flag has a short alias registered as a second flag on the same
// variable, as the standard flag package has no aliases of its own.
func parseFlags(args []string, stderr io.Writer) (config, error) {
	var c config
	fs := flag.NewFlagSet("webports", flag.ContinueOnError)
	fs.SetOutput(io.Discard) // errors are printed below, help by run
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
		usageError(stderr, "%v", err)
		return c, errShown
	}
	if fs.NArg() > 0 {
		usageError(stderr, "unexpected argument %q", fs.Arg(0))
		return c, errShown
	}
	if c.timeout <= 0 {
		usageError(stderr, "--timeout must be more than 0")
		return c, errShown
	}
	return c, nil
}

// run is the whole program behind main, with its output streams passed in
// so tests can call it. It returns the exit status: 0 on success, 1 when the
// scan fails, and 2 for a usage error.
func run(args []string, stdout, stderr io.Writer) int {
	// "update" is the only subcommand; everything else is a listing run.
	if len(args) > 0 && args[0] == "update" {
		return runUpdate(args[1:], stdout, stderr)
	}
	cfg, err := parseFlags(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		// The help goes to stdout, styled like a listing, so it can be
		// paged or captured for the README screenshot.
		width := -1
		if cfg.width >= 0 {
			width = cfg.width
		} else {
			width = terminalWidth(stdout, isTerminal(stdout))
		}
		p := colorProfile(stdout, cfg.noColor)
		writeHelp(stdout, width, p, darkBackground(p))
		return 0
	}
	if err != nil {
		return 2
	}
	if cfg.version {
		fmt.Fprintln(stdout, "webports", versionString())
		return 0
	}

	// One deadline for the whole run, so a hung lsof or a slow probe cannot
	// keep webports running for ever.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Steps 1 to 3: find the listeners, probe them and name them.
	listeners, err := scan.Listeners(ctx)
	if err != nil {
		fmt.Fprintln(stderr, "webports:", err)
		return 1
	}
	servers := probeAll(ctx, listeners, cfg.timeout)

	// Keep the web servers: ports that answered with a page, and not the
	// operating system's own. A container or WSL forwarder counts as the
	// user's even from a system folder. --all keeps everything. The hidden
	// ones are only counted, for the summary line.
	shown := servers[:0:0] // a new slice, so appending never overwrites servers
	hidden := 0
	for _, s := range servers {
		if cfg.all || (s.Site() && (!isSystem(s.Args) || kind.Forwarder(s.Args))) {
			shown = append(shown, s)
		} else {
			hidden++
		}
	}

	if cfg.json {
		return writeJSON(stdout, stderr, shown)
	}

	// Step 4: work out the width and colours, then draw.
	tty := isTerminal(stdout)
	width := cfg.width
	if width < 0 {
		width = terminalWidth(stdout, tty)
	}
	opt := render.Options{Width: width, Profile: colorProfile(stdout, cfg.noColor)}
	opt.Dark = darkBackground(opt.Profile)

	if len(shown) == 0 {
		msg := "No web servers found."
		if hidden > 0 {
			msg += fmt.Sprintf(" %d more listening %s; use --all to list %s.",
				hidden, plural(hidden, "port", "ports"), plural(hidden, "it", "them"))
		}
		_ = render.Message(stdout, msg, opt)
		return 0
	}

	home, _ := os.UserHomeDir()
	lan := lanIP()
	rows := make([]render.Row, len(shown))
	for i, s := range shown {
		rows[i] = toRow(s, home, lan)
	}
	if err := render.Render(stdout, rows, opt); err != nil {
		fmt.Fprintln(stderr, "webports:", err)
		return 1
	}
	// The summary is for people: show it on a terminal, or when colour is
	// forced (CLICOLOR_FORCE), but not in plain output piped to a script.
	if tty || opt.Profile > colorprofile.NoTTY {
		_ = render.Summary(stdout, countHTTP(shown), hidden, opt)
	}
	return 0
}

// colorProfile is the colour profile for the output: what the terminal
// supports, or plain text when the output is not a terminal. NO_COLOR and
// --no-color keep bold and italic but drop colour.
func colorProfile(w io.Writer, noColor bool) colorprofile.Profile {
	p := colorprofile.Detect(w, os.Environ())
	if noColor && p > colorprofile.ASCII {
		p = colorprofile.ASCII
	}
	return p
}

// darkBackground reports whether the terminal background is dark.
// WEBPORTS_THEME=light or dark skips the question to the terminal.
func darkBackground(p colorprofile.Profile) bool {
	switch strings.ToLower(os.Getenv("WEBPORTS_THEME")) {
	case "light":
		return false
	case "dark":
		return true
	}
	if p <= colorprofile.ASCII {
		return true // no colour, so the answer does not matter
	}
	return lipgloss.HasDarkBackground(os.Stdin, os.Stdout)
}

// server is one listener with what the probe and detection found.
type server struct {
	scan.Listener
	probe.Result
	Kind string
}

// probeAll probes every listener at once and names each server. A run
// takes about as long as the slowest probe, not the sum of them. Results
// keep the order of ls, which the scan sorted by port.
func probeAll(ctx context.Context, ls []scan.Listener, timeout time.Duration) []server {
	out := make([]server, len(ls))
	ua := "webports/" + versionString() + " (+https://github.com/jv-k/webports)"
	// At most 32 probes at a time, so a machine with hundreds of listeners
	// does not run out of file descriptors.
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

// toRow formats one server for the table. home shortens paths under the
// home folder to "~/..."; pass "" to keep full paths. lan is this machine's
// network address, used for the NETWORK column of a server that listens on
// every interface; pass "" to leave that column out.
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
	// The URL uses the host that answered the probe. "localhost" reads
	// better than a loopback address and works in a browser for both.
	host := s.Host
	if host == "" {
		host = s.DialHosts()[0]
	}
	if host == "127.0.0.1" || host == "::1" {
		host = "localhost"
	}
	hostPort := net.JoinHostPort(host, r.Port)
	// STATUS only shows errors, so the column stays empty, and is dropped,
	// in the default view, where every row answered with a page.
	if s.HTTP && s.Status >= 400 {
		r.Status = strconv.Itoa(s.Status)
	}
	if s.HTTP {
		r.URL = s.Scheme + "://" + hostPort
		if lan != "" && s.Wildcard() {
			r.Network = s.Scheme + "://" + net.JoinHostPort(lan, r.Port)
		}
	} else {
		r.URL = hostPort // not HTTP (--all only): show the address without a scheme
	}
	return r
}

// shortPath writes a path under home as "~/..." ("~\..." on Windows). It
// checks for a separator after home, so /home/meadow does not match a home
// of /home/me. Windows paths compare without case, as Windows does.
func shortPath(p, home string) string {
	if home == "" || len(p) < len(home) {
		return p
	}
	same := p[:len(home)] == home
	if runtime.GOOS == "windows" {
		same = strings.EqualFold(p[:len(home)], home)
	}
	rest := p[len(home):]
	if same && (rest == "" || strings.HasPrefix(rest, string(filepath.Separator))) {
		return "~" + rest
	}
	return p
}

// jsonServer is one entry of the --json output. Its field names are part
// of the command's interface: rename one only in a major release.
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

// writeJSON prints the servers as a JSON array. Unlike the table, it keeps
// full paths and the full command line, for scripts.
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
	enc.SetEscapeHTML(false) // keep "&" in page titles as it is, not \u0026
	if err := enc.Encode(out); err != nil {
		fmt.Fprintln(stderr, "webports:", err)
		return 1
	}
	return 0
}

// systemDirs hold the operating system's own programs. Their web servers,
// such as AirPlay on macOS or CUPS on Linux, are hidden unless --all is set.
var systemDirs = []string{"/System/", "/usr/libexec/", "/usr/sbin/", "/sbin/", "/Library/Apple/"}

// isSystem reports whether a command line starts with a program from one
// of the systemDirs, or on Windows from the Windows folder, such as
// C:\Windows\System32\svchost.exe. Windows quotes a path with spaces and
// ignores case, so the check does too.
func isSystem(args string) bool {
	if hasAnyPrefix(args, systemDirs) {
		return true
	}
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	prog := strings.ToLower(strings.TrimPrefix(args, `"`))
	return strings.HasPrefix(prog, strings.ToLower(root)+`\`)
}

// countHTTP counts the servers that answered HTTP. With --all, the list
// can hold other listeners too.
func countHTTP(ss []server) int {
	n := 0
	for _, s := range ss {
		if s.HTTP {
			n++
		}
	}
	return n
}

// plural picks the singular or plural form of a word for a count.
func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// isTerminal reports whether w is a terminal. A writer that is not an
// *os.File, such as a test buffer, never is.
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
	// Name prefixes of interfaces that are not the machine's own network:
	// loopback, VPN tunnels, container and VM bridges, Apple's peer-to-peer
	// links (awdl, llw), mesh VPNs (zt, tailscale, wg) and, on Windows, the
	// Hyper-V switches of WSL and Docker (vEthernet).
	skip := []string{"lo", "utun", "bridge", "docker", "br-", "veth", "vmnet", "vboxnet",
		"awdl", "llw", "anpi", "ap", "gif", "stf", "tun", "tap", "zt", "tailscale", "wg", "virbr", "cni", "flannel",
		"vEthernet", "Tailscale", "ZeroTier"}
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

// ifaceRank prefers the usual names of wired and Wi-Fi interfaces: macOS
// and Linux names, then the Windows defaults "Ethernet" and "Wi-Fi". Names
// of three letters or fewer also match as prefixes, such as en5 or wlp2s0.
func ifaceRank(name string) int {
	for i, p := range []string{"en0", "en1", "eth0", "wlan0", "Ethernet", "Wi-Fi", "en", "eth", "wl"} {
		if name == p || (len(p) <= 3 && strings.HasPrefix(name, p)) {
			return i
		}
	}
	return 50
}

// hasAnyPrefix reports whether s starts with any of the prefixes.
func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// versionString is the version to print, without a "v": the one stamped by
// the release build, then the module version that "go install pkg@vX.Y.Z"
// records, then "dev" for a local build.
func versionString() string {
	if version != "" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return strings.TrimPrefix(bi.Main.Version, "v")
	}
	return "dev"
}
