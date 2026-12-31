// Package outbound is the only way the server sends a request to an address somebody else chose: a
// webhook's URL today, an import's source, an MCP server or an AI provider tomorrow (ADR 0077,
// Technical.md, "Outgoing requests"). It refuses what server-side request forgery (SSRF) needs:
// loopback, private, link-local and metadata addresses, whatever form they come in and whatever a name
// resolves to, on the first request and on every redirect.
//
// The address is checked where it matters, when the connection is made: the guard resolves the name
// itself, refuses the host if any answer is internal, and connects to the very address it checked.
// Nothing is resolved a second time, so a name that answers differently later (DNS rebinding) gains
// nothing, and the odd spellings of an address (decimal, octal, hexadecimal, IPv4 mapped in IPv6)
// all end as the address they are. TestNoUnguardedOutgoingRequests keeps every other package from
// opening a connection by itself.
package outbound

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Refusals. They wrap, so errors.Is tells why a request never left.
var (
	// ErrBlocked is an internal address: the host is one, or a name resolved to one.
	ErrBlocked = errors.New("outbound: internal address")
	// ErrPolicy is a URL the policy does not allow: its scheme, port, user, host or form.
	ErrPolicy = errors.New("outbound: URL not allowed")
)

// Policy is what the operator allows. The zero value is the strict default: HTTP and HTTPS on ports
// 80 and 443, no redirect, no exception to the internal ranges.
type Policy struct {
	// Schemes defaults to http and https.
	Schemes []string
	// Ports defaults to 80 and 443; a URL without a port has its scheme's.
	Ports []int
	// Hosts, when not empty, are the only hosts reached: a name, or *.name for its subdomains.
	Hosts []string
	// Networks are exceptions to the internal ranges, for a receiver on the operator's own network. Only
	// the operator sets them, from the environment: no screen, API or entry can.
	Networks []netip.Prefix
	// OnlyNetworks refuses every address outside Networks: what is sent stays on the operator's own.
	OnlyNetworks bool
	// MaxRedirects is how many redirects are followed; with none, a redirect is the answer.
	MaxRedirects int
	// Timeout bounds a whole exchange, answer included. It defaults to 15 seconds.
	Timeout time.Duration
	// MaxResponse is how many bytes of an answer are read. It defaults to 1 MiB.
	MaxResponse int64
	// Purpose names the requests in the metrics; it is a word of the code, never of a request.
	Purpose string
}

const (
	defaultTimeout     = 15 * time.Second
	defaultMaxResponse = 1 << 20
	connectTimeout     = 5 * time.Second
)

// Resolver looks names up; *net.Resolver is one.
type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// Client sends requests under a Policy. It is safe for concurrent use.
type Client struct {
	policy   Policy
	resolver Resolver
	http     *http.Client
	// dial opens the connection to an address already checked; tests replace it.
	dial func(ctx context.Context, network, address string) (net.Conn, error)
}

// Option configures a Client.
type Option func(*Client)

// WithResolver replaces the system resolver.
func WithResolver(r Resolver) Option { return func(c *Client) { c.resolver = r } }

// New returns a client that follows p.
func New(p Policy, options ...Option) *Client {
	if len(p.Schemes) == 0 {
		p.Schemes = []string{"http", "https"}
	}
	if len(p.Ports) == 0 {
		p.Ports = []int{80, 443}
	}
	if p.Timeout <= 0 {
		p.Timeout = defaultTimeout
	}
	if p.MaxResponse <= 0 {
		p.MaxResponse = defaultMaxResponse
	}
	c := &Client{policy: p, resolver: net.DefaultResolver}
	dialer := &net.Dialer{Timeout: connectTimeout, ControlContext: c.control}
	c.dial = dialer.DialContext
	for _, o := range options {
		o(c)
	}
	// No proxy from the environment: it would be reached instead of the host, past every check. No
	// connection is kept: each request is checked at its own connection.
	transport := &http.Transport{
		DialContext:           c.guardedDial,
		TLSHandshakeTimeout:   connectTimeout,
		ResponseHeaderTimeout: p.Timeout,
		DisableKeepAlives:     true,
	}
	c.http = &http.Client{Transport: counted{transport, p.Purpose}, Timeout: p.Timeout, CheckRedirect: c.checkRedirect}
	return c
}

// Request is what to send. The URL is the caller's: it is checked here, not by the caller.
type Request struct {
	Method string
	URL    string
	Header http.Header
	Body   []byte
}

// Response is what came back, read up to the policy's limit.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
	// Truncated says the answer was longer than the limit.
	Truncated bool
}

// Do sends r and reads the answer.
func (c *Client) Do(ctx context.Context, r Request) (Response, error) {
	u, err := c.Check(r.URL)
	if err != nil {
		record(c.policy.Purpose, "refused", 0)
		return Response{}, err
	}
	var body io.Reader
	if r.Body != nil {
		body = strings.NewReader(string(r.Body))
	}
	// The URL was just checked, and every connection and redirect is checked again.
	req, err := http.NewRequestWithContext(ctx, cmp.Or(r.Method, http.MethodGet), u.String(), body) //nolint:gosec // G704: guarded by Check and the guarded dialer // nosemgrep: go-ssrf
	if err != nil {
		return Response{}, err
	}
	for name, values := range r.Header {
		req.Header[name] = slices.Clone(values)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return Response{}, err
	}
	defer func() { _ = res.Body.Close() }()
	out := Response{Status: res.StatusCode, Header: res.Header}
	out.Body, err = io.ReadAll(io.LimitReader(res.Body, c.policy.MaxResponse+1))
	if int64(len(out.Body)) > c.policy.MaxResponse {
		out.Body, out.Truncated = out.Body[:c.policy.MaxResponse], true
	}
	return out, err
}

// Check refuses a URL the policy does not allow, without any network access: its form, scheme, user,
// port and host. A host that is an address is checked here too; a name is checked when it is resolved,
// at connection. Saving a URL can use Check; only Do speaks of what a name resolves to.
func (c *Client) Check(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" {
		return nil, fmt.Errorf("%w: not a URL", ErrPolicy)
	}
	return u, c.checkURL(u)
}

func (c *Client) checkURL(u *url.URL) error {
	switch {
	case !slices.Contains(c.policy.Schemes, strings.ToLower(u.Scheme)):
		return fmt.Errorf("%w: the scheme %q", ErrPolicy, u.Scheme)
	case u.User != nil:
		return fmt.Errorf("%w: a URL with a user name or password", ErrPolicy)
	case u.Hostname() == "":
		return fmt.Errorf("%w: no host", ErrPolicy)
	}
	if c.policy.OnlyNetworks && len(c.policy.Networks) == 0 {
		return fmt.Errorf("%w: %s, without a network the operator allows (%s)", ErrPolicy, u.Scheme, NetworksEnv)
	}
	port, err := portOf(u)
	if err != nil || !slices.Contains(c.policy.Ports, port) {
		return fmt.Errorf("%w: the port", ErrPolicy)
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if len(c.policy.Hosts) > 0 && !hostListed(c.policy.Hosts, host) {
		return fmt.Errorf("%w: the host %q is not on the list the operator allows", ErrPolicy, host)
	}
	if ip, ok, err := literal(host); err != nil {
		return err
	} else if ok {
		return c.allow(ip)
	}
	return nil
}

func portOf(u *url.URL) (int, error) {
	if p := u.Port(); p != "" {
		return strconv.Atoi(p)
	}
	if strings.EqualFold(u.Scheme, "https") {
		return 443, nil
	}
	return 80, nil
}

func hostListed(list []string, host string) bool {
	return slices.ContainsFunc(list, func(entry string) bool {
		entry = strings.ToLower(entry)
		if rest, ok := strings.CutPrefix(entry, "*."); ok {
			return strings.HasSuffix(host, "."+rest)
		}
		return host == entry
	})
}

// literal reads a host that is an IP address. A host that only looks like a number ("2130706433",
// "0x7f.1", "0177.0.0.1", "127.1") is refused: some resolvers read those as addresses, others do not,
// and no real name ends in a number.
func literal(host string) (ip netip.Addr, ok bool, err error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.Zone() != "" {
			return netip.Addr{}, false, fmt.Errorf("%w: an address with a zone", ErrPolicy)
		}
		return ip, true, nil
	}
	last := host[strings.LastIndex(host, ".")+1:]
	if strings.HasPrefix(last, "0x") || strings.Trim(last, "0123456789") == "" {
		return netip.Addr{}, false, fmt.Errorf("%w: %q is a number written in a way resolvers disagree on", ErrPolicy, host)
	}
	return netip.Addr{}, false, nil
}

func (c *Client) checkRedirect(req *http.Request, via []*http.Request) error {
	switch {
	case c.policy.MaxRedirects == 0:
		return http.ErrUseLastResponse
	case len(via) > c.policy.MaxRedirects:
		return fmt.Errorf("outbound: more than %d redirects", c.policy.MaxRedirects)
	case via[0].URL.Scheme == "https" && req.URL.Scheme != "https":
		return fmt.Errorf("%w: a redirect from HTTPS to %s", ErrPolicy, req.URL.Scheme)
	}
	return c.checkURL(req.URL)
}

// guardedDial resolves the host, refuses it if any answer is internal, and connects to the first
// answer that works, by address: the name is never resolved again.
func (c *Client) guardedDial(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	addrs, err := c.lookup(ctx, host)
	if err != nil {
		return nil, err
	}
	var failures []error
	for _, a := range addrs {
		conn, err := c.dial(ctx, network, net.JoinHostPort(a.String(), port))
		if err == nil {
			return conn, nil
		}
		failures = append(failures, err)
	}
	return nil, errors.Join(failures...)
}

func (c *Client) lookup(ctx context.Context, host string) ([]netip.Addr, error) {
	ip, isAddress, err := literal(strings.TrimSuffix(host, "."))
	if err != nil {
		return nil, err
	}
	addrs := []netip.Addr{ip}
	if !isAddress {
		if addrs, err = c.resolver.LookupNetIP(ctx, "ip", host); err != nil {
			return nil, err
		}
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("outbound: %q has no address", host)
	}
	// One internal answer refuses the host: a name must not be public for some visitors only.
	for _, a := range addrs {
		if err := c.allow(a); err != nil {
			return nil, fmt.Errorf("%w (%s)", err, host)
		}
	}
	return addrs, nil
}

// control checks the address a socket is about to connect to, the last line after the lookup.
func (c *Client) control(_ context.Context, _, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	return c.allow(ap.Addr())
}

func (c *Client) allow(a netip.Addr) error {
	a = a.Unmap()
	if slices.ContainsFunc(c.policy.Networks, func(p netip.Prefix) bool { return p.Contains(a) }) {
		return nil
	}
	if Internal(a) {
		return fmt.Errorf("%w: %s", ErrBlocked, a)
	}
	if c.policy.OnlyNetworks {
		return fmt.Errorf("%w: %s is not on a network the operator allows", ErrPolicy, a)
	}
	return nil
}
