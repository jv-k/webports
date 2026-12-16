package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jv-k/webports/internal/probe"
	"github.com/jv-k/webports/internal/scan"
)

func TestFlags(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"--version"}, &out, &errOut); code != 0 || !strings.HasPrefix(out.String(), "webports ") {
		t.Errorf("--version: code %d, out %q", code, out.String())
	}
	out.Reset()
	errOut.Reset()
	if code := run([]string{"--nope"}, &out, &errOut); code != 2 || !strings.Contains(errOut.String(), "webports --help") {
		t.Errorf("--nope: code %d, stderr %q", code, errOut.String())
	}
	errOut.Reset()
	if code := run([]string{"extra"}, &out, &errOut); code != 2 || !strings.Contains(errOut.String(), `unexpected argument "extra"`) {
		t.Errorf("extra arg: code %d, stderr %q", code, errOut.String())
	}
	errOut.Reset()
	out.Reset()
	if code := run([]string{"-h"}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "--json") ||
		!strings.Contains(out.String(), "update") || strings.Contains(out.String(), "\x1b[") {
		t.Errorf("-h: code %d, out %q", code, out.String())
	}
	out.Reset()
	if code := run([]string{"update", "--nope"}, &out, &errOut); code != 2 {
		t.Errorf("update --nope: code %d", code)
	}
	if code := run([]string{"update", "-h"}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "--dry-run") {
		t.Errorf("update -h: code %d, out %q", code, out.String())
	}
	errOut.Reset()
	if code := run([]string{"--timeout", "0s"}, &out, &errOut); code != 2 {
		t.Errorf("--timeout 0s: code %d", code)
	}
}

func TestToRow(t *testing.T) {
	// Paths use this OS's separator, as the scan returns them.
	home := filepath.Join(string(filepath.Separator)+"home", "me")
	s := server{
		Listener: scan.Listener{PID: 42, Port: 3000, Addrs: []string{"*"}, Cwd: filepath.Join(home, "app")},
		Result:   probe.Result{HTTP: true, Scheme: "http", Host: "127.0.0.1", Title: "App"},
		Kind:     "Next.js",
	}
	r := toRow(s, home, "192.168.1.9")
	if r.URL != "http://localhost:3000" || r.Network != "http://192.168.1.9:3000" || r.Dir != filepath.Join("~", "app") || r.PID != "42" {
		t.Errorf("row = %+v", r)
	}

	s.Addrs = []string{"::1"}
	s.Host = "::1"
	if r := toRow(s, home, "192.168.1.9"); r.Network != "" || r.URL != "http://localhost:3000" {
		t.Errorf("loopback-only row = %+v", r)
	}

	s.Addrs = []string{"10.0.0.5"}
	s.Host = "10.0.0.5"
	if r := toRow(s, "", ""); r.URL != "http://10.0.0.5:3000" {
		t.Errorf("bound row = %+v", r)
	}

	s.HTTP = false
	s.Host = ""
	if r := toRow(s, "", ""); r.URL != "10.0.0.5:3000" {
		t.Errorf("non-HTTP row = %+v", r)
	}
}

func TestShortPathAndSystem(t *testing.T) {
	if got := shortPath("/home/me", "/home/me"); got != "~" {
		t.Errorf("shortPath home = %q", got)
	}
	if got := shortPath("/home/meadow", "/home/me"); got != "/home/meadow" {
		t.Errorf("shortPath prefix = %q", got)
	}
	if !isSystem("/System/Library/CoreServices/ControlCenter.app/Contents/MacOS/ControlCenter") || isSystem("node server.js") {
		t.Error("isSystem is wrong")
	}
	t.Setenv("SystemRoot", `C:\WINDOWS`)
	for args, want := range map[string]bool{
		`C:\Windows\System32\svchost.exe -k LocalService`: true,
		`"c:\windows\system32\spoolsv.exe"`:               true,
		`"C:\Program Files\nodejs\node.exe" server.js`:    false,
		`C:\WindowsApps\tool.exe`:                         false,
	} {
		if got := isSystem(args); got != want {
			t.Errorf("isSystem(%q) = %v, want %v", args, got, want)
		}
	}
}
