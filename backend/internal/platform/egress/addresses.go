package egress

import (
	"net/netip"
	"slices"
)

func prefixes(texts ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(texts))
	for i, text := range texts {
		out[i] = netip.MustParsePrefix(text)
	}
	return out
}

var (
	globalIPv6 = netip.MustParsePrefix("2000::/3")
	metadata   = prefixes("169.254.169.254/32", "168.63.129.16/32", "100.100.100.200/32", "fd00:ec2::254/128", "fd20:ce::254/128")
	private    = prefixes("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10", "fc00::/7")
	special    = prefixes(
		"0.0.0.0/8", "127.0.0.0/8", "169.254.0.0/16", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15",
		"198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/3", "2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20",
	)
)

func in(ranges []netip.Prefix, ip netip.Addr) bool {
	return slices.ContainsFunc(ranges, func(p netip.Prefix) bool { return p.Contains(ip) })
}

func allowed(ip netip.Addr, listed bool) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || ip.Zone() != "" || in(metadata, ip) || in(special, ip) {
		return false
	}
	if in(private, ip) {
		return listed
	}
	return ip.Is4() || globalIPv6.Contains(ip)
}
