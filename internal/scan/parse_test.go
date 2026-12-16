package scan

import (
	"reflect"
	"testing"
)

func TestParseLsofListen(t *testing.T) {
	out := "p100\ncnode\nf21\ntIPv6\nn*:3000\nf22\ntIPv4\nn127.0.0.1:3000\n" +
		"p200\ncpython3\nf3\ntIPv4\nn*:8000\n" +
		"p300\ncnginx\nf6\ntIPv6\nn[::1]:8080\nf7\ntIPv4\nn192.168.1.5:8443\n"
	got := group(parseLsofListen(out))
	want := []Listener{
		{PID: 100, Port: 3000, Command: "node", Addrs: []string{"::", "127.0.0.1"}},
		{PID: 200, Port: 8000, Command: "python3", Addrs: []string{"*"}},
		{PID: 300, Port: 8080, Command: "nginx", Addrs: []string{"::1"}},
		{PID: 300, Port: 8443, Command: "nginx", Addrs: []string{"192.168.1.5"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

func TestParseLsofCwdAndPS(t *testing.T) {
	cwd := parseLsofCwd("p100\nfcwd\nn/Users/me/app\np200\nfcwd\nn/\n")
	if cwd[100] != "/Users/me/app" || cwd[200] != "/" {
		t.Fatalf("cwd = %v", cwd)
	}
	ps := parsePS("  100 node /app/node_modules/.bin/next dev\n  200 next-server (v15.1.0)\n")
	if ps[100] != "node /app/node_modules/.bin/next dev" || ps[200] != "next-server (v15.1.0)" {
		t.Fatalf("ps = %v", ps)
	}
}

func TestParseProcNetTCP(t *testing.T) {
	tcp := `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 00000000:0BB8 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 12345 1 0000000000000000 100 0 0 10 0
   1: 0100007F:1F90 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 12346 1 0000000000000000 100 0 0 10 0
   2: 0100007F:1F90 0100007F:D431 01 00000000:00000000 00:00000000 00000000  1000        0 12347 1 0000000000000000 100 0 0 10 0
`
	got := parseProcNetTCP(tcp)
	want := []procSocket{
		{addr: "0.0.0.0", port: 3000, inode: "12345"},
		{addr: "127.0.0.1", port: 8080, inode: "12346"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	tcp6 := `  sl  local_address                         remote_address                        st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 00000000000000000000000000000000:1435 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 22222 1 0000000000000000 100 0 0 10 0
   1: 00000000000000000000000001000000:1F90 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 22223 1 0000000000000000 100 0 0 10 0
   2: 0000000000000000FFFF00000100007F:0050 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 22224 1 0000000000000000 100 0 0 10 0
`
	got = parseProcNetTCP(tcp6)
	want = []procSocket{
		{addr: "::", port: 5173, inode: "22222"},
		{addr: "::1", port: 8080, inode: "22223"},
		{addr: "127.0.0.1", port: 80, inode: "22224"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestDialHosts(t *testing.T) {
	cases := []struct {
		addrs []string
		want  []string
	}{
		{[]string{"*"}, []string{"127.0.0.1"}},
		{[]string{"::"}, []string{"::1"}},
		{[]string{"::", "0.0.0.0"}, []string{"127.0.0.1", "::1"}},
		{[]string{"192.168.1.5"}, []string{"192.168.1.5"}},
		{nil, []string{"127.0.0.1", "::1"}},
	}
	for _, c := range cases {
		got := Listener{Addrs: c.addrs}.DialHosts()
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("DialHosts(%v) = %v, want %v", c.addrs, got, c.want)
		}
	}
	if !(Listener{Addrs: []string{"::"}}).Wildcard() || (Listener{Addrs: []string{"::1"}}).Wildcard() {
		t.Error("Wildcard is wrong")
	}
}

func TestSplitHostPort(t *testing.T) {
	cases := map[string]struct {
		host string
		port int
		ok   bool
	}{
		"*:3000":        {"*", 3000, true},
		"[::1]:5173":    {"::1", 5173, true},
		"[::]:80":       {"::", 80, true},
		"0.0.0.0:8080":  {"0.0.0.0", 8080, true},
		"10.0.0.2:443":  {"10.0.0.2", 443, true},
		"localhost:abc": {"", 0, false},
		"nonsense":      {"", 0, false},
	}
	for in, want := range cases {
		h, p, ok := splitHostPort(in)
		if h != want.host || p != want.port || ok != want.ok {
			t.Errorf("splitHostPort(%q) = %q, %d, %v; want %q, %d, %v", in, h, p, ok, want.host, want.port, want.ok)
		}
	}
}
