package outbound

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Technical.md, "Outgoing requests": no address of the machine, its network or its cloud is reached,
// whatever its spelling.
func TestInternal(t *testing.T) {
	blocked := []string{
		"127.0.0.1", "127.1.2.3", "10.0.0.1", "172.16.0.1", "172.31.255.255", "192.168.1.1", "169.254.169.254",
		"169.254.0.1", "0.0.0.0", "0.1.2.3", "100.64.0.1", "100.100.100.200", "100.127.255.255", "192.0.0.1",
		"198.18.0.1", "198.19.255.255", "192.0.2.1", "198.51.100.1", "203.0.113.1", "224.0.0.1", "239.255.255.255",
		"240.0.0.1", "255.255.255.255",
		"::", "::1", "::2", "::7f00:1", "fe80::1", "fc00::1", "fd00:ec2::254", "fd12:3456::1", "fec0::1", "ff02::1",
		"::ffff:127.0.0.1", "::ffff:7f00:1", "::ffff:10.0.0.1", "::ffff:169.254.169.254", "::ffff:0.0.0.0",
		"64:ff9b::7f00:1", "64:ff9b::a9fe:a9fe", "64:ff9b::a00:1", "64:ff9b:1::1",
		"2002:7f00:1::", "2002:a9fe:a9fe::1", "2002:808:808::", "2001:0:4136:e378:8000:63bf:3fff:fdd2",
		"2001:db8::1", "100::1", "2001:10::1",
	}
	for _, s := range blocked {
		if !Internal(netip.MustParseAddr(s)) {
			t.Errorf("Internal(%s) = false", s)
		}
	}
	public := []string{"1.1.1.1", "8.8.8.8", "93.184.216.34", "100.63.255.255", "100.128.0.1", "172.15.255.255", "172.32.0.1",
		"2606:4700:4700::1111", "::ffff:8.8.8.8", "64:ff9b::808:808", "2a00:1450:4007:80f::200e"}
	for _, s := range public {
		if Internal(netip.MustParseAddr(s)) {
			t.Errorf("Internal(%s) = true", s)
		}
	}
	if !Internal(netip.Addr{}) || !Internal(netip.MustParseAddr("fe80::1%eth0")) {
		t.Error("an invalid address, or one with a zone, must be internal")
	}
}

func TestCheckRefusesWhatThePolicyForbids(t *testing.T) {
	c := New(Policy{})
	refused := []string{
		"ftp://example.org/", "file:///etc/passwd", "gopher://example.org/", "javascript:alert(1)", "mailto:a@example.org",
		"example.org/hook", "//example.org/hook", "http://", "https:///path", "%zz", "http://exam ple.org/",
		"https://user@example.org/", "https://user:pass@example.org/", "https://127.0.0.1@evil.example/",
		"https://example.org:22/", "https://example.org:8080/", "https://example.org:0/", "https://example.org:x/",
		"http://127.0.0.1/", "http://127.0.0.1:80/", "http://[::1]/", "http://[::1]:80/",
		"http://[::ffff:127.0.0.1]/", "http://[::ffff:7f00:1]/", "http://[fe80::1%25eth0]/", "http://[fd00:ec2::254]/",
		"http://169.254.169.254/latest/meta-data/", "http://100.100.100.200/", "http://10.1.2.3/", "http://192.168.0.1/",
		"http://0.0.0.0/", "http://[64:ff9b::7f00:1]/", "http://[2002:7f00:1::]/",
		// Spellings of 127.0.0.1 and 169.254.169.254 that some resolvers accept.
		"http://2130706433/", "http://0x7f000001/", "http://0x7f.0.0.1/", "http://0177.0.0.1/", "http://017700000001/",
		"http://127.1/", "http://127.0.1/", "http://0/", "http://0x7f.1/", "http://2852039166/", "http://0xa9fea9fe/",
		"http://127.0.0.1./", "http://1.2.3.04/",
	}
	for _, raw := range refused {
		if _, err := c.Check(raw); err == nil {
			t.Errorf("Check(%q) = nil", raw)
		} else if !errors.Is(err, ErrPolicy) && !errors.Is(err, ErrBlocked) {
			t.Errorf("Check(%q) = %v, not a refusal", raw, err)
		}
	}
	for _, raw := range []string{"https://example.org/hook", "http://example.org:80/x?y=1", "https://example.org:443/", "HTTPS://Example.ORG/",
		"https://93.184.216.34/", "https://[2606:4700:4700::1111]/", "https://a.b.c.example/hook#top"} {
		if _, err := c.Check(raw); err != nil {
			t.Errorf("Check(%q) = %v", raw, err)
		}
	}
}

func TestCheckHonoursTheOperatorsPolicy(t *testing.T) {
	c := New(Policy{Schemes: []string{"https"}, Ports: []int{8443}, Hosts: []string{"hooks.example.org", "*.partner.example"},
		Networks: []netip.Prefix{netip.MustParsePrefix("10.1.0.0/16")}})
	for raw, ok := range map[string]bool{
		"https://hooks.example.org:8443/": true, "https://HOOKS.example.org.:8443/": true, "https://a.partner.example:8443/": true,
		"https://a.b.partner.example:8443/": true, "https://partner.example:8443/": false, "https://evilpartner.example:8443/": false,
		"https://other.example:8443/": false, "http://hooks.example.org:8443/": false, "https://hooks.example.org/": false,
	} {
		if _, err := c.Check(raw); (err == nil) != ok {
			t.Errorf("Check(%q) = %v, want ok %v", raw, err, ok)
		}
	}
	open := New(Policy{Schemes: []string{"https"}, Ports: []int{8443}, Networks: []netip.Prefix{netip.MustParsePrefix("10.1.0.0/16")}})
	if _, err := open.Check("https://10.1.2.3:8443/"); err != nil {
		t.Errorf("an address of an allowed network: %v", err)
	}
	if _, err := open.Check("https://10.2.2.3:8443/"); !errors.Is(err, ErrBlocked) {
		t.Errorf("an address outside it: %v", err)
	}
}

// local serves handler on loopback and returns a client allowed to reach it, and its address.
func local(t *testing.T, p Policy, handler http.Handler, options ...Option) (*Client, *httptest.Server) {
	t.Helper()
	s := httptest.NewServer(handler)
	t.Cleanup(s.Close)
	return allowLoopback(t, p, s, options...), s
}

func allowLoopback(t *testing.T, p Policy, s *httptest.Server, options ...Option) *Client {
	t.Helper()
	u, _ := url.Parse(s.URL)
	port, _ := strconv.Atoi(u.Port())
	p.Ports = append(p.Ports, port, 80, 443)
	p.Networks = append(p.Networks, netip.MustParsePrefix("127.0.0.1/32"))
	return New(p, options...)
}

func TestDoSendsAndReadsWithinLimits(t *testing.T) {
	c, s := local(t, Policy{MaxResponse: 10}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Seen", r.Method+" "+r.Header.Get("X-Sent")+" "+string(body))
		_, _ = io.WriteString(w, "0123456789abcdef")
	}))
	res, err := c.Do(t.Context(), Request{Method: http.MethodPost, URL: s.URL + "/hook", Header: http.Header{"X-Sent": {"yes"}}, Body: []byte("payload")})
	if err != nil || res.Status != 200 || string(res.Body) != "0123456789" || !res.Truncated || res.Header.Get("X-Seen") != "POST yes payload" {
		t.Fatalf("Do() = %+v, %v", res, err)
	}
	res, err = c.Do(t.Context(), Request{URL: s.URL})
	if err != nil || res.Header.Get("X-Seen") != "GET" {
		t.Errorf("default method: %+v, %v", res, err)
	}
	if _, err := c.Do(t.Context(), Request{Method: "BAD METHOD", URL: s.URL}); err == nil {
		t.Error("an invalid method was sent")
	}
	if _, err := c.Do(t.Context(), Request{URL: "file:///etc/passwd"}); !errors.Is(err, ErrPolicy) {
		t.Errorf("a file URL: %v", err)
	}
}

func TestDoRefusesLoopbackUnlessTheOperatorAllowsIt(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("a request reached loopback") }))
	defer s.Close()
	u, _ := url.Parse(s.URL)
	port, _ := strconv.Atoi(u.Port())
	c := New(Policy{Ports: []int{port}})
	if _, err := c.Do(t.Context(), Request{URL: s.URL}); !errors.Is(err, ErrBlocked) {
		t.Fatalf("Do(loopback) = %v", err)
	}
}

// resolverFunc answers lookups from a function.
type resolverFunc func(host string) ([]netip.Addr, error)

func (f resolverFunc) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	return f(host)
}

func addrs(s ...string) []netip.Addr {
	out := make([]netip.Addr, len(s))
	for i, a := range s {
		out[i] = netip.MustParseAddr(a)
	}
	return out
}

// A name that resolves to an internal address is refused, even when one of its answers is public.
func TestDoChecksWhatANameResolvesTo(t *testing.T) {
	answers := map[string][]netip.Addr{
		"internal.example": addrs("127.0.0.1"), "metadata.example": addrs("169.254.169.254"), "mapped.example": addrs("::ffff:10.0.0.1"),
		"mixed.example": addrs("93.184.216.34", "10.0.0.1"), "mixed6.example": addrs("2606:4700:4700::1111", "::1"),
		"none.example": nil, "nat64.example": addrs("64:ff9b::7f00:1"),
	}
	resolver := resolverFunc(func(host string) ([]netip.Addr, error) {
		if a, ok := answers[host]; ok {
			return a, nil
		}
		return nil, errors.New("no such host")
	})
	c := New(Policy{}, WithResolver(resolver))
	c.dial = func(context.Context, string, string) (net.Conn, error) {
		t.Error("connected")
		return nil, errors.New("no")
	}
	for host := range answers {
		_, err := c.Do(t.Context(), Request{URL: "http://" + host + "/"})
		if err == nil || (host != "none.example" && !errors.Is(err, ErrBlocked)) {
			t.Errorf("Do(%s) = %v", host, err)
		}
	}
	if _, err := c.Do(t.Context(), Request{URL: "http://unknown.example/"}); err == nil {
		t.Error("an unknown host was reached")
	}
}

// DNS rebinding: the name is resolved once, and the connection goes to the address that was checked.
func TestDoSurvivesDNSRebinding(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") }))
	defer s.Close()
	var mu sync.Mutex
	var lookups int
	var dialled []string
	resolver := resolverFunc(func(string) ([]netip.Addr, error) {
		mu.Lock()
		defer mu.Unlock()
		lookups++
		if lookups == 1 {
			return addrs("93.184.216.34"), nil
		}
		return addrs("127.0.0.1"), nil
	})
	c := New(Policy{Ports: []int{80, 8080}}, WithResolver(resolver))
	c.dial = func(_ context.Context, network, address string) (net.Conn, error) {
		mu.Lock()
		dialled = append(dialled, address)
		mu.Unlock()
		return net.Dial(network, strings.TrimPrefix(s.URL, "http://"))
	}
	if res, err := c.Do(t.Context(), Request{URL: "http://rebind.example:8080/"}); err != nil || string(res.Body) != "ok" {
		t.Fatalf("first request: %+v, %v", res, err)
	}
	if _, err := c.Do(t.Context(), Request{URL: "http://rebind.example:8080/"}); !errors.Is(err, ErrBlocked) {
		t.Fatalf("second request, the name now answers loopback: %v", err)
	}
	if lookups != 2 || len(dialled) != 1 || dialled[0] != "93.184.216.34:8080" {
		t.Errorf("lookups %d, connections %v: want one connection, to the address that was checked", lookups, dialled)
	}
}

func TestRedirects(t *testing.T) {
	var target string
	mux := http.NewServeMux()
	mux.HandleFunc("/ok", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "arrived") })
	mux.HandleFunc("/go", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target, http.StatusFound) })
	c, s := local(t, Policy{MaxRedirects: 2}, mux)

	target = "/ok"
	if res, err := c.Do(t.Context(), Request{URL: s.URL + "/go"}); err != nil || string(res.Body) != "arrived" {
		t.Fatalf("a redirect to an allowed place: %+v, %v", res, err)
	}
	for _, bad := range []string{
		"http://127.0.0.2/ok", "http://127.0.0.1:22/ok", "http://[::1]/ok", "http://[::ffff:127.0.0.2]/ok", "http://169.254.169.254/latest/meta-data/",
		"http://2130706433/", "http://0x7f.1/", "file:///etc/passwd", "gopher://127.0.0.1/", "http://user@127.0.0.1/ok", "http://10.0.0.1/ok",
		"http://[fd00:ec2::254]/",
	} {
		target = bad
		if _, err := c.Do(t.Context(), Request{URL: s.URL + "/go"}); !errors.Is(err, ErrPolicy) && !errors.Is(err, ErrBlocked) {
			t.Errorf("redirect to %s: %v", bad, err)
		}
	}
	target = "/go"
	if _, err := c.Do(t.Context(), Request{URL: s.URL + "/go"}); err == nil || !strings.Contains(err.Error(), "more than 2 redirects") {
		t.Errorf("a redirect loop: %v", err)
	}

	s2 := httptest.NewServer(mux)
	defer s2.Close()
	none := allowLoopback(t, Policy{}, s2)
	target = "/ok"
	if res, err := none.Do(t.Context(), Request{URL: s2.URL + "/go"}); err != nil || res.Status != http.StatusFound || res.Header.Get("Location") != "/ok" {
		t.Errorf("without redirects the 302 is the answer: %+v, %v", res, err)
	}
}

// A redirect to a name that resolves inside is refused where the name is resolved.
func TestRedirectToANameThatResolvesInside(t *testing.T) {
	resolver := resolverFunc(func(host string) ([]netip.Addr, error) {
		if host == "inside.example" {
			return addrs("10.0.0.5"), nil
		}
		return addrs("127.0.0.1"), nil
	})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://inside.example:"+r.URL.Port()+"/x", http.StatusMovedPermanently) //nolint:gosec // G710: a test server redirecting to a fixed name
	}))
	defer s.Close()
	c := allowLoopback(t, Policy{MaxRedirects: 3}, s, WithResolver(resolver))
	if _, err := c.Do(t.Context(), Request{URL: "http://start.example:" + strconv.Itoa(s.Listener.Addr().(*net.TCPAddr).Port) + "/"}); !errors.Is(err, ErrBlocked) {
		t.Fatalf("Do() = %v", err)
	}
}

func TestRedirectFromHTTPSToHTTPIsRefused(t *testing.T) {
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "plain") }))
	defer plain.Close()
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/direct" {
			_, _ = io.WriteString(w, "secure")
			return
		}
		http.Redirect(w, r, plain.URL, http.StatusFound)
	}))
	defer secure.Close()
	c := allowLoopback(t, Policy{MaxRedirects: 2}, plain)
	u, _ := url.Parse(secure.URL)
	port, _ := strconv.Atoi(u.Port())
	c.policy.Ports = append(c.policy.Ports, port)
	pool := x509.NewCertPool()
	pool.AddCert(secure.Certificate())
	c.http.Transport.(counted).RoundTripper.(*http.Transport).TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	if res, err := c.Do(t.Context(), Request{URL: secure.URL + "/direct"}); err != nil || string(res.Body) != "secure" {
		t.Fatalf("HTTPS: %+v, %v", res, err)
	}
	if _, err := c.Do(t.Context(), Request{URL: secure.URL}); !errors.Is(err, ErrPolicy) {
		t.Fatalf("a downgrade: %v", err)
	}
}

func TestDoGivesUpOnASlowReceiver(t *testing.T) {
	release := make(chan struct{})
	c, s := local(t, Policy{Timeout: 100 * time.Millisecond}, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer close(release)
	start := time.Now()
	if _, err := c.Do(t.Context(), Request{URL: s.URL}); err == nil || time.Since(start) > 2*time.Second {
		t.Fatalf("Do() = %v after %v", err, time.Since(start))
	}
}

func TestTheSocketChecksTheAddressItConnectsTo(t *testing.T) {
	c := New(Policy{})
	for _, bad := range []string{"127.0.0.1:80", "[::1]:80", "169.254.169.254:80", "[::ffff:10.0.0.1]:80"} {
		if err := c.control(t.Context(), "tcp", bad, nil); !errors.Is(err, ErrBlocked) {
			t.Errorf("control(%s) = %v", bad, err)
		}
	}
	if err := c.control(t.Context(), "tcp", "93.184.216.34:80", nil); err != nil {
		t.Errorf("control(public) = %v", err)
	}
	if err := c.control(t.Context(), "tcp", "not an address", nil); err == nil {
		t.Error("control(garbage) = nil")
	}
	// The real dialer enforces it too, whatever the lookup said.
	if _, err := c.dial(t.Context(), "tcp", "127.0.0.1:9"); !errors.Is(err, ErrBlocked) {
		t.Errorf("dial(loopback) = %v", err)
	}
}

func TestGuardedDialFailures(t *testing.T) {
	c := New(Policy{})
	if _, err := c.guardedDial(t.Context(), "tcp", "no-port"); err == nil {
		t.Error("an address without a port")
	}
	c.dial = func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("refused") }
	if _, err := c.guardedDial(t.Context(), "tcp", "93.184.216.34:80"); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Errorf("a connection that fails: %v", err)
	}
	if _, err := c.guardedDial(t.Context(), "tcp", "0x7f.1:80"); !errors.Is(err, ErrPolicy) {
		t.Errorf("an ambiguous number: %v", err)
	}
}

func TestPolicyFromEnv(t *testing.T) {
	env := map[string]string{HostsEnv: " Hooks.Example.org, *.partner.example ,", PortsEnv: "443, 8443", NetworksEnv: "10.1.2.3/16, 127.0.0.1/32"}
	p, err := PolicyFromEnv(func(k string) string { return env[k] })
	if err != nil || fmt.Sprint(p.Hosts) != "[hooks.example.org *.partner.example]" || fmt.Sprint(p.Ports) != "[443 8443]" ||
		fmt.Sprint(p.Networks) != "[10.1.0.0/16 127.0.0.1/32]" {
		t.Fatalf("PolicyFromEnv() = %+v, %v", p, err)
	}
	if p, err := PolicyFromEnv(func(string) string { return "" }); err != nil || len(p.Hosts)+len(p.Ports)+len(p.Networks) != 0 {
		t.Errorf("no variable = %+v, %v", p, err)
	}
	for _, bad := range []map[string]string{{PortsEnv: "http"}, {PortsEnv: "0"}, {PortsEnv: "70000"}, {NetworksEnv: "10.0.0.0"}, {NetworksEnv: "nope/8"}} {
		if _, err := PolicyFromEnv(func(k string) string { return bad[k] }); err == nil {
			t.Errorf("PolicyFromEnv(%v) = nil", bad)
		}
	}
	w := Webhooks(Policy{MaxRedirects: 5, Hosts: []string{"a.example"}})
	if w.MaxRedirects != 0 || w.Timeout != 10*time.Second || w.MaxResponse != 4096 || len(w.Hosts) != 1 {
		t.Errorf("Webhooks() = %+v", w)
	}
	for local, schemes := range map[bool]int{false: 1, true: 2} {
		if p := SignIn(Policy{MaxRedirects: 5, Schemes: []string{"http"}, Hosts: []string{"a.example"}}, local); p.Schemes[0] != "https" ||
			len(p.Schemes) != schemes || p.MaxRedirects != 0 || p.Timeout == 0 || p.MaxResponse == 0 || len(p.Hosts) != 1 {
			t.Errorf("SignIn(%v) = %+v", local, p)
		}
	}
	d := KeyDirectories(Policy{MaxRedirects: 5, Schemes: []string{"http"}, Hosts: []string{"a.example"}})
	if len(d.Schemes) != 1 || d.Schemes[0] != "https" || d.MaxRedirects != 0 || d.Timeout != 3*time.Second || d.MaxResponse != 64<<10 || len(d.Hosts) != 1 {
		t.Errorf("KeyDirectories() = %+v", d)
	}
}
