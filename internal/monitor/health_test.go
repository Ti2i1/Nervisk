package monitor

import (
	"context"
	"testing"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/core"
)

func TestAvailabilityAndMaintenance(t *testing.T) {
	e := open(t)
	now := time.Now().Truncate(time.Second)
	apply := func(offset time.Duration, status string) {
		latency := 12.5
		d := core.Device{ID: "test", Status: status}
		if status == "up" {
			d.Latency = &latency
			d.Sent = 3
			d.Received = 2
		}
		if err := e.Apply(core.Reading{Device: d}, now.Add(offset*time.Second), 5*time.Second); err != nil {
			t.Fatal(err)
		}
	}
	apply(0, "up")
	m := core.Maintenance{Device: "test", Start: now.Unix() + 1, End: now.Unix() + 30}
	if err := e.SetWindow(core.Live, m); err != nil {
		t.Fatal(err)
	}
	apply(5, "down")
	state, _ := e.State(core.Live)
	if len(state.Alarms) != 0 || !state.Devices[0].Maintenance {
		t.Fatal(state)
	}
	apply(30, "down")
	state, _ = e.State(core.Live)
	if len(state.Alarms) != 1 || state.Devices[0].Maintenance {
		t.Fatal("half-open window", state)
	}
	apply(35, "unknown")
	apply(40, "up")
	for _, h := range []int{24, 168, 720} {
		report, err := e.Report(context.Background(), core.Live, h)
		if err != nil {
			t.Fatal(err)
		}
		var sum core.Health
		for _, bin := range report.Devices["test"] {
			sum.Up += bin.Up
			sum.Down += bin.Down
			sum.Timed += bin.Timed
			sum.Milliseconds += bin.Milliseconds
			sum.Maintenance += bin.Maintenance
			sum.Unknown += bin.Unknown
			sum.Sent += bin.Sent
			sum.Received += bin.Received
		}
		want := core.Health{Up: 2, Down: 1, Unknown: 1, Maintenance: 1, Timed: 2, Milliseconds: 25, Sent: 6, Received: 4}
		if sum != want {
			t.Errorf("%+v vs %+v", sum, want)
		}
	}
	if err := e.SetWindow(core.Live, core.Maintenance{Device: "test"}); err != nil {
		t.Fatal(err)
	}
	if err := e.SetWindow(core.Live, core.Maintenance{Device: "test", Start: now.Unix(), End: now.Unix() - 10}); err == nil {
		t.Fatal("invalid window accepted")
	}
	if _, err := e.Report(context.Background(), core.Live, 1); err == nil {
		t.Fatal("invalid report period accepted")
	}
}
