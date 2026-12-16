package scan

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestListenersFindsThisProcess runs the real scan for this platform: lsof
// on macOS, /proc on Linux, the IP Helper API and process memory on Windows.
// It opens a listener and checks that the scan finds it, with this
// process's PID, program, command line and working folder.
func TestListenersFindsThisProcess(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	ls, err := Listeners(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var me *Listener
	for i := range ls {
		if ls[i].Port == port && ls[i].PID == os.Getpid() {
			me = &ls[i]
		}
	}
	if me == nil {
		t.Fatalf("port %d of PID %d not found in %d listeners", port, os.Getpid(), len(ls))
	}
	if !strings.Contains(me.Addrs[0], "127.0.0.1") {
		t.Errorf("Addrs = %v, want 127.0.0.1", me.Addrs)
	}
	// The test binary is scan.test (scan.test.exe on Windows). lsof and
	// /proc/PID/comm may cut a long name, so only its start is checked.
	if !strings.HasPrefix(me.Command, "scan") {
		t.Errorf("Command = %q, want the test binary", me.Command)
	}
	if !strings.Contains(me.Args, "scan.test") {
		t.Errorf("Args = %q, want the test binary's command line", me.Args)
	}
	wd, _ := os.Getwd()
	if !samePath(me.Cwd, wd) {
		t.Errorf("Cwd = %q, want %q", me.Cwd, wd)
	}
}

// samePath compares two paths after resolving symlinks, such as /var and
// /private/var on macOS, and without case on Windows.
func samePath(a, b string) bool {
	if ra, err := filepath.EvalSymlinks(a); err == nil {
		a = ra
	}
	if rb, err := filepath.EvalSymlinks(b); err == nil {
		b = rb
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}
