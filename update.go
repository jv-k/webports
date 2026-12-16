package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/jv-k/webports/internal/update"
)

// runUpdate is "webports update": it checks for a newer release and
// installs it with the tool that installed this copy.
//
// It returns 0 when webports is up to date or was updated, 1 when the check
// or the update fails, and 2 for a usage error. The work itself is in
// internal/update; this function parses the flags and prints the result.
func runUpdate(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("webports update", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	dryRun := fs.Bool("dry-run", false, "")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(stdout, "Usage: webports update [--dry-run]\n\nUpdate webports with the tool that installed it: Homebrew, go install,\nor, for a release binary, a checked download that replaces this file.\n--dry-run prints what would happen and changes nothing.")
			return 0
		}
		usageError(stderr, "%v", err)
		return 2
	}
	if fs.NArg() > 0 {
		usageError(stderr, "unexpected argument %q", fs.Arg(0))
		return 2
	}

	// The real path of this binary. Homebrew runs it through a symlink,
	// such as /opt/homebrew/bin/webports, and the install method is
	// detected from the Cellar path behind that link.
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		fmt.Fprintln(stderr, "webports: cannot find the running binary:", err)
		return 1
	}
	base := "https://github.com/" + update.Repo
	if v := os.Getenv("WEBPORTS_UPDATE_URL"); v != "" {
		base = v // for tests of a whole update against a fake release server
	}
	u := &update.Updater{
		Current: versionString(),
		Exe:     exe,
		// Only release builds (Homebrew and the GitHub archives) stamp
		// version; a binary without it came from go install.
		Method:  update.Detect(exe, version != ""),
		GOOS:    runtime.GOOS,
		GOARCH:  runtime.GOARCH,
		BaseURL: base,
		Client:  &http.Client{Timeout: 2 * time.Minute},
		Out:     stdout,
		Run:     update.RunCommand,
	}

	// The same colours as the help screen: bold versions, a faint plan and
	// a green tick.
	p := colorProfile(stdout, false)
	dark := darkBackground(p)
	ld := lipgloss.LightDark(dark)
	strong := lipgloss.NewStyle().Bold(true)
	faint := lipgloss.NewStyle().Foreground(ld(lipgloss.Color("#6B6B76"), lipgloss.Color("#8A8A99")))
	good := lipgloss.NewStyle().Bold(true).Foreground(ld(lipgloss.Color("#047857"), lipgloss.Color("#34D399")))
	say := func(s string) {
		_, _ = io.WriteString(&colorprofile.Writer{Forward: stdout, Profile: p}, s+"\n")
	}

	// Ten minutes is enough for "brew upgrade" or "go install" to build
	// from source on a slow machine.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	latest, err := u.Latest(ctx)
	if err != nil {
		fmt.Fprintln(stderr, "webports:", err)
		return 1
	}
	if !update.Newer(latest, u.Current) {
		say(good.Render("✓") + " webports " + strong.Render(u.Current) + " is the latest release.")
		return 0
	}
	say("webports " + strong.Render(u.Current) + faint.Render(" → ") + strong.Render(latest) +
		faint.Render(" (installed with "+u.Method.String()+")"))
	say(faint.Render("  " + u.Plan(latest)))
	if *dryRun {
		say(faint.Render("Dry run: nothing changed."))
		return 0
	}
	if err := u.Apply(ctx, latest); err != nil {
		fmt.Fprintln(stderr, "webports:", err)
		return 1
	}
	say(good.Render("✓") + " Updated to webports " + strong.Render(latest) + ".")
	return 0
}
