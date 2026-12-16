package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tarGz(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write([]byte(body))
	}
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

// fakeReleases serves /releases/latest and one release's assets, the way
// GitHub does.
func fakeReleases(t *testing.T, version string, archive []byte, sums string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/releases/tag/v"+version, http.StatusFound)
	})
	prefix := "/releases/download/v" + version + "/"
	mux.HandleFunc(prefix+"checksums.txt", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(sums)) })
	mux.HandleFunc(prefix+"webports_"+version+"_linux_amd64.tar.gz", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(archive) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func newUpdater(srv *httptest.Server, exe string, m Method) *Updater {
	return &Updater{
		Current: "0.1.0", Exe: exe, Method: m, GOOS: "linux", GOARCH: "amd64",
		BaseURL: srv.URL, Client: srv.Client(), Out: &bytes.Buffer{},
	}
}

func TestLatestAndReplace(t *testing.T) {
	archive := tarGz(t, map[string]string{"README.md": "readme", "webports": "new binary"})
	sum := sha256.Sum256(archive)
	sums := fmt.Sprintf("%s  webports_0.2.0_linux_amd64.tar.gz\n%s  webports_0.2.0_darwin_arm64.tar.gz\n",
		hex.EncodeToString(sum[:]), strings.Repeat("0", 64))
	srv := fakeReleases(t, "0.2.0", archive, sums)

	exe := filepath.Join(t.TempDir(), "webports")
	if err := os.WriteFile(exe, []byte("old binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	u := newUpdater(srv, exe, Binary)
	latest, err := u.Latest(context.Background())
	if err != nil || latest != "0.2.0" {
		t.Fatalf("Latest = %q, %v", latest, err)
	}
	if err := u.Apply(context.Background(), latest); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(exe)
	if string(got) != "new binary" {
		t.Fatalf("binary = %q", got)
	}
	if fi, _ := os.Stat(exe); fi.Mode().Perm() != 0o755 {
		t.Fatalf("mode = %v", fi.Mode())
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), ".webports-update-*"))
	if len(left) != 0 {
		t.Fatalf("temp files left: %v", left)
	}
}

func TestReplaceRejectsBadChecksum(t *testing.T) {
	archive := tarGz(t, map[string]string{"webports": "tampered"})
	sums := strings.Repeat("a", 64) + "  webports_0.2.0_linux_amd64.tar.gz\n"
	srv := fakeReleases(t, "0.2.0", archive, sums)

	exe := filepath.Join(t.TempDir(), "webports")
	_ = os.WriteFile(exe, []byte("old binary"), 0o755)
	err := newUpdater(srv, exe, Binary).Apply(context.Background(), "0.2.0")
	if err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("err = %v, want a checksum error", err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "old binary" {
		t.Fatalf("binary changed to %q after a failed update", got)
	}
}

func TestApplyUsesTheInstaller(t *testing.T) {
	srv := fakeReleases(t, "0.2.0", nil, "")
	for _, c := range []struct {
		m    Method
		want string
	}{
		{Homebrew, "brew upgrade jv-k/tap/webports"},
		{GoInstall, "go install github.com/jv-k/webports@v0.2.0"},
	} {
		u := newUpdater(srv, "/x/webports", c.m)
		var ran string
		u.Run = func(_ context.Context, name string, args ...string) error {
			ran = strings.Join(append([]string{name}, args...), " ")
			return nil
		}
		if err := u.Apply(context.Background(), "0.2.0"); err != nil {
			t.Fatal(err)
		}
		if ran != c.want || u.Plan("0.2.0") != c.want {
			t.Errorf("%v ran %q, plan %q, want %q", c.m, ran, u.Plan("0.2.0"), c.want)
		}
	}
}

func TestDetect(t *testing.T) {
	if Detect("/opt/homebrew/Cellar/webports/0.1.0/bin/webports", true) != Homebrew {
		t.Error("Cellar path is not Homebrew")
	}
	if Detect("/home/me/go/bin/webports", false) != GoInstall {
		t.Error("unstamped build is not go install")
	}
	if Detect("/usr/local/bin/webports", true) != Binary {
		t.Error("stamped build outside the Cellar is not a release binary")
	}
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"0.2.0", "0.1.0", true},
		{"0.1.0", "0.1.0", false},
		{"0.1.10", "0.1.9", true},
		{"1.0.0", "0.9.9", true},
		{"0.1.0", "0.2.0", false},
		{"0.2.0", "dev", true},
		{"dev", "0.1.0", false},
		{"v0.2.0", "0.2.0-rc.1", false},
		{"0.1.0", "0.1.0+dirty", false},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}
