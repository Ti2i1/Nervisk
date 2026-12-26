package flows

import (
	"net/netip"
	"time"
)

// Demo uses documentation prefixes and does not open a socket.
func Demo(now time.Time, minutes int, exporter string) (Report, bool) {
	c := &Collector{enabled: true, exporters: []string{"192.0.2.1", "192.0.2.2"}}
	protocols := []uint8{6, 17, 6, 6, 17, 6, 50, 6, 17, 1, 6, 58}
	ports := []uint16{443, 443, 5432, 445, 53, 22, 0, 80, 123, 0, 993, 0}
	formats := []string{"IPFIX", "NetFlow v9"}
	for i := 0; i < 60; i++ {
		minute := now.Unix()/60 - int64(i)
		for n, sender := range c.exporters {
			records := make([]record, len(protocols))
			for j, proto := range protocols {
				s := netip.AddrFrom4([4]byte{192, 0, 2, byte(15 + j + 30*n)})
				d := netip.AddrFrom4([4]byte{198, 51, 100, byte(160 + (7*j+3*n)%9)})
				if j == 2 || j == 11 {
					s = netip.MustParseAddr("2001:db8:20::4")
					d = netip.MustParseAddr("2001:db8::40")
				}
				weight := int64(30 + (minute*17+int64(j*13+n*19))%67)
				packets := uint64(130000 * weight / int64((j+2)*(j+2)*(1+2*n)))
				records[j] = record{endpoints{s, d, proto, ports[j]}, packets * uint64(1230-58*j), packets, false}
			}
			c.record(netip.MustParseAddr(sender), formats[n], records, minute)
		}
	}
	return c.Snapshot(now, minutes, exporter)
}
