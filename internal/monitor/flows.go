package monitor

import (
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
