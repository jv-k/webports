// Package update moves webports to its latest release, with the tool that
// installed it.
//
// A Homebrew install is upgraded with brew, and a "go install" is upgraded
// with go. A binary from the releases page is replaced in place: the new
// archive is downloaded, checked against the release's checksums.txt, and
// its binary is renamed over the running one. On Windows, which keeps a
// running program's file locked, the running binary is first renamed out
// of the way to webports.exe.old.
package update

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// Repo is the GitHub repository that publishes the releases.
const Repo = "jv-k/webports"

// Method is how this copy of webports was installed.
type Method int

const (
	Binary    Method = iota // a binary from the releases page
	Homebrew                // brew install jv-k/tap/webports
	GoInstall               // go install github.com/jv-k/webports@latest
)

// String names the method for the update message, as in "installed with
// Homebrew".
func (m Method) String() string {
	switch m {
	case Homebrew:
		return "Homebrew"
	case GoInstall:
		return "go install"
	default:
		return "release binary"
	}
}

// Updater holds what an update needs. Set every field: the zero value has
// no client, base URL or command runner.
type Updater struct {
	Current string // the running version, such as "0.2.0", or "dev"
	Exe     string // path of the running binary, symlinks resolved
	Method  Method
	GOOS    string
	GOARCH  string
	BaseURL string // https://github.com/jv-k/webports, or a test server
	Client  *http.Client
	Out     io.Writer
	// Run runs an upgrade command such as brew. Tests replace it.
	Run func(ctx context.Context, name string, args ...string) error
}

// Detect works out how the running binary was installed, from its path with
// symlinks resolved. Homebrew keeps every formula under a Cellar folder, on
// macOS and on Linux. stamped is true when the build set main.version, which
// the release and Homebrew builds do and "go install" does not.
func Detect(exe string, stamped bool) Method {
	switch {
	case strings.Contains(exe, "/Cellar/webports/"):
		return Homebrew
	case !stamped:
		return GoInstall
	}
	return Binary
}

// Latest returns the newest release's version, without the "v", from the
// Location header of GitHub's /releases/latest redirect. This needs no API token and does
// not count against the API rate limit.
func (u *Updater) Latest(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, u.BaseURL+"/releases/latest", nil)
	if err != nil {
		return "", err
	}
	// A copy of the client that stops at the redirect, so its Location
	// can be read; the shared client is left as it is.
	client := *u.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("checking for a new release: %w", err)
	}
	resp.Body.Close()
	loc := resp.Header.Get("Location")
	i := strings.LastIndex(loc, "/tag/")
	if resp.StatusCode/100 != 3 || i < 0 {
		return "", fmt.Errorf("checking for a new release: no release found (HTTP %d)", resp.StatusCode)
	}
	return strings.TrimPrefix(loc[i+len("/tag/"):], "v"), nil
}

// Newer reports whether version a is newer than version b. Both are
// X.Y.Z without a "v". A version that does not parse, such as "dev", is
// older than any release.
func Newer(a, b string) bool {
	pa, okA := parse(a)
	pb, okB := parse(b)
	if !okA {
		return false
	}
	if !okB {
		return true
	}
	for i := range pa {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return false
}

// parse splits "X.Y.Z" (an optional "v", pre-release suffix and build
// metadata are ignored) into its three numbers.
func parse(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimPrefix(v, "v")
	v, _, _ = strings.Cut(v, "+") // drop build metadata, such as +dirty
	v, _, _ = strings.Cut(v, "-") // drop a pre-release suffix
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// Plan says what Apply will do, in one line.
func (u *Updater) Plan(latest string) string {
	switch u.Method {
	case Homebrew:
		return "brew upgrade jv-k/tap/webports"
	case GoInstall:
		return "go install github.com/" + Repo + "@v" + latest
	default:
		return fmt.Sprintf("download %s and replace %s", u.asset(latest), u.Exe)
	}
}

// Apply installs the given version. brew and go print their own progress
// through Run; the download path prints nothing until it is done.
func (u *Updater) Apply(ctx context.Context, latest string) error {
	switch u.Method {
	case Homebrew:
		return u.Run(ctx, "brew", "upgrade", "jv-k/tap/webports")
	case GoInstall:
		return u.Run(ctx, "go", "install", "github.com/"+Repo+"@v"+latest)
	default:
		return u.replace(ctx, latest)
	}
}

// asset is the file name of the release archive for this platform, as
// .goreleaser.yaml names it: a .zip for Windows, a .tar.gz for the others.
func (u *Updater) asset(version string) string {
	ext := ".tar.gz"
	if u.GOOS == "windows" {
		ext = ".zip"
	}
	return fmt.Sprintf("webports_%s_%s_%s%s", version, u.GOOS, u.GOARCH, ext)
}

// binary is the name of the program file in the archive.
func (u *Updater) binary() string {
	if u.GOOS == "windows" {
		return "webports.exe"
	}
	return "webports"
}

// replace downloads the release archive for this platform, checks its
// SHA-256 against checksums.txt, and renames its binary over the running
// one. The new file is written beside the old one first, so a failure at
// any step leaves the old binary as it was.
func (u *Updater) replace(ctx context.Context, version string) error {
	base := u.BaseURL + "/releases/download/v" + version + "/"
	name := u.asset(version)

	sums, err := u.get(ctx, base+"checksums.txt")
	if err != nil {
		return err
	}
	want, err := checksumFor(sums, name)
	if err != nil {
		return err
	}
	archive, err := u.get(ctx, base+name)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(archive)
	if got := hex.EncodeToString(sum[:]); got != want {
		return fmt.Errorf("%s: checksum %s does not match checksums.txt (%s)", name, got, want)
	}
	bin, err := extract(archive, name, u.binary())
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	// The temporary file goes in the binary's own folder, so the rename
	// below stays on one file system and is atomic. A running binary can
	// be renamed over on macOS and Linux: the old process keeps its copy.
	dir := filepath.Dir(u.Exe)
	tmp, err := os.CreateTemp(dir, ".webports-update-*")
	if err != nil {
		return fmt.Errorf("cannot write to %s: %w (run the update with sudo, or reinstall to a folder you own)", dir, err)
	}
	defer os.Remove(tmp.Name()) // a no-op once the rename succeeds
	if _, err := tmp.Write(bin); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// Keep the old binary's permissions.
	mode := os.FileMode(0o755)
	if fi, err := os.Stat(u.Exe); err == nil {
		mode = fi.Mode().Perm()
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	if u.GOOS == "windows" {
		return swap(tmp.Name(), u.Exe)
	}
	if err := os.Rename(tmp.Name(), u.Exe); err != nil {
		return fmt.Errorf("replacing %s: %w", u.Exe, err)
	}
	return nil
}

// swap puts the file at src in place of exe on Windows. Windows will not
// write over a running program, but it will rename one, so exe is moved to
// exe.old first. The .old file stays until the next update removes it,
// because this process still runs from it. If the second rename fails, the
// old binary is put back.
func swap(src, exe string) error {
	old := exe + ".old"
	_ = os.Remove(old) // left by the update before; free now
	if err := os.Rename(exe, old); err != nil {
		return fmt.Errorf("moving %s aside: %w", exe, err)
	}
	if err := os.Rename(src, exe); err != nil {
		_ = os.Rename(old, exe)
		return fmt.Errorf("replacing %s: %w", exe, err)
	}
	return nil
}

// maxDownload caps a download, so a wrong URL cannot fill the disk.
const maxDownload = 64 << 20

// get downloads url into memory, up to maxDownload bytes. Any status other
// than 200 is an error.
func (u *Updater) get(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := u.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("downloading %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("downloading %s: HTTP %d", url, resp.StatusCode)
	}
	// Read one byte past the cap, to tell "exactly at the cap" from "over".
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxDownload+1))
	if err != nil {
		return nil, fmt.Errorf("downloading %s: %w", url, err)
	}
	if len(b) > maxDownload {
		return nil, fmt.Errorf("downloading %s: larger than %d bytes", url, maxDownload)
	}
	return b, nil
}

// checksumFor finds the SHA-256 of one file in a checksums.txt, whose lines
// are "<sha256>  <file name>".
func checksumFor(sums []byte, name string) (string, error) {
	sc := bufio.NewScanner(strings.NewReader(string(sums)))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && f[1] == name && len(f[0]) == 64 {
			return strings.ToLower(f[0]), nil
		}
	}
	return "", fmt.Errorf("checksums.txt has no entry for %s: is there a release for this platform?", name)
}

// extract returns the contents of the file called name in a .zip or a
// .tar.gz, picked by the archive's file name. Only a regular file matches,
// so a link in the archive is never followed.
func extract(archive []byte, archiveName, name string) ([]byte, error) {
	if strings.HasSuffix(archiveName, ".zip") {
		return extractZip(archive, name)
	}
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("no %s in the archive", name)
		}
		if err != nil {
			return nil, err
		}
		if h.Typeflag == tar.TypeReg && filepath.Base(h.Name) == name {
			return io.ReadAll(io.LimitReader(tr, maxDownload))
		}
	}
}

// extractZip returns the contents of the file called name in a .zip.
func extractZip(archive []byte, name string) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, err
	}
	for _, f := range zr.File {
		if f.Mode().IsRegular() && path.Base(f.Name) == name {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(io.LimitReader(rc, maxDownload))
		}
	}
	return nil, fmt.Errorf("no %s in the archive", name)
}

// RunCommand runs a command with its output on the terminal.
func RunCommand(ctx context.Context, name string, args ...string) error {
	if _, err := exec.LookPath(name); err != nil {
		return fmt.Errorf("%s is not on PATH; run this yourself: %s %s", name, name, strings.Join(args, " "))
	}
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
