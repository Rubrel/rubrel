package server

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// TrustedProxies are the networks of the reverse proxies and load balancers in front of the server. A
// connection from one of them may say who it is forwarding, in X-Forwarded-For; a connection from
// anywhere else never can, since a header can be made up to get a bucket and a lockout of one's own.
type TrustedProxies []netip.Prefix

// ParseTrustedProxies reads addresses and CIDR blocks separated by commas, such as "10.0.0.0/8, 172.18.0.2".
// The words "private" and "loopback" are not accepted: a network is named, so that trusting it is a choice.
func ParseTrustedProxies(list string) (TrustedProxies, error) {
	var proxies TrustedProxies
	for _, item := range strings.Split(list, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(item)
		if err != nil {
			addr, addrErr := netip.ParseAddr(item)
			if addrErr != nil {
				return nil, fmt.Errorf("%q is not an address or a CIDR block", item)
			}
			prefix = netip.PrefixFrom(addr.Unmap(), addr.Unmap().BitLen())
		}
		proxies = append(proxies, netip.PrefixFrom(prefix.Addr().Unmap(), unmappedBits(prefix)).Masked())
	}
	return proxies, nil
}

// unmappedBits turns the length of a prefix on an IPv4-mapped IPv6 address into its IPv4 length.
func unmappedBits(p netip.Prefix) int {
	if p.Addr().Is4In6() {
		return max(p.Bits()-96, 0)
	}
	return p.Bits()
}

func (t TrustedProxies) contains(a netip.Addr) bool {
	a = a.Unmap()
	for _, p := range t {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// behindProxies gives a request the address of the client the trusted proxies forwarded, in RemoteAddr,
// which every limit and every audit entry reads. X-Forwarded-For is read from its right: each proxy adds
// the address it received the request from, so the entries a trusted proxy wrote are the ones to believe,
// and the first one that is not a trusted proxy is the client. Entries to its left were written by the
// client itself and are never read. Without trusted proxies, or from a connection that is not one, or
// when an entry cannot be read, the address of the connection stays.
func behindProxies(next http.Handler, proxies TrustedProxies) http.Handler {
	if len(proxies) == 0 {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if client, ok := forwardedClient(r, proxies); ok {
			r = r.WithContext(r.Context())
			r.RemoteAddr = net.JoinHostPort(client.String(), "0")
		}
		next.ServeHTTP(w, r)
	})
}

func forwardedClient(r *http.Request, proxies TrustedProxies) (netip.Addr, bool) {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || !proxies.contains(peer.Addr()) {
		return netip.Addr{}, false
	}
	var hops []string
	for _, line := range r.Header.Values("X-Forwarded-For") {
		hops = append(hops, strings.Split(line, ",")...)
	}
	var client netip.Addr
	for i := len(hops) - 1; i >= 0; i-- {
		hop, ok := parseHop(hops[i])
		if !ok {
			return netip.Addr{}, false // an entry nobody can read is not a reason to believe the ones before it
		}
		client = hop
		if !proxies.contains(hop) {
			break
		}
	}
	return client, client.IsValid()
}

// parseHop reads an entry of X-Forwarded-For: an address, with a port or without, an IPv6 one possibly
// in brackets.
func parseHop(s string) (netip.Addr, bool) {
	s = strings.TrimSpace(s)
	if ap, err := netip.ParseAddrPort(s); err == nil {
		return ap.Addr().Unmap(), true
	}
	s = strings.TrimSuffix(strings.TrimPrefix(s, "["), "]")
	a, err := netip.ParseAddr(s)
	if err != nil || a.Zone() != "" {
		return netip.Addr{}, false
	}
	return a.Unmap(), true
}
