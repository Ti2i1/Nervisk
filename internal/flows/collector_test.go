package flows

import (
	"context"
	"math"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/ingest"
)

func TestMinuteBuckets(t *testing.T) {
	c := &Collector{exporters: []string{peer.Addr().String(), a4.String()}}
	now := time.Unix(700000, 0)
	c.receive(peer, v5Message(), now)
	c.receive(peer, sflowMessage(), now.Add(-4*time.Minute))
	c.receive(netip.AddrPortFrom(a4, 41), v5Message(), now.Add(-5*time.Minute))
	c.receive(peer, []byte{0}, now)
	five, ok := c.Snapshot(now, 5, "")
	if !ok || five.Dropped != 1 || five.Total.Records != 2 || five.Total.Bytes != 123600 || !five.Total.Sampled || five.Series[4].Packets != 12 || five.Series[0].Packets != 100 || len(five.Formats) != 2 || five.Ports[0].Name != "TCP / 443" {
		t.Fatalf("5-minute window %+v", five)
	}
	test, _ := c.Snapshot(now, 60, a4.String())
	if test.Total.Records != 1 || test.Total.Packets != 12 || test.Total.Sampled {
		t.Fatal(test.Total)
	}
	if _, ok := c.Snapshot(now, 5, "198.51.100.5"); ok {
		t.Fatal("unconfigured filter")
	}
	if _, ok := c.Snapshot(now, 61, ""); ok {
		t.Fatal("time window too large")
	}
	c.expire(now.Unix()/60 + 60)
	empty, _ := c.Snapshot(now, 60, "")
	if empty.Total.Records != 0 {
		t.Fatal(empty.Total)
	}
}
func TestUniqueLimitAndOverflow(t *testing.T) {
	now := time.Unix(700000, 0)
	c := new(Collector)
	for i := 1; i <= maxKeys+1; i++ {
		c.record(a4, "IPFIX", []record{{endpoints{a4, b4, 6, uint16(i)}, math.MaxUint64, 1, false}}, now.Unix()/60)
	}
	r, _ := c.Snapshot(now, 5, "")
	if r.Discarded != 1 || !r.Total.Overflow || r.Total.Bytes != math.MaxUint64 || r.Total.Records != maxKeys || len(r.Ports) != 10 {
		t.Fatal(r.Total, r.Discarded)
	}
}
func TestReception(t *testing.T) {
	l, err := ingest.Listen("127.0.0.1:0", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	c := new(Collector)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	end := make(chan error, 1)
	go func() { end <- c.Serve(ctx, l) }()
	conn, err := net.Dial("udp4", l.Address())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Write(v5Message()); err != nil {
		t.Fatal(err)
	}
	for {
		report, _ := c.Snapshot(time.Now(), 5, "")
		if report.Total.Records > 0 {
			if !report.Enabled || report.Total.Bytes != 3600 || len(report.Sources) != 1 || report.Sources[0].Name != a4.String() {
				t.Fatal(report)
			}
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("no record")
		case <-time.After(time.Millisecond):
		}
	}
	cancel()
	if err := <-end; err != nil {
		t.Fatal(err)
	}
}
func TestDemoSeparation(t *testing.T) {
	now := time.Unix(700000, 0)
	all, ok := Demo(now, 15, "")
	if !ok || len(all.Exporters) != 2 || len(all.Sources) != 10 || !all.Enabled || all.Total.Records != 360 {
		t.Fatal(all.Total)
	}
	first, _ := Demo(now, 15, all.Exporters[0])
	second, _ := Demo(now, 15, all.Exporters[1])
	if first.Total.Bytes+second.Total.Bytes != all.Total.Bytes {
		t.Fatal("split totals")
	}
	empty, _ := new(Collector).Snapshot(now, 15, "")
	if empty.Enabled || empty.Total.Bytes != 0 {
		t.Fatal("leaked simulated records")
	}
}
func BenchmarkFullHour(b *testing.B) {
	c := new(Collector)
	now := time.Unix(700000, 0)
	for n := range history {
		for i := range maxKeys {
			addr := netip.AddrFrom4([4]byte{10, byte(n), byte(i >> 8), byte(i)})
			c.record(a4, "NetFlow v9", []record{{endpoints{addr, b4, 6, 443}, uint64(2000 + i), 1, false}}, now.Unix()/60-int64(n))
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		r, _ := c.Snapshot(now, 60, "")
		if r.Total.Records != history*maxKeys {
			b.Fatal(r.Total)
		}
	}
}
