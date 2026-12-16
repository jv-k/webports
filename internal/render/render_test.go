package render

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
)

func sampleRows() []Row {
	return []Row{
		{Port: "3000", PID: "4242", Kind: "Next.js", URL: "http://localhost:3000", Network: "http://192.168.1.20:3000",
			Title: "Acme Dashboard — Sign in", Dir: "~/Dev/acme/dashboard/.claude/worktrees/feature-login"},
		{Port: "5173", PID: "818", Kind: "Vite", URL: "http://localhost:5173", Dir: "~/Dev/game"},
		{Port: "8443", PID: "77", Kind: "Python http.server", URL: "https://localhost:8443", Title: "日本語のタイトル", Dir: "/"},
	}
}

func lines(s string) []string {
	return strings.Split(strings.TrimRight(s, "\n"), "\n")
}

// Every width from very narrow to very wide gives lines that fit, in plain
// text and in colour, with and without the summary lines.
func TestRenderFitsEveryWidth(t *testing.T) {
	for _, p := range []colorprofile.Profile{colorprofile.NoTTY, colorprofile.TrueColor} {
		for w := 20; w <= 220; w++ {
			var buf bytes.Buffer
			opt := Options{Width: w, Profile: p, Dark: w%2 == 0}
			if err := Render(&buf, sampleRows(), opt); err != nil {
				t.Fatal(err)
			}
			if err := Summary(&buf, 3, 12, opt); err != nil {
				t.Fatal(err)
			}
			for _, l := range lines(buf.String()) {
				if Width(l) > w {
					t.Fatalf("profile %v, width %d: line is %d cells:\n%s", p, w, Width(l), buf.String())
				}
			}
		}
	}
}

func TestSummary(t *testing.T) {
	var buf bytes.Buffer
	_ = Summary(&buf, 1, 2, Options{})
	want := "1 web server, 2 more listening ports hidden (--all)\nStop one with kill <PID>\n"
	if buf.String() != want {
		t.Errorf("Summary = %q, want %q", buf.String(), want)
	}
}

func TestRenderPicksLayouts(t *testing.T) {
	render := func(w int) string {
		var buf bytes.Buffer
		_ = Render(&buf, sampleRows(), Options{Width: w})
		return buf.String()
	}

	wide := render(0)
	for _, h := range []string{"PORT", "PID", "KIND", "URL", "NETWORK", "TITLE", "DIR"} {
		if !strings.Contains(wide, h) {
			t.Errorf("unlimited width lacks %s:\n%s", h, wide)
		}
	}
	if !strings.Contains(wide, "~/Dev/acme/dashboard/.claude/worktrees/feature-login") {
		t.Errorf("unlimited width cut the path:\n%s", wide)
	}

	mid := render(100)
	if strings.Contains(mid, "TITLE") || !strings.Contains(mid, "KIND") || !strings.Contains(mid, "DIR") {
		t.Errorf("width 100 has the wrong columns:\n%s", mid)
	}

	narrow := render(40)
	if strings.Contains(narrow, "╭") {
		t.Errorf("width 40 should list blocks, not a table:\n%s", narrow)
	}
	for _, want := range []string{":3000", "Next.js", "pid 4242", "http://localhost:3000", "http://192.168.1.20:3000"} {
		if !strings.Contains(narrow, want) {
			t.Errorf("width 40 lacks %q:\n%s", want, narrow)
		}
	}
	if !strings.Contains(narrow, "┃") {
		t.Errorf("width 40 cards should have a bar:\n%s", narrow)
	}
	if !strings.Contains(narrow, "…") || !strings.Contains(narrow, "feature-login") {
		t.Errorf("width 40 should cut the path from the left:\n%s", narrow)
	}
}

func TestRenderDropsEmptyColumns(t *testing.T) {
	var buf bytes.Buffer
	_ = Render(&buf, []Row{{Port: "80", PID: "1", Kind: "nginx", URL: "http://localhost:80", Dir: "/"}}, Options{})
	if strings.Contains(buf.String(), "NETWORK") || strings.Contains(buf.String(), "TITLE") {
		t.Errorf("empty columns shown:\n%s", buf.String())
	}
}

func TestRenderCleansControlCharacters(t *testing.T) {
	var buf bytes.Buffer
	rows := []Row{{Port: "80", URL: "http://localhost:80", Title: "evil\x1b[2J\x07title\u202e"}}
	_ = Render(&buf, rows, Options{})
	if strings.ContainsAny(buf.String(), "\x1b\x07\u202e") {
		t.Fatalf("control characters reached the output: %q", buf.String())
	}
}

func TestColorOnlyWhenAsked(t *testing.T) {
	var plain, color bytes.Buffer
	_ = Render(&plain, sampleRows(), Options{Width: 200})
	_ = Render(&color, sampleRows(), Options{Width: 200, Profile: colorprofile.TrueColor})
	if strings.Contains(plain.String(), "\x1b[") {
		t.Error("colour codes without Color")
	}
	if !strings.Contains(color.String(), "\x1b[") {
		t.Error("no colour codes with Color")
	}
}

func TestTrunc(t *testing.T) {
	if got := TruncRight("abcdef", 4); got != "abc…" {
		t.Errorf("TruncRight = %q", got)
	}
	if got := TruncLeft("~/a/b/project", 8); got != "…project" {
		t.Errorf("TruncLeft = %q", got)
	}
	if got := TruncRight("日本語", 4); Width(got) > 4 || got != "日…" {
		t.Errorf("TruncRight wide = %q", got)
	}
	if got := TruncRight("short", 10); got != "short" {
		t.Errorf("TruncRight kept = %q", got)
	}
}

func TestKindsGetDifferentColours(t *testing.T) {
	th := newTheme(true)
	rows := []Row{{Kind: "Node.js"}, {Kind: "Vite"}, {Kind: "Python http.server"}, {Kind: "PHP"}, {Kind: "Vite"}}
	th.assignKinds(rows)
	seen := map[string]string{}
	for _, r := range rows {
		c := fmt.Sprint(th.kindColor(r.Kind))
		if other, ok := seen[c]; ok && other != r.Kind {
			t.Errorf("%s and %s share colour %s", other, r.Kind, c)
		}
		seen[c] = r.Kind
	}
}

func TestDirSplitsWindowsPaths(t *testing.T) {
	th := newTheme(true)
	for _, p := range []string{`~\code\api`, "~/code/api"} {
		if got := th.dir(p); !strings.HasSuffix(got, th.dirBase.Render("api")) {
			t.Errorf("dir(%q) = %q, want the project name in bold at the end", p, got)
		}
	}
}
