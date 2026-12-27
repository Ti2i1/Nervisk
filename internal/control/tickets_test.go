package control

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestBoundedOneTimeLaunch(t *testing.T) {
	var tickets Tickets
	id, err := tickets.Issue(true)
	if err != nil {
		t.Fatal(err)
	}
	var accepted atomic.Int32
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			if reader, valid := tickets.Consume(id); valid {
				if !reader {
					t.Error("wrong role")
				}
				accepted.Add(1)
			}
		})
	}
	wg.Wait()
	if accepted.Load() != 1 {
		t.Fatal("launch link reuse")
	}
	for range 32 {
		if _, err = tickets.Issue(false); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = tickets.Issue(true); !errors.Is(err, ErrTicketsFull) {
		t.Fatal("unbounded tickets")
	}
	for k := range tickets.pending {
		tickets.pending[k] = ticket{expires: time.Now().Add(-time.Second)}
	}
	for k := range tickets.pending {
		if _, ok := tickets.Consume(k); ok {
			t.Fatal("expired launch")
		}
		break
	}
	if _, err = tickets.Issue(false); err != nil || len(tickets.pending) != 1 {
		t.Fatal("did not evict expired links", err)
	}
}
