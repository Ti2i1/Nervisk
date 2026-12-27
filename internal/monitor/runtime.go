package monitor

import (
	"runtime"
	"runtime/metrics"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/storage"
)

// RuntimeHealth contains process and service counters only. Reachability of
// an individual target is separate from availability of the service.
type RuntimeHealth struct {
	FlowWriteErrors      uint64         `json:"flowWriteErrors"`
	UnsavedMinutes       uint64         `json:"unsavedFlowMinutes"`
	FlowArchiveAvailable bool           `json:"flowArchiveAvailable"`
	Status               string         `json:"status"`
	UptimeSeconds        int64          `json:"uptimeSeconds"`
	HeapBytes            uint64         `json:"heapBytes"`
	Goroutines           int            `json:"goroutines"`
	LastSample           int64          `json:"lastLocalSample"`
	InternalErrors       uint64         `json:"internalErrors"`
	Polling              PollStats      `json:"polling"`
	Budget               storage.Budget `json:"budget"`
	Space                storage.Space  `json:"space"`
	DroppedFlows         uint64         `json:"droppedFlowDatagrams"`
	RejectedSyslog       uint64         `json:"rejectedSyslog"`
	RejectedTraps        uint64         `json:"rejectedTraps"`
}

func (r *Registry) Health() RuntimeHealth {
	e := r.engine
	samples := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	metrics.Read(samples)
	h := RuntimeHealth{
		Status: "ok", UptimeSeconds: int64(time.Since(e.started) / time.Second),
		HeapBytes: samples[0].Value.Uint64(), Goroutines: runtime.NumGoroutine(),
		LastSample: e.lastSample.Load(), InternalErrors: e.internalErrors.Load(),
		Polling: r.Stats(), Budget: e.store.Budget(), Space: e.store.Space(),
		DroppedFlows: e.FlowCollector.Dropped(), RejectedSyslog: e.Syslog.Status().Rejected, RejectedTraps: e.Traps.Status().Rejected,
	}
	h.FlowWriteErrors, h.UnsavedMinutes = e.FlowCollector.ArchiveStats()
	h.FlowArchiveAvailable = e.flowRestoreErr == nil
	if !h.FlowArchiveAvailable || e.flushFailed.Load() || h.Space.Low || h.Polling.LastWriteFailed || time.Now().Unix()-h.LastSample > int64(3*Interval/time.Second) || r.ctx.Err() != nil {
		h.Status = "degraded"
	}
	return h
}
