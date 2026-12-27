package monitor

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/core"
)

func seedTargets(t *testing.T, e *Engine, count int) {
	t.Helper()
	for i := range count {
		id := fmt.Sprintf("device-%03d", i)
		if err := e.store.AddTarget(core.Target{ID: id, Name: id, Protocol: "tcp", Port: 80, Host: "localhost", Interval: 5}, 1); err != nil {
			t.Fatal(err)
		}
	}
}
func awaitPoll(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("poll condition timed out")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestPollBudgetFairnessAndTimeout(t *testing.T) {
	e := open(t)
	seedTargets(t, e, 40)
	cfg := DefaultPollConfig()
	cfg.MaxTargets = 40
	cfg.Workers = 2
	cfg.Timeout = 150 * time.Millisecond
	var active, peak atomic.Int64
	var starts sync.Map
	poll := func(ctx context.Context, target core.Target, _ time.Duration) core.Reading {
		n := active.Add(1)
		defer active.Add(-1)
		for old := peak.Load(); n > old && !peak.CompareAndSwap(old, n); old = peak.Load() {
		}
		if _, ok := starts.LoadOrStore(target.ID, true); ok {
			t.Errorf("duplicate check for %s", target.ID)
		}
		if target.ID == "device-000" {
			<-ctx.Done()
		}
		if target.ID == "device-001" {
			panic("isolated collector failure")
		}
		return core.Reading{Device: core.Device{ID: target.ID, Status: "up", LastSeen: time.Now().Unix()}}
	}
	r, err := startRegistry(t.Context(), e, poll, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if _, err = r.Add(core.Enrollment{Target: core.Target{Name: "extra", Protocol: "tcp", Port: 80, Host: "localhost", Interval: 5}}); !errors.Is(err, ErrInvalid) {
		t.Fatal("overloaded admission", err)
	}
	// Workers may finish out of order. Completion of the last ID does
	// not imply that every earlier result has reached the batch writer.
	awaitPoll(t, func() bool {
		s, _ := e.State(core.Live)
		for _, d := range s.Devices {
			if d.LastAttempt == 0 {
				return false
			}
		}
		return true
	})
	stats := r.Stats()
	if peak.Load() != 2 || stats.Polls != 40 || stats.Committed != 40 || stats.Timeouts != 1 || stats.Rejected != 1 || stats.Failures != 2 || stats.WriteErrors != 0 {
		t.Fatal(stats, peak.Load())
	}
	state, _ := e.State(core.Live)
	if state.Devices[0].Failure != "timeout" || state.Devices[1].Failure != "unknown" || state.Devices[2].LastAttempt == 0 || state.Devices[2].NextPoll == 0 {
		t.Fatal("classification or retry missing")
	}
	r.Close()
	if active.Load() != 0 {
		t.Fatal("in-flight poll leaked")
	}
	cfg.MaxTargets = 20
	if _, err = startRegistry(t.Context(), e, poll, cfg); err == nil {
		t.Fatal("silently omitted existing targets")
	}
	cfg.Workers = 0
	if err := cfg.Validate(); err == nil {
		t.Fatal("invalid budget accepted")
	}
}

func TestRemoveDuringPollAndRestart(t *testing.T) {
	e := open(t)
	seedTargets(t, e, 2)
	started := make(chan string, 2)
	poll := func(ctx context.Context, target core.Target, _ time.Duration) core.Reading {
		started <- target.ID
		<-ctx.Done()
		return core.Reading{Device: core.Device{ID: target.ID, Status: "down"}}
	}
	r, err := startRegistry(t.Context(), e, poll, DefaultPollConfig())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	awaitPoll(t, func() bool { return len(started) == 2 })
	id := <-started
	if err = r.Remove(id); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(r.Close)
	}
	wg.Wait()
	state, _ := e.State(core.Live)
	if len(state.Alarms) != 0 || len(state.Devices) != 1 || state.Devices[0].ID == id {
		t.Fatal("published canceled work")
	}
	next, err := startRegistry(t.Context(), e, poll, DefaultPollConfig())
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	awaitPoll(t, func() bool { return len(started) == 2 })
	if <-started != <-started {
		t.Fatal("restarted a removed job")
	}
}

func TestBackoffAndRecovery(t *testing.T) {
	for failed, want := range []int{5, 5, 10, 20, 40, 60, 60} {
		if got := nextDelay(5*time.Second, time.Minute, failed); got != time.Duration(want)*time.Second {
			t.Fatal(failed, got)
		}
	}
	if nextDelay(time.Hour, time.Minute, 10) != time.Hour {
		t.Fatal("backoff accelerated a slow target")
	}
}
