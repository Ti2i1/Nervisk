package monitor

import (
	"container/heap"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/core"
)

// PollConfig limits network work independently from the number of readers.
type PollConfig struct {
	Workers    int
	MaxTargets int
	Timeout    time.Duration
	MaxBackoff time.Duration
}

func DefaultPollConfig() PollConfig {
	return PollConfig{Workers: 8, MaxTargets: 1000, Timeout: 20 * time.Second, MaxBackoff: 5 * time.Minute}
}

func (c PollConfig) Validate() error {
	if c.Workers < 1 || c.Workers > 32 || c.MaxTargets < 1 || c.MaxTargets > 1000 ||
		c.Timeout < time.Millisecond || c.Timeout > time.Minute || c.MaxBackoff < time.Second || c.MaxBackoff > time.Hour {
		return errors.New("invalid poll budget (1-32 workers, 1-1000 targets, timeout up to 60s and backoff up to 1h)")
	}
	return nil
}

type pollFunc func(context.Context, core.Target, time.Duration) core.Reading

type job struct {
	target core.Target
	ctx    context.Context
	cancel context.CancelFunc
	due    time.Time
	// Only the scheduler and publisher touch the heap under Registry.mu.
	position int
	failures int
}

type schedule []*job

func (q schedule) Len() int { return len(q) }
func (q schedule) Less(i, j int) bool {
	if q[i].due.Equal(q[j].due) {
		return q[i].target.ID < q[j].target.ID
	}
	return q[i].due.Before(q[j].due)
}
func (q schedule) Swap(i, j int) { q[i], q[j] = q[j], q[i]; q[i].position = i; q[j].position = j }
func (q *schedule) Push(v any)   { j := v.(*job); j.position = len(*q); *q = append(*q, j) }
func (q *schedule) Pop() any {
	a := *q
	i := len(a) - 1
	j := a[i]
	a[i] = nil
	*q = a[:i]
	j.position = -1
	return j
}

type completion struct {
	job    *job
	start  time.Time
	result observation
}

type Registry struct {
	ctx    context.Context
	cancel context.CancelFunc
	cfg    PollConfig
	engine *Engine
	poll   pollFunc

	mu        sync.Mutex
	closed    bool
	jobs      map[string]*job
	pending   schedule
	wake      chan struct{}
	ready     chan *job
	results   chan completion
	group     sync.WaitGroup
	writers   sync.WaitGroup
	closeOnce sync.Once

	busy            atomic.Int64
	polls           atomic.Uint64
	committed       atomic.Uint64
	failures        atomic.Uint64
	rejected        atomic.Uint64
	writeErrors     atomic.Uint64
	lastWriteFailed atomic.Bool
	timeouts        atomic.Uint64
	lagMillis       atomic.Int64
}

func StartRegistry(ctx context.Context, e *Engine) (*Registry, error) {
	return StartRegistryWithConfig(ctx, e, DefaultPollConfig())
}

func StartRegistryWithConfig(ctx context.Context, e *Engine, cfg PollConfig) (*Registry, error) {
	return startRegistry(ctx, e, pollTarget, cfg)
}

func startRegistry(parent context.Context, e *Engine, poll pollFunc, cfg PollConfig) (*Registry, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if err := parent.Err(); err != nil {
		return nil, err
	}
	targets, err := e.store.Targets()
	if err != nil {
		return nil, err
	}
	if len(targets) > cfg.MaxTargets {
		return nil, fmt.Errorf("stored inventory has %d targets, raise the configured limit of %d to monitor them all", len(targets), cfg.MaxTargets)
	}
	ctx, cancel := context.WithCancel(parent)
	r := &Registry{ctx: ctx, cancel: cancel, cfg: cfg, engine: e, poll: poll, jobs: make(map[string]*job, len(targets)),
		wake: make(chan struct{}, 1), ready: make(chan *job, cfg.MaxTargets), results: make(chan completion, 2*cfg.Workers)}
	initial := make([]observation, 0, len(targets))
	for _, t := range targets {
		initial = append(initial, placeholder(t))
	}
	if err = e.stage(initial); err != nil {
		cancel()
		return nil, err
	}
	for _, t := range targets {
		r.enqueue(t)
	}
	r.group.Go(r.dispatch)
	for range cfg.Workers {
		r.group.Go(r.worker)
	}
	r.writers.Go(r.publishResults)
	return r, nil
}

// Close cancels waiting and active checks, then drains completed work. No
// channels are closed while a worker can still write to them.
func (r *Registry) Close() {
	r.closeOnce.Do(func() {
		r.cancel()
		r.mu.Lock()
		r.closed = true
		r.mu.Unlock()
		r.group.Wait()
		close(r.results)
		r.writers.Wait()
	})
}

func (r *Registry) notify() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}
func (r *Registry) enqueue(t core.Target) {
	ctx, cancel := context.WithCancel(r.ctx)
	j := &job{target: t, ctx: ctx, cancel: cancel, due: time.Now()}
	r.jobs[t.ID] = j
	heap.Push(&r.pending, j)
	r.notify()
}

func (r *Registry) unschedule(j *job) {
	j.cancel()
	if j.position >= 0 {
		heap.Remove(&r.pending, j.position)
	}
	delete(r.jobs, j.target.ID)
	r.notify()
}

// One timer orders all targets by deadline. A target leaves the heap only
// once, and re-enters it only after its result is published.
func (r *Registry) dispatch() {
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	for r.ctx.Err() == nil {
		r.mu.Lock()
		var alarm <-chan time.Time
		for len(r.pending) > 0 {
			j := r.pending[0]
			if delay := time.Until(j.due); delay > 0 {
				timer.Reset(delay)
				alarm = timer.C
				break
			}
			if len(r.ready) == cap(r.ready) {
				break
			}
			heap.Pop(&r.pending)
			r.ready <- j
		}
		r.mu.Unlock()
		select {
		case <-r.ctx.Done():
			return
		case <-r.wake:
		case <-alarm:
		}
	}
}

func (r *Registry) worker() {
	for {
		select {
		case <-r.ctx.Done():
			return
		case j := <-r.ready:
			if len(r.ready) >= cap(r.ready)-r.cfg.Workers {
				r.notify()
			}
			if j.ctx.Err() != nil {
				continue
			}
			period := time.Duration(j.target.Interval) * time.Second
			started := time.Now()
			r.lagMillis.Store(max(0, started.Sub(j.due).Milliseconds()))
			r.busy.Add(1)
			reading := r.check(j, period)
			r.busy.Add(-1)
			if j.ctx.Err() != nil {
				continue
			}
			r.polls.Add(1)
			r.results <- completion{j, started, observation{reading, period}}
		}
	}
}

func (r *Registry) check(j *job, period time.Duration) (reading core.Reading) {
	ctx, cancel := context.WithTimeout(j.ctx, min(r.cfg.Timeout, period-time.Second))
	defer cancel()
	defer func() {
		if recover() != nil {
			reading = placeholder(j.target).reading
			reading.Device.Message = "Collector failed"
			reading.Device.Failure = "unknown"
			slog.Error("collector failed", "protocol", j.target.Protocol)
		}
	}()
	reading = r.poll(ctx, j.target, period)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		reading = placeholder(j.target).reading
		reading.Device.Status = "down"
		reading.Device.Failure = "timeout"
		reading.Device.Message = "Check timed out"
	} else if reading.Device.ID != j.target.ID {
		reading = placeholder(j.target).reading
		reading.Device.Message = "Invalid collector result"
		reading.Device.Failure = "unknown"
	}
	return reading
}

// Retry on a subsequent turn, without retaining a worker during backoff.
// For intervals longer than the cap the configured interval remains the floor.
func nextDelay(period, limit time.Duration, failures int) time.Duration {
	delay := period
	for i := 1; i < failures && delay < limit; i++ {
		delay = min(delay*2, limit)
	}
	return delay
}

func (r *Registry) publishResults() {
	const batchLimit = 32
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	for item := range r.results {
		var buf [batchLimit]completion
		buf[0] = item
		n := 1
		timer.Reset(3 * time.Millisecond)
	collect:
		for n < len(buf) {
			select {
			case next, ok := <-r.results:
				if !ok {
					break collect
				}
				buf[n] = next
				n++
			case <-timer.C:
				break collect
			}
		}
		r.commit(buf[:n])
	}
}

func (r *Registry) commit(done []completion) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	batch := make([]observation, 0, len(done))
	for _, result := range done {
		j := result.job
		if r.jobs[j.target.ID] != j {
			continue
		} // Removed while in flight.
		d := &result.result.reading.Device
		d.LastAttempt = result.start.Unix()
		if d.Status == "unknown" || d.Status == "down" {
			j.failures = min(j.failures+1, 16)
			r.failures.Add(1)
			if d.Failure == "" {
				d.Failure = "unknown"
				if d.Status == "down" {
					d.Failure = "offline"
				}
			}
			if d.Failure == "timeout" {
				r.timeouts.Add(1)
			}
		} else {
			j.failures = 0
		}
		j.due = result.start.Add(nextDelay(result.result.interval, r.cfg.MaxBackoff, j.failures))
		if j.due.Before(now.Add(time.Second)) {
			j.due = now.Add(time.Second)
		}
		d.NextPoll = j.due.Unix()
		batch = append(batch, result.result)
		if !r.closed {
			heap.Push(&r.pending, j)
		}
	}
	if len(batch) == 0 {
		return
	}
	err := r.engine.applyBatch(batch, now)
	r.lastWriteFailed.Store(err != nil)
	if err == nil {
		r.committed.Add(uint64(len(batch)))
	}
	if err != nil {
		count := r.writeErrors.Add(1)
		if count == 1 || count%100 == 0 {
			slog.Error("failed to commit polling batch", "devices", len(batch), "failed_batches", count)
		}
	}
	r.notify()
}

type PollStats struct {
	Committed       uint64 `json:"committed"`
	Targets         int    `json:"targets"`
	Limit           int    `json:"limit"`
	Workers         int    `json:"workers"`
	Busy            int64  `json:"busy"`
	Queued          int    `json:"queued"`
	PendingWrites   int    `json:"pendingWrites"`
	Polls           uint64 `json:"polls"`
	Failures        uint64 `json:"failures"`
	Timeouts        uint64 `json:"timeouts"`
	Rejected        uint64 `json:"rejected"`
	WriteErrors     uint64 `json:"writeErrors"`
	LastWriteFailed bool   `json:"lastWriteFailed"`
	DelayMs         int64  `json:"delayMs"`
}

func (r *Registry) Stats() PollStats {
	r.mu.Lock()
	defer r.mu.Unlock()
	queued := len(r.ready)
	now := time.Now()
	for _, j := range r.pending {
		if !j.due.After(now) {
			queued++
		}
	}
	return PollStats{Committed: r.committed.Load(), Targets: len(r.jobs), Limit: r.cfg.MaxTargets, Workers: r.cfg.Workers, Busy: r.busy.Load(), Queued: queued, PendingWrites: len(r.results),
		Polls: r.polls.Load(), Failures: r.failures.Load(), Timeouts: r.timeouts.Load(), Rejected: r.rejected.Load(), WriteErrors: r.writeErrors.Load(), LastWriteFailed: r.lastWriteFailed.Load(), DelayMs: r.lagMillis.Load()}
}
