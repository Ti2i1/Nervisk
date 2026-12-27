package monitor

import (
	"context"
	"net/netip"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/core"
	"github.com/Ti2i1/SteadyNet/internal/flows"
)

func (e *Engine) Flows(mode string, minutes int, exporter string) (flows.Report, error) {
	var r flows.Report
	var ok bool
	switch mode {
	case core.Demo:
		r, ok = flows.Demo(time.Now(), minutes, exporter)
	case core.Live:
		r, ok = e.FlowCollector.Snapshot(time.Now(), minutes, exporter)
	}
	if !ok {
		return flows.Report{}, ErrInvalid
	}
	return r, nil
}

func (e *Engine) FlowArchiveError() error { return e.flowRestoreErr }

func (e *Engine) FlushFlows(ctx context.Context) error {
	if e.flowRestoreErr != nil {
		return e.flowRestoreErr
	}
	err := e.FlowCollector.Flush(ctx, e.store)
	e.flushFailed.Store(err != nil)
	return err
}

type VolumeHistory struct {
	Source  string        `json:"source"`
	Minutes int           `json:"retentionMinutes"`
	Points  []flows.Point `json:"points"`
}

// FlowHistory returns persisted, non-empty arrival minutes. Requests are
// inclusive Unix second ranges. Missing minutes are never filled with zero.
func (e *Engine) FlowHistory(ctx context.Context, start, end int64, exporter string) (VolumeHistory, error) {
	if start <= 0 || end < start || end/60-start/60 >= 1440 || end > time.Now().Unix()+60 {
		return VolumeHistory{}, ErrInvalid
	}
	if exporter != "" {
		a, err := netip.ParseAddr(exporter)
		if err != nil || a.Zone() != "" {
			return VolumeHistory{}, ErrInvalid
		}
	}
	out := VolumeHistory{Source: "live-minute-aggregates", Minutes: e.store.Budget().FlowHours * 60}
	points, err := flows.History(ctx, e.store, start/60, end/60, exporter)
	out.Points = points
	return out, err
}
