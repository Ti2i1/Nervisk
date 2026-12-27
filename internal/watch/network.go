// Package watch observes local neighbors and runs periodic reachability checks.
package watch

import (
	"net"
	"net/netip"
	"slices"
	"strings"

	"github.com/Ti2i1/SteadyNet/internal/core"
)

type segment struct {
	core.LAN
	source netip.Addr
	prefix netip.Prefix
	cache  map[netip.Addr]string
}

type adapterInfo struct {
	prefixes []netip.Prefix
	gateway  netip.Addr
	cache    map[netip.Addr]string
}

// Limit active checks to the directly attached part of a private LAN.
// On a larger subnet, use only the /24 containing the local address.
func localSegment(nic net.Interface, address netip.Prefix, info adapterInfo) (segment, bool) {
	ip := address.Addr()
	if !ip.Is4() || !ip.IsPrivate() || address.Bits() > 30 ||
		nic.Flags&net.FlagUp == 0 || nic.Flags&net.FlagBroadcast == 0 ||
		nic.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
		return segment{}, false
	}
	prefix := netip.PrefixFrom(ip, max(address.Bits(), 24)).Masked()
	lan := core.LAN{Name: nic.Name, Address: ip.String(), Prefix: prefix.String()}
	if info.gateway.Is4() && info.gateway.IsPrivate() && address.Contains(info.gateway) && info.gateway != ip {
		lan.Gateway = info.gateway.String()
	}
	lan.ID = strings.Join([]string{lan.Name, nic.HardwareAddr.String(), lan.Prefix, lan.Gateway}, "|")
	return segment{LAN: lan, source: ip, prefix: prefix, cache: info.cache}, true
}

func networks() ([]segment, error) {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	info := adapterDetails(interfaces)
	var result []segment
	seen := map[string]bool{}
	for _, nic := range interfaces {
		if nic.Flags&net.FlagUp == 0 || nic.Flags&net.FlagBroadcast == 0 || nic.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		prefixes := info[nic.Index].prefixes
		if prefixes == nil {
			addresses, err := nic.Addrs()
			if err != nil {
				continue
			}
			for _, address := range addresses {
				if prefix, err := netip.ParsePrefix(address.String()); err == nil {
					prefixes = append(prefixes, prefix)
				}
			}
		}
		for _, prefix := range prefixes {
			lan, ok := localSegment(nic, prefix, info[nic.Index])
			if ok && !seen[lan.ID] {
				result = append(result, lan)
				seen[lan.ID] = true
			}
		}
	}
	// Prefer a network with a gateway, while keeping the OS order stable.
	slices.SortStableFunc(result, func(a, b segment) int {
		if (a.Gateway == "") == (b.Gateway == "") {
			return 0
		}
		if a.Gateway != "" {
			return -1
		}
		return 1
	})
	return result, nil
}

func (lan segment) host(ip netip.Addr) bool {
	return lan.prefix.Contains(ip) && ip != lan.source && ip != lan.prefix.Addr() && lan.prefix.Contains(ip.Next())
}

func (lan segment) targets() []netip.Addr {
	var ips []netip.Addr
	for ip := lan.prefix.Addr().Next(); lan.prefix.Contains(ip); ip = ip.Next() {
		if lan.host(ip) {
			ips = append(ips, ip)
		}
	}
	return ips
}
