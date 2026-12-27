package monitor

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/core"
	"github.com/Ti2i1/SteadyNet/internal/ingest"
	"github.com/Ti2i1/SteadyNet/internal/storage"
	"github.com/shirou/gopsutil/v4/process"
)

// Bounded histograms keep the measurement overhead constant, even for soak runs.
type latencyBins [60002]atomic.Int64

func (h *latencyBins) record(d time.Duration) {
	h[min(max(d.Milliseconds(), 0), int64(len(h)-1))].Add(1)
}
func (h *latencyBins) p95() int {
	var count int64
	for i := range h {
		count += h[i].Load()
	}
	left := count / 20
	for i := range h {
		count -= h[i].Load()
		if count <= left {
			return i
		}
	}
	return len(h) - 1
}

func labNumber(t *testing.T, name string, fallback, minVal, maxVal int) int {
	t.Helper()
	v := os.Getenv("SN_LAB_" + name)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < minVal || n > maxVal {
		t.Fatalf("invalid SN_LAB_%s", name)
	}
	return n
}

// TestLoadScenario exercises the production scheduler, publication, storage,
// serialization and optional flow receiver. The only traffic is loopback UDP.
// With no explicit duration this test does no work.
func TestLoadScenario(t *testing.T) {
	if os.Getenv("SN_LAB_SECONDS") == "" {
		t.Skip("opt in with SN_LAB_SECONDS")
	}
	seconds := labNumber(t, "SECONDS", 12, 2, 72*3600)
	count := labNumber(t, "DEVICES", 10, 0, 1000)
	ports := labNumber(t, "PORTS", 8, 0, 128)
	interval := labNumber(t, "INTERVAL", 5, 5, 3600)
	rate := labNumber(t, "FLOWS", 0, 0, 4000)
	duration := time.Duration(seconds) * time.Second
	dir := t.TempDir()
	file := filepath.Join(dir, "metrics.db")
	db, err := storage.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// Seed the isolated store for a startup burst. This includes a deliberate
	// 1000-target stress case beyond the original UI's enrollment limit.
	for i := range count {
		id := fmt.Sprintf("host-%04d", i)
		target := core.Target{ID: id, Name: id, Site: "Lab", Host: "127.0.0.1", Port: 80, Protocol: "tcp", Interval: interval}
		if err := db.AddTarget(target, time.Now().Unix()); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	seed, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	db, err = storage.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	engine, err := New(db)
	if err != nil {
		t.Fatal(err)
	}
	if err = engine.Bootstrap(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	var jobs sync.WaitGroup
	var problems, started, sent atomic.Int64
	var delays, queries latencyBins
	var first sync.Map
	var seen atomic.Int64
	poll := func(ctx context.Context, target core.Target, period time.Duration) core.Reading {
		now := time.Now()
		if prev, loaded := first.Swap(target.ID, now); loaded {
			delays.record(now.Sub(prev.(time.Time)) - period)
		} else {
			seen.Add(1)
		}
		started.Add(1)
		select {
		case <-ctx.Done():
			return core.Reading{}
		case <-time.After(2 * time.Millisecond):
		}
		r := core.Reading{Device: core.Device{ID: target.ID, Name: target.Name, Site: "Lab", Status: "up", LastSeen: now.Unix(), Kind: "switch", Source: "Lab", Ports: make([]core.Port, ports)}, Counters: make(map[string]core.Counter, ports)}
		for i := range ports {
			id := target.ID + ":" + strconv.Itoa(i)
			r.Device.Ports[i] = core.Port{ID: id, Name: "Gi" + strconv.Itoa(i), Status: "up", Speed: 1_000_000_000}
			r.Counters[id] = core.Counter{At: now, Bits: 64, RX: uint64(now.UnixMilli()) * 100, TX: uint64(now.UnixMilli()) * 10}
		}
		return r
	}
	// Include periodic local measurements. No active LAN or Internet checks.
	jobs.Go(func() { engine.Run(ctx, func(error) { problems.Add(1) }) })
	jobs.Go(func() { engine.Watch.Run(ctx) })
	if rate > 0 {
		l, err := ingest.Listen("127.0.0.1:0", "127.0.0.1")
		if err != nil {
			t.Fatal(err)
		}
		conn, err := net.Dial("udp4", l.Address())
		if err != nil {
			l.Close()
			t.Fatal(err)
		}
		jobs.Go(func() {
			if engine.FlowCollector.Serve(ctx, l) != nil {
				problems.Add(1)
			}
		})
		jobs.Go(func() {
			defer conn.Close()
			data := [72]byte{1: 5, 3: 1, 24: 192, 26: 2, 27: 1, 28: 198, 29: 51, 30: 100, 31: 40, 43: 4, 46: 8, 58: 1, 59: 187, 62: 6}
			ticker := time.NewTicker(20 * time.Millisecond)
			defer ticker.Stop()
			pending := 0
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					pending += rate
					for pending >= 50 {
						pending -= 50
						binary.BigEndian.PutUint32(data[16:], uint32(sent.Load()))
						data[27] = byte(sent.Load()%245) + 1
						if _, err := conn.Write(data[:]); err != nil {
							problems.Add(1)
						} else {
							sent.Add(1)
						}
					}
				}
			}
		})
	}
	proc, err := process.NewProcess(int32(os.Getpid()))
	if err != nil {
		t.Fatal(err)
	}
	cpu := func() float64 {
		v, err := proc.Times()
		if err != nil {
			t.Fatal(err)
		}
		return v.User + v.System
	}
	bytes := func() int64 {
		var n int64
		for _, p := range []string{file, file + "-wal", file + "-shm"} {
			if st, err := os.Stat(p); err == nil {
				n += st.Size()
			}
		}
		return n
	}
	initial := seed.Size()
	peakDisk := bytes()
	initialCPU := cpu()
	start := time.Now()
	reg, err := startRegistry(ctx, engine, poll, DefaultPollConfig())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); reg.Close(); jobs.Wait() }()
	var rss, heap uint64
	var maxQueue int64
	var goroutines int
	var firstSweep time.Duration
	var samples int64
	var lastWrite time.Time
	var previousRecords uint64
	var received uint64
	lastMinute := int64(0)
	lastFlow := int64(0)
	snapshot := func() {
		// Sum deltas in the current minute. Capture the previous minute on rollover.
		r, _ := engine.FlowCollector.Snapshot(time.Now(), 5, "")
		if len(r.Series) > 0 {
			newest := r.Series[len(r.Series)-1]
			if lastMinute != newest.Time {
				for _, p := range r.Series {
					if p.Time == lastMinute && p.Records >= previousRecords {
						received += p.Records - previousRecords
					}
				}
				previousRecords = 0
				lastMinute = newest.Time
			}
			if newest.Records >= previousRecords {
				received += newest.Records - previousRecords
			}
			previousRecords = newest.Records
		}
		lastFlow = int64(r.Dropped)
	}
	report := func(stage string, reopen time.Duration) {
		elapsed := time.Since(start)
		data := map[string]any{"stage": stage, "devices": count, "ports": ports, "intervalS": interval, "flowsPerS": rate, "elapsedS": elapsed.Seconds(), "peakRSS": rss, "peakHeap": heap, "peakGoroutines": goroutines, "cpuSeconds": cpu() - initialCPU, "dbGrowth": bytes() - initial, "dbBytes": bytes(), "peakDisk": peakDisk, "queuePeak": maxQueue, "polls": started.Load(), "unique": seen.Load(), "firstSweepMs": firstSweep.Milliseconds(), "pollDelayP95ms": delays.p95(), "queryP95ms": queries.p95(), "queries": samples, "flowSent": sent.Load(), "flowReceived": received, "flowDropped": lastFlow, "flowGap": sent.Load() - int64(received), "errors": problems.Load(), "reopenMs": reopen.Milliseconds()}
		b, _ := json.Marshal(data)
		fmt.Println("SN_RESULT", string(b))
	}
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for now := range ticker.C {
		elapsed := now.Sub(start)
		if elapsed >= duration {
			break
		}
		maxQueue = max(maxQueue, int64(len(reg.ready)))
		goroutines = max(goroutines, runtime.NumGoroutine())
		if firstSweep == 0 && count > 0 && seen.Load() == int64(count) {
			firstSweep = elapsed
		}
		if elapsed/time.Second >= time.Duration(samples) {
			before := time.Now()
			state, err := engine.State(core.Live)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = json.Marshal(state); err != nil {
				t.Fatal(err)
			}
			queries.record(time.Since(before))
			samples++
			m, err := proc.MemoryInfo()
			if err != nil {
				t.Fatal(err)
			}
			rss = max(rss, m.RSS)
			var ms runtime.MemStats
			runtime.ReadMemStats(&ms)
			heap = max(heap, ms.HeapAlloc)
			snapshot()
			peakDisk = max(peakDisk, bytes())
			if peakDisk > 2<<30 {
				t.Fatal("lab stopped at 2 GiB safety limit")
			}
			if lastWrite.IsZero() {
				lastWrite = now
			}
			if now.Sub(lastWrite) >= time.Minute {
				report("progress", 0)
				lastWrite = now
			}
		}
	}
	cancel()
	reg.Close()
	jobs.Wait()
	snapshot()
	if err := engine.FlushFlows(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	restart := time.Now()
	second, err := storage.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	next, err := New(second)
	if err != nil {
		t.Fatal(err)
	}
	targets, err := second.Targets()
	if err != nil || len(targets) != count || next == nil {
		t.Fatal("restart inventory", err)
	}
	reopen := time.Since(restart)
	if next.FlowArchiveError() != nil {
		t.Fatal(next.FlowArchiveError())
	}
	if rate > 0 && seconds < 3500 {
		restored, _ := next.FlowCollector.Snapshot(time.Now(), 60, "")
		if restored.Total.Records != received {
			t.Fatal("flow count changed on restart", restored.Total.Records, received)
		}
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
	report("complete", reopen)
	if problems.Load() != 0 {
		t.Fatal("collector errors")
	}
}
