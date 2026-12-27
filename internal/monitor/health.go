package monitor

import (
	"context"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/core"
	"github.com/Ti2i1/SteadyNet/internal/storage"
)

func (e *Engine) SetWindow(mode string, m core.Maintenance) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	n, ok := e.networks[mode]
	if !ok {
		return ErrInvalid
	}
	now := time.Now().Unix()
	if m.Start == 0 && m.End != 0 {
		m.Start = now
	}
	if m.End != 0 && (m.Start < now-60 || m.Start > now+90*Day || m.End <= max(now, m.Start) || m.End > m.Start+30*Day) {
		return fmt.Errorf("%w: check the maintenance start and end times", ErrInvalid)
	}
	index := slices.IndexFunc(n.state.Devices, func(d core.Device) bool { return d.ID == m.Device })
	if index < 0 {
		return storage.ErrNotFound
	}
	if err := e.store.SetWindow(mode, m, now); err != nil {
		return err
	}
	windows, err := e.store.Windows(mode, now)
	if err != nil {
		return err
	}
	n.state.Windows = windows
	d := n.state.Devices[index]
	d.Ports = slices.Clone(d.Ports)
	return e.publish(n, []core.Device{d}, now, false)
}
func (n *network) inMaintenance(device string, ts int64) bool {
	return slices.ContainsFunc(n.state.Windows, func(m core.Maintenance) bool { return m.Device == device && m.Active(ts) })
}

// Hour boundaries are UTC. The final bucket includes observations so far.
func (e *Engine) Report(ctx context.Context, mode string, hours int) (core.Report, error) {
	if hours != 24 && hours != 168 && hours != 720 {
		return core.Report{}, ErrInvalid
	}
	state, err := e.networkState(mode)
	if err != nil {
		return core.Report{}, err
	}
	now := state.Time
	step := int64(3600)
	if hours == 168 {
		step *= 6
	}
	if hours == 720 {
		step *= 24
	}
	end := (now/step + 1) * step
	start := end - int64(hours)*3600
	r := core.Report{Start: start, End: end, Step: step, Devices: map[string][]core.Health{}}
	for _, d := range state.Devices {
		bins := make([]core.Health, (end-start)/step)
		if mode == core.Demo {
			for i := range bins {
				ts := start + int64(i)*step
				total := int(min(step, now-ts)/300) + 1
				if ts+step <= now {
					total--
				}
				failed := 0
				if d.ID == "demo-6" {
					// Reproduce the final outage of the demo access point.
					overlap := min(now, ts+step) - max(now-960, ts)
					if overlap > 0 {
						failed = min(total, int(math.Ceil(float64(overlap)/300)))
					}
				}
				if d.ID == "demo-2" && i == len(bins)-5 {
					failed = min(total, 2)
				}
				h := core.Health{Up: total - failed, Down: failed}
				if d.Latency != nil {
					h.Timed = h.Up
					h.Milliseconds = *d.Latency * float64(h.Up)
				}
				for _, m := range state.Windows {
					if m.Device == d.ID && m.Active(now) && i == len(bins)-1 {
						h.Maintenance = 1
						if h.Down > 0 {
							h.Down--
						} else if h.Up > 0 {
							h.Up--
							if d.Latency != nil {
								h.Milliseconds -= *d.Latency
								h.Timed--
							}
						}
					}
				}
				bins[i] = h
			}
		}
		r.Devices[d.ID] = bins
	}
	if mode == core.Live {
		err = e.store.Report(ctx, &r)
	}
	return r, err
}
