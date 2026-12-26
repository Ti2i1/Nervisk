package watch

import (
	"context"
	"errors"
	"net/netip"
	"sync"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/core"
)

type observation struct {
	address netip.Addr
	latency time.Duration
	err     error
}

// Spread out echo requests and bound in-flight work even on an empty LAN.
// The callback runs serially, never in the worker goroutines.
func scan(ctx context.Context, lan segment, targets []netip.Addr, echo echoFunc, record func(observation)) {
	jobs := make(chan netip.Addr)
	results := make(chan observation)
	var workers sync.WaitGroup
	for range min(len(targets), 8) {
		workers.Go(func() {
			for ip := range jobs {
				d, err := echo(ctx, lan.source, ip)
				select {
				case results <- observation{ip, d, err}:
				case <-ctx.Done():
					return
				}
			}
		})
	}
	defer workers.Wait()
	defer close(jobs)
	tick := time.NewTicker(25 * time.Millisecond)
	defer tick.Stop()
	pending := len(targets)
	for pending > 0 {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if len(targets) > 0 {
				select {
				case jobs <- targets[0]:
					targets = targets[1:]
				default:
				}
			}
		case r := <-results:
			record(r)
			pending--
		}
	}
}

// A cached address is not proof of reachability. Retain the last positive
// observation through timeouts and keep permission errors distinct from loss.
func observe(peer core.Peer, r observation, now int64) core.Peer {
	peer.Latency = 0
	switch {
	case r.err == nil:
		peer.Status = "up"
		peer.Latency = float64(r.latency) / float64(time.Millisecond)
		peer.LastSeen, peer.Misses = now, 0
	case errors.Is(r.err, errNoReply):
		peer.Misses++
		peer.Status = "warning"
		if peer.Misses >= 2 {
			peer.Status = "down"
		}
	default:
		peer.Status = "unknown"
	}
	return peer
}
