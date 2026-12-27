package monitor

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/Ti2i1/SteadyNet/internal/collector"
	"github.com/Ti2i1/SteadyNet/internal/core"
	"github.com/Ti2i1/SteadyNet/internal/storage"
)

func (e *Engine) Trend(ctx context.Context, mode, device, metric string, hours int) (core.Trend, error) {
	var out core.Trend
	if hours != 3 && hours != 24 && hours != 168 {
		return out, ErrInvalid
	}
	state, err := e.networkState(mode)
	if err != nil {
		return out, err
	}
	i := slices.IndexFunc(state.Devices, func(d core.Device) bool { return d.ID == device })
	if i < 0 {
		return out, storage.ErrNotFound
	}
	d := state.Devices[i]
	j := slices.IndexFunc(d.Sensors, func(s core.Sensor) bool { return s.ID == metric && s.Unit != "" })
	if j < 0 {
		return out, storage.ErrNotFound
	}
	step := core.SensorInterval
	if hours == 168 {
		step = 1800
	}
	out.End = state.Time
	out.Start = out.End - out.End%step - int64(hours)*3600 + step
	out.Step = step
	out.Points = []core.TrendPoint{}
	if mode == core.Live {
		err = e.store.SensorHistory(ctx, device, metric, d.Sensors[j].Unit, &out)
		return out, err
	}
	index, err := strconv.Atoi(strings.TrimPrefix(device, "demo-"))
	if err != nil {
		return out, ErrInvalid
	}
	// Generate a sparse synthetic history only for the selected device.
	for start := out.Start; start <= out.End; start += step {
		p := core.TrendPoint{Time: start}
		for at := start; at < start+step && at <= out.End; at += step / 5 {
			for _, s := range collector.DemoSensors(index, at, d.Vendor == "Cisco") {
				if s.ID != metric || s.Value == nil {
					continue
				}
				x := *s.Value
				if p.Samples == 0 || x < p.Low {
					p.Low = x
				}
				if p.Samples == 0 || x > p.High {
					p.High = x
				}
				p.Mean += x
				p.Samples++
				break
			}
		}
		if p.Samples > 0 {
			p.Mean /= float64(p.Samples)
			out.Points = append(out.Points, p)
		}
	}
	return out, nil
}
