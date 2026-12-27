package watch

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/core"
)

func populatedMonitor() *Monitor {
	m := New(core.WatchConfig{Network: "test", Interval: 60})
	for i := 1; i <= 253; i++ {
		ip := netip.AddrFrom4([4]byte{192, 0, 2, byte(i)})
		m.peers[ip] = core.Peer{Network: "test", Address: ip.String(), Status: "up"}
	}
	m.state.History = make([]core.ProbeResult, 60)
	return m
}

func BenchmarkSnapshot(b *testing.B) {
	m := populatedMonitor()
	for b.Loop() {
		_ = m.Snapshot()
	}
}

func TestPeerSnapshotsRemainStable(t *testing.T) {
	lan, ok := localSegment(net.Interface{Name: "test", Flags: net.FlagUp | net.FlagBroadcast}, netip.MustParsePrefix("192.168.10.1/30"), adapterInfo{})
	if !ok {
		t.Fatal("no test LAN")
	}
	ip := netip.MustParseAddr("192.168.10.2")
	lan.cache = map[netip.Addr]string{ip: "00:11:22:33:44:55"}
	m := New(core.WatchConfig{Network: lan.ID, Interval: 60})
	m.list = func() ([]segment, error) { return []segment{lan}, nil }
	m.refreshNetworks()
	cached := m.Snapshot()
	m.echo = func(context.Context, netip.Addr, netip.Addr) (time.Duration, error) { return time.Millisecond, nil }
	var jobs sync.WaitGroup
	m.schedule(t.Context(), &jobs, 10, true)
	jobs.Wait()
	seen := m.Snapshot()
	lan.cache[ip] = "00:11:22:33:44:66"
	m.refreshNetworks()
	replaced := m.Snapshot()
	if cached.Peers[0].Status != "cached" || seen.Peers[0].Status != "up" || replaced.Peers[0].Status != "cached" || replaced.Peers[0].MAC == seen.Peers[0].MAC {
		t.Fatal(cached.Peers, seen.Peers, replaced.Peers)
	}
}

func TestManualWakeAndCancellation(t *testing.T) {
	m := New(core.WatchConfig{Interval: 60})
	called := make(chan struct{}, 2)
	m.list = func() ([]segment, error) { called <- struct{}{}; return nil, nil }
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	done := make(chan struct{})
	go func() { m.Run(ctx); close(done) }()
	for i := 0; i < 2; i++ {
		if i == 1 {
			m.CheckNow()
		}
		select {
		case <-called:
		case <-ctx.Done():
			t.Fatal("missed manual wake")
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("scheduler did not stop")
	}
}
