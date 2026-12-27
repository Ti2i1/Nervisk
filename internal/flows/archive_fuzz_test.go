package flows

import (
	"net/netip"
	"testing"
)

func FuzzArchiveRoundTrip(f *testing.F) {
	f.Add(uint64(100), uint64(2), uint16(53), uint8(17), false)
	f.Add(^uint64(0), uint64(1), uint16(443), uint8(6), true)
	f.Fuzz(func(t *testing.T, octets, packets uint64, port uint16, protocol uint8, sampled bool) {
		c := new(Collector)
		r := record{endpoints{a4, b4, protocol, port}, octets, packets, sampled}
		addr := netip.MustParseAddr("192.0.2.1")
		c.record(addr, "IPFIX", []record{r, r}, 60)
		b := c.ring[0]
		sums, rows, err := b.encode()
		if err != nil {
			t.Fatal(err)
		}
		out, err := decodeMinute(60, sums, rows)
		if err != nil || len(out.rows) != 1 || out.summary()[addr] != b.summary()[addr] {
			t.Fatal("archive changed counters", err)
		}
	})
}
