package events

import (
	"context"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/core"
	"github.com/Ti2i1/SteadyNet/internal/ingest"
)

type Receiver struct {
	mu       sync.RWMutex
	address  string
	active   bool
	rejected atomic.Uint64
}

func (r *Receiver) Status() core.Receiver {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return core.Receiver{Address: r.address, Active: r.active, Rejected: r.rejected.Load()}
}

type Decoder func([]byte) (core.Event, bool)

func Syslog(data []byte) (core.Event, bool) { return parseSyslog(data) }
func Traps(community string) Decoder {
	return func(data []byte) (core.Event, bool) { return parseTrap(data, community) }
}

// Serve bounds both the on-disk write rate and the backlog. Shutdown closes
// the socket first, then drains the accepted events before closing storage.
func (r *Receiver) Serve(ctx context.Context, l *ingest.Listener, decode Decoder, appendBatch func([]core.Event) error) error {
	r.mu.Lock()
	r.address, r.active = l.Address(), true
	r.mu.Unlock()
	defer func() { r.mu.Lock(); r.active = false; r.mu.Unlock() }()
	queue := make(chan core.Event, 256)
	flushed := make(chan struct{})
	go func() {
		defer close(flushed)
		ticker := time.NewTicker(400 * time.Millisecond)
		defer ticker.Stop()
		batch := make([]core.Event, 0, 100)
		flush := func() {
			if len(batch) == 0 {
				return
			}
			if appendBatch(batch) != nil {
				r.rejected.Add(uint64(len(batch)))
			}
			clear(batch)
			batch = batch[:0]
		}
		for {
			select {
			case e, ok := <-queue:
				if !ok {
					flush()
					return
				}
				batch = append(batch, e)
				if len(batch) == cap(batch) {
					flush()
				}
			case <-ticker.C:
				flush()
			}
		}
	}()
	drop := func() { r.rejected.Add(1) }
	err := l.Serve(ctx, 8192, 100, func(src netip.AddrPort, buf []byte, now time.Time) {
		e, ok := decode(buf)
		if !ok {
			drop()
			return
		}
		e.Source, e.Time = src.Addr().Unmap().String(), now.Unix()
		select {
		case queue <- e:
		default:
			drop()
		}
	}, drop)
	close(queue)
	<-flushed
	return err
}
