package probe

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

const ua = "webports-test"

func portOf(t *testing.T, addr string) int {
	t.Helper()
	_, p, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	n, _ := strconv.Atoi(p)
	return n
}

func TestProbeHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "TestServer/1.0")
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html><head><title>\n  My &amp; App\n</title></head></html>"))
	}))
	defer srv.Close()

	res := Probe(context.Background(), []string{"127.0.0.1"}, portOf(t, srv.Listener.Addr().String()), time.Second, ua)
	if !res.HTTP || res.Scheme != "http" || res.Status != 200 {
		t.Fatalf("got %+v", res)
	}
	if res.Server != "TestServer/1.0" || res.Title != "My & App" {
		t.Fatalf("server %q, title %q", res.Server, res.Title)
	}
}

func TestProbeRedirectIsNotFollowed(t *testing.T) {
	srv := httptest.NewServer(http.RedirectHandler("https://example.com/", http.StatusFound))
	defer srv.Close()
	res := Probe(context.Background(), []string{"127.0.0.1"}, portOf(t, srv.Listener.Addr().String()), time.Second, ua)
	if !res.HTTP || res.Status != http.StatusFound {
		t.Fatalf("got %+v", res)
	}
}

func TestProbeHTTPS(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<title>Secure</title>"))
	}))
	defer srv.Close()

	res := Probe(context.Background(), []string{"127.0.0.1"}, portOf(t, srv.Listener.Addr().String()), time.Second, ua)
	if !res.HTTP || res.Scheme != "https" || res.Title != "Secure" {
		t.Fatalf("got %+v", res)
	}
}

func TestProbeFallsBackToNextHost(t *testing.T) {
	ln, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Skip("no IPv6 loopback:", err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	res := Probe(context.Background(), []string{"127.0.0.1", "::1"}, portOf(t, ln.Addr().String()), time.Second, ua)
	if !res.HTTP || res.Host != "::1" {
		t.Fatalf("got %+v", res)
	}
}

func TestProbeNotHTTP(t *testing.T) {
	// A server that sends first, and not HTTP, like an SMTP banner or a Redis error.
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_, _ = c.Write([]byte("-ERR unknown command\r\n"))
			_ = c.Close()
		}
	}()
	res := Probe(context.Background(), []string{"127.0.0.1"}, portOf(t, ln.Addr().String()), 500*time.Millisecond, ua)
	if res.HTTP {
		t.Fatalf("got %+v, want not HTTP", res)
	}
}

func TestProbeSilentServerTimesOut(t *testing.T) {
	// A server that expects its own protocol and never sends anything.
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			defer c.Close()
		}
	}()
	start := time.Now()
	res := Probe(context.Background(), []string{"127.0.0.1"}, portOf(t, ln.Addr().String()), 300*time.Millisecond, ua)
	if res.HTTP || !res.TimedOut {
		t.Fatalf("got %+v, want a timeout and not HTTP", res)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("probe took %v", d)
	}
}

func TestProbeClosedPort(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := portOf(t, ln.Addr().String())
	ln.Close()
	if res := Probe(context.Background(), []string{"127.0.0.1"}, port, 300*time.Millisecond, ua); res.HTTP {
		t.Fatalf("got %+v", res)
	}
}

func TestTitle(t *testing.T) {
	cases := map[string]string{
		"<TITLE>Upper</TITLE>":                  "Upper",
		`<title data-x="1">Attr</title>`:        "Attr",
		"<title>Tom &#39;n&#39; Jerry</title>":  "Tom 'n' Jerry",
		"<p>no title</p>":                       "",
		"<title>a\n\tb</title><title>c</title>": "a b",
	}
	for in, want := range cases {
		if got := Title([]byte(in)); got != want {
			t.Errorf("Title(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSite(t *testing.T) {
	cases := []struct {
		r    Result
		want bool
	}{
		{Result{HTTP: true, Status: 200}, true},
		{Result{HTTP: true, Status: 301}, true},
		{Result{HTTP: true, Status: 404}, false},
		{Result{HTTP: true, Status: 403}, false},
		{Result{HTTP: true, Status: 404, HTML: true}, true},
		{Result{HTTP: true, Status: 0}, true}, // a busy dev server whose probe timed out
		{Result{Status: 200}, false},
	}
	for _, c := range cases {
		if got := c.r.Site(); got != c.want {
			t.Errorf("%+v.Site() = %v, want %v", c.r, got, c.want)
		}
	}
}

func TestProbeErrorOnlyEndpoint(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	res := Probe(context.Background(), []string{"127.0.0.1"}, portOf(t, srv.Listener.Addr().String()), time.Second, ua)
	if !res.HTTP || res.Status != 404 || res.HTML || res.Site() {
		t.Fatalf("got %+v, want an HTTP response that is not a site", res)
	}
}
