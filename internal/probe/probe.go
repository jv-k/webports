// Package probe checks whether a TCP port serves HTTP, by sending one GET /
// request over plain HTTP and, if that fails, over TLS.
//
// A probe only reads: it sends GET / with no cookies, follows no redirect,
// uses no proxy and reads at most maxBody bytes of the response body.
package probe

import (
	"context"
	"crypto/tls"
	"errors"
	"html"
	"io"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Result is the outcome of one probe of a port.
type Result struct {
	HTTP      bool   // the port returned a valid HTTP response
	Scheme    string // "http" or "https"
	Host      string // the host that responded, such as 127.0.0.1 or ::1
	Status    int    // HTTP status code
	Server    string // Server response header
	PoweredBy string // X-Powered-By response header
	Title     string // text of the page's <title> element, if any
	HTML      bool   // the response body is an HTML document
	TimedOut  bool   // the port accepted the connection but sent no response before the timeout

	tlsHint bool // a plain HTTP 400 response that indicates the port requires TLS
}

// maxBody is how much of the body is read to find the title. A <title> is
// near the top of a page; the cap stops a large download from slowing the
// run.
const maxBody = 256 << 10

// Probe sends a GET / to port on each host in turn and returns the first
// valid HTTP response. Plain HTTP is sent first. If the port accepts the
// connection but does not return an HTTP response, HTTPS is sent next. The
// timeout applies to each request.
func Probe(ctx context.Context, hosts []string, port int, timeout time.Duration, userAgent string) Result {
	for _, h := range hosts {
		res, err := try(ctx, "http", h, port, timeout, userAgent)
		if err == nil && !plainToTLS(res) {
			return res
		}
		if err != nil && refused(err) {
			continue // nothing listens on this host: try the next one
		}
		// The port accepted the connection. A timeout means the server
		// expects the client to send first in another protocol, so a TLS
		// request would also time out.
		if err != nil && isTimeout(err) {
			return Result{TimedOut: true, Host: h}
		}
		if tlsRes, tlsErr := try(ctx, "https", h, port, timeout, userAgent); tlsErr == nil {
			return tlsRes
		}
		if err == nil {
			return res // an HTTP response, even if it indicates TLS
		}
		return Result{}
	}
	return Result{}
}

// try sends one GET / to host:port over scheme. An error means no HTTP
// response was received: the port refused the connection, timed out or
// responded in another protocol. Each call uses its own transport, so no connection is
// kept or shared between probes.
func try(ctx context.Context, scheme, host string, port int, timeout time.Duration, ua string) (Result, error) {
	dialer := &net.Dialer{Timeout: timeout}
	tr := &http.Transport{
		DialContext:           dialer.DialContext,
		TLSClientConfig:       &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // local dev servers use self-signed certificates
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,
		DisableKeepAlives:     true,
		Proxy:                 nil, // never send a probe of localhost through a proxy
	}
	defer tr.CloseIdleConnections()
	client := &http.Client{
		Transport: tr,
		// Room for the connection and the headers (one timeout each) plus
		// the body.
		Timeout: 2 * timeout,
		// Report the first response: a redirect already shows that the port
		// is a web server, and following it could leave the local machine.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	u := scheme + "://" + net.JoinHostPort(host, strconv.Itoa(port)) + "/"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "text/html,*/*;q=0.8")

	resp, err := client.Do(req)
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxBody))

	res := Result{
		HTTP:      true,
		Scheme:    scheme,
		Host:      host,
		Status:    resp.StatusCode,
		Server:    resp.Header.Get("Server"),
		PoweredBy: resp.Header.Get("X-Powered-By"),
	}
	// Some dev servers send HTML without a Content-Type, so the body is
	// checked too.
	if strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "html") || looksHTML(body) {
		res.HTML = true
		res.Title = Title(body)
	}
	if scheme == "http" && res.Status == http.StatusBadRequest && mentionsTLS(body) {
		res.tlsHint = true
	}
	return res, nil
}

// Site reports whether the response is a web page or app: a status below
// 400, or an HTML body with any status. A port that returns only an error
// status with no HTML body, such as a plain-text 404, is an API or an
// internal endpoint, not a page to open in a browser.
func (r Result) Site() bool {
	return r.HTTP && (r.Status < 400 || r.HTML || r.Title != "")
}

// plainToTLS reports whether a plain HTTP response indicates that the port
// requires TLS, as the 400 responses of Go, nginx and others do.
func plainToTLS(r Result) bool {
	return r.tlsHint
}

// mentionsTLS reports whether an error body mentions HTTPS, TLS or SSL, as
// the 400 response of a TLS-only server to plain HTTP does.
func mentionsTLS(body []byte) bool {
	b := strings.ToLower(string(body))
	return strings.Contains(b, "https") || strings.Contains(b, "tls") || strings.Contains(b, "ssl")
}

// looksHTML reports whether the start of a body is an HTML document.
func looksHTML(b []byte) bool {
	head := strings.ToLower(string(b[:min(len(b), 512)]))
	return strings.Contains(head, "<html") || strings.Contains(head, "<!doctype html")
}

// titleRE finds the first <title> element. A regular expression is enough
// here: the page is only read for display, and a wrong title does no harm.
var titleRE = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

// Title returns the text of the first <title> element in an HTML page, with
// entities decoded and runs of white space collapsed to one space.
func Title(body []byte) string {
	m := titleRE.FindSubmatch(body)
	if m == nil {
		return ""
	}
	return strings.Join(strings.Fields(html.UnescapeString(string(m[1]))), " ")
}

// refused reports whether the connection itself failed (nothing listens on
// that address), as opposed to a server that accepted it and then did not
// return an HTTP response.
func refused(err error) bool {
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return !isTimeout(err)
	}
	return false
}

// isTimeout reports whether err is a timeout.
func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}
