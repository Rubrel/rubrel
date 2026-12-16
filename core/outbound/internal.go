package outbound

import "net/netip"

// ranges are the addresses no outgoing request reaches. The standard library's predicates cover
// loopback, private and link-local addresses, but not carrier-grade NAT (which holds some cloud
// metadata services), the reserved and documentation blocks, or the IPv6 forms that carry an IPv4
// address, so the list is written out and tested.
var ranges = mustPrefixes(
	"0.0.0.0/8",       // "this network"
	"10.0.0.0/8",      // private
	"100.64.0.0/10",   // carrier-grade NAT: 100.100.100.200 is Alibaba Cloud's metadata service
	"127.0.0.0/8",     // loopback
	"169.254.0.0/16",  // link-local: 169.254.169.254 is the metadata service of most clouds
	"172.16.0.0/12",   // private
	"192.0.0.0/24",    // IETF protocol assignments
	"192.0.2.0/24",    // documentation
	"192.88.99.0/24",  // 6to4 relays
	"192.168.0.0/16",  // private
	"198.18.0.0/15",   // benchmarking
	"198.51.100.0/24", // documentation
	"203.0.113.0/24",  // documentation
	"224.0.0.0/4",     // multicast
	"240.0.0.0/4",     // reserved, and the broadcast address
	"::/96",           // unspecified, loopback and the deprecated IPv4-compatible form
	"64:ff9b:1::/48",  // local-use NAT64
	"100::/64",        // discard
	"2001::/32",       // Teredo
	"2001:10::/28",    // ORCHID
	"2001:db8::/32",   // documentation
	"2002::/16",       // 6to4, which can name any IPv4 address
	"fc00::/7",        // unique local, among them fd00:ec2::254, the metadata service of AWS
	"fe80::/10",       // link-local
	"fec0::/10",       // site-local, deprecated
	"ff00::/8",        // multicast
)

// nat64 is the well-known prefix that carries an IPv4 address in its last four bytes.
var nat64 = netip.MustParsePrefix("64:ff9b::/96")

func mustPrefixes(list ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(list))
	for i, s := range list {
		out[i] = netip.MustParsePrefix(s)
	}
	return out
}

// Internal reports whether an address is one no outgoing request may reach. An IPv4 address mapped
// in IPv6 (::ffff:127.0.0.1) is the IPv4 address, and so is the one a NAT64 prefix carries.
func Internal(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsValid() || a.Zone() != "" {
		return true
	}
	if nat64.Contains(a) {
		b := a.As16()
		return Internal(netip.AddrFrom4([4]byte(b[12:])))
	}
	for _, p := range ranges {
		if p.Contains(a) {
			return true
		}
	}
	return !a.IsGlobalUnicast()
}
