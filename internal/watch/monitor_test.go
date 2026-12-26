package watch

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/core"
)

func TestLocalRange(t *testing.T) {
	nic := net.Interface{Name: "test", Flags: net.FlagUp | net.FlagBroadcast}
	for _, prefix := range []string{"192.0.2.1/24", "127.0.0.1/8", "10.0.0.1/32", "2001:db8::1/64"} {
		if _, ok := localSegment(nic, netip.MustParsePrefix(prefix), adapterInfo{}); ok {
			t.Fatal(prefix)
		}
	}
	lan, ok := localSegment(nic, netip.MustParsePrefix("10.2.3.4/8"), adapterInfo{})
	if !ok || lan.Prefix != "10.2.3.0/24" || len(lan.targets()) != 253 || lan.host(lan.source) {
		t.Fatal(lan)
	}
}

func TestScheduleAndDisconnection(t *testing.T) {
	lan, _ := localSegment(net.Interface{Name: "test", Flags: net.FlagUp | net.FlagBroadcast}, netip.MustParsePrefix("192.168.10.1/30"), adapterInfo{})
	cfg := core.WatchConfig{Network: lan.ID, Interval: 60}
	m := New(cfg)
	m.list = func() ([]segment, error) { return []segment{lan}, nil }
	m.refreshNetworks()
	m.echo = func(context.Context, netip.Addr, netip.Addr) (time.Duration, error) { return time.Millisecond, nil }
	var jobs sync.WaitGroup
	m.schedule(t.Context(), &jobs, 100, false)
	jobs.Wait()
	s := m.Snapshot()
	if len(s.Peers) != 1 || s.Peers[0].Status != "up" || s.NextScan != 160 || s.Scanning {
		t.Fatal(s)
	}
	m.echo = func(context.Context, netip.Addr, netip.Addr) (time.Duration, error) { return 0, errNoReply }
	for _, now := range []int64{140, 160, 220} {
		m.schedule(t.Context(), &jobs, now, false)
		jobs.Wait()
	}
	peer := m.Snapshot().Peers[0]
	if peer.Status != "down" || peer.Misses != 2 || peer.LastSeen != s.Peers[0].LastSeen {
		t.Fatal(peer)
	}
	if err := m.Configure(core.WatchConfig{Interval: 60}, func() error { return errors.New("busy") }); err == nil || m.Snapshot().Config != cfg {
		t.Fatal("failed save changed network")
	}
	m.list = func() ([]segment, error) { return nil, nil }
	m.refreshNetworks()
	if s = m.Snapshot(); len(s.Peers) != 0 || s.Notice == "" {
		t.Fatal(s)
	}
}

type responseCode int

func (code responseCode) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: int(code), Body: http.NoBody, Request: r}, nil
}

func TestInternetCheck(t *testing.T) {
	lookup := func(context.Context, string) ([]string, error) { return []string{"192.0.2.1"}, nil }
	for code, want := range map[responseCode]string{204: "up", 200: "warning", 302: "warning"} {
		dns, web := probe(t.Context(), lookup, code)
		if dns.Status != "up" || web.Status != want {
			t.Fatal(code, dns, web)
		}
	}
	dns, web := probe(t.Context(), func(context.Context, string) ([]string, error) { return nil, errors.New("no DNS") }, responseCode(204))
	if dns.Status != "down" || web.Status != "unknown" {
		t.Fatal(dns, web)
	}
}

func TestCancelActiveScan(t *testing.T) {
	lan, _ := localSegment(net.Interface{Name: "test", Flags: net.FlagUp | net.FlagBroadcast}, netip.MustParsePrefix("10.0.0.1/30"), adapterInfo{})
	m := New(core.WatchConfig{Network: lan.ID, Interval: 60})
	m.list = func() ([]segment, error) { return []segment{lan}, nil }
	started := make(chan struct{})
	m.echo = func(ctx context.Context, _, _ netip.Addr) (time.Duration, error) {
		close(started)
		<-ctx.Done()
		return 0, ctx.Err()
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	m.refreshNetworks()
	var jobs sync.WaitGroup
	m.schedule(ctx, &jobs, 100, true)
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("did not start")
	}
	if err := m.Configure(core.WatchConfig{Interval: 60}, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	jobs.Wait()
	if s := m.Snapshot(); s.Scanning || s.LastScan != 0 || len(s.Peers) != 0 || ctx.Err() != nil {
		t.Fatal(s)
	}
}
