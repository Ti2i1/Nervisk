package watch

import (
	"encoding/binary"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

func adapterDetails(interfaces []net.Interface) map[int]adapterInfo {
	info := map[int]adapterInfo{}
	index := map[string]int{}
	for _, nic := range interfaces {
		index[nic.Name] = nic.Index
	}
	routes, _ := os.ReadFile("/proc/net/route")
	for _, line := range strings.Split(string(routes), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 8 || fields[1] != "00000000" || fields[7] != "00000000" {
			continue
		}
		flags, _ := strconv.ParseUint(fields[3], 16, 32)
		n, err := strconv.ParseUint(fields[2], 16, 32)
		if err != nil || n == 0 || flags&3 != 3 {
			continue
		}
		var ip [4]byte
		binary.NativeEndian.PutUint32(ip[:], uint32(n))
		info[index[fields[0]]] = adapterInfo{gateway: netip.AddrFrom4(ip)}
	}

	arp, _ := os.ReadFile("/proc/net/arp")
	for _, line := range strings.Split(string(arp), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 6 {
			continue
		}
		addr, err := netip.ParseAddr(fields[0])
		flags, _ := strconv.ParseUint(fields[2], 0, 32)
		if err != nil || !addr.Is4() || flags&2 == 0 {
			continue
		}
		idx := index[fields[5]]
		adapter := info[idx]
		if adapter.cache == nil {
			adapter.cache = map[netip.Addr]string{}
		}
		adapter.cache[addr] = fields[3]
		info[idx] = adapter
	}
	return info
}
