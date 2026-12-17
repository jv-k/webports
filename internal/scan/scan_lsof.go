//go:build !linux && !windows

package scan

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// Listeners returns every listening TCP socket that lsof reports, grouped by
// process and port. Without root, lsof reports only the current user's
// processes.
func Listeners(ctx context.Context) ([]Listener, error) {
	out, err := run(ctx, "lsof", "-nP", "-iTCP", "-sTCP:LISTEN", "-Fpctn")
	if err != nil {
		return nil, err
	}
	ls := group(parseLsofListen(out))
	if len(ls) == 0 {
		return ls, nil
	}

	// One more lsof and one ps for all the processes together, not one per
	// process, so the scan stays fast with many listeners.
	pids := pidList(ls)
	// Both lookups are best effort: a process can exit between the calls.
	cwdOut, _ := run(ctx, "lsof", "-a", "-p", pids, "-d", "cwd", "-Fpn")
	psOut, _ := run(ctx, "ps", "-ww", "-o", "pid=,command=", "-p", pids)
	cwds, args := parseLsofCwd(cwdOut), parsePS(psOut)
	for i := range ls {
		ls[i].Cwd = cwds[ls[i].PID]
		ls[i].Args = args[ls[i].PID]
	}
	return ls, nil
}

// pidList is the listeners' PIDs as a comma-separated list for lsof -p and
// ps -p, each PID once. PID 0 (owner unknown) is left out.
func pidList(ls []Listener) string {
	seen := map[int]bool{}
	var b strings.Builder
	for _, l := range ls {
		if l.PID == 0 || seen[l.PID] {
			continue
		}
		seen[l.PID] = true
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.Itoa(l.PID))
	}
	return b.String()
}

// run runs a command and returns its standard output. lsof exits with
// status 1 when nothing matches, so that status with no error output counts
// as an empty result.
func run(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 1 && strings.TrimSpace(stderr.String()) == "" {
			return string(out), nil
		}
		if errors.Is(err, exec.ErrNotFound) {
			return "", fmt.Errorf("%s is not installed: webports needs it to list listening sockets", name)
		}
		// lsof can print warnings and still succeed for the files it read.
		if len(out) > 0 {
			return string(out), nil
		}
		return "", fmt.Errorf("%s: %v: %s", name, err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}
