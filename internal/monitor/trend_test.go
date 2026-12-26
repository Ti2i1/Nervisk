package monitor

import (
	"testing"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/core"
)

func TestInstrumentHistoryAndState(t *testing.T) {
	e := open(t)
	now := time.Now().Truncate(30 * time.Minute)
	measure := func(off int, status string, reading float64) {
		at := now.Add(time.Duration(off) * time.Second)
		d := core.Device{ID: "switch", Status: "up", LastSeen: at.Unix(), Sensors: []core.Sensor{{ID: "entity/3", Unit: "°C", Value: &reading, Status: status, Name: "Optics"}}}
		if err := e.Apply(core.Reading{Device: d}, at, time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	measure(0, "up", -2)
	measure(45, "up", 19)
	measure(85, "up", 22)
	measure(301, "down", 25)
	state, _ := e.State(core.Live)
	if len(state.Alarms) != 1 || state.Alarms[0].Severity != "critical" {
		t.Fatal(state.Alarms)
	}
	measure(390, "unknown", 1200)
	state, _ = e.State(core.Live)
	if state.Alarms[0].Closed != 0 {
		t.Fatal("missing values cleared active issue")
	}
	hour, err := e.Trend(t.Context(), core.Live, "switch", "entity/3", 3)
	if err != nil || len(hour.Points) != 2 || hour.Points[0].Samples != 3 || hour.Points[0].Low != -2 || hour.Points[0].High != 22 || hour.Points[0].Mean != 13 {
		t.Fatal(hour, err)
	}
	week, err := e.Trend(t.Context(), core.Live, "switch", "entity/3", 168)
	if err != nil || len(week.Points) != 1 || week.Points[0].Mean != 16 || week.Points[0].Samples != 4 {
		t.Fatal(week, err)
	}
	if err = e.Apply(core.Reading{Device: core.Device{ID: "switch", Status: "down"}}, now.Add(8*time.Minute), time.Minute); err != nil {
		t.Fatal(err)
	}
	down, _ := e.State(core.Live)
	if len(down.Devices[0].Sensors) != 1 || down.Devices[0].Sensors[0].Value != nil || down.Devices[0].Sensors[0].Status != "unknown" {
		t.Fatal(down)
	}
	measure(600, "up", 12)
	after, _ := e.State(core.Live)
	for _, a := range after.Alarms {
		if a.Closed == 0 {
			t.Error("did not recover", a)
		}
	}
	if err = e.store.Prune(now.Unix()+900, 0); err != nil {
		t.Fatal(err)
	}
	old, err := e.Trend(t.Context(), core.Live, "switch", "entity/3", 168)
	if err != nil || len(old.Points) > 0 {
		t.Fatal(old, err)
	}
}
func TestDemoTrends(t *testing.T) {
	e := open(t)
	if err := e.Bootstrap(t.Context(), time.Now()); err != nil {
		t.Fatal(err)
	}
	trend, err := e.Trend(t.Context(), core.Demo, "demo-0", "entity/6", 24)
	if err != nil || len(trend.Points) != 288 || trend.Points[0].High >= 0 {
		t.Fatal(err, len(trend.Points))
	}
	if _, err = e.Trend(t.Context(), core.Live, "demo-0", "entity/6", 24); err == nil {
		t.Fatal("demo leaked")
	}
	if _, err = e.Trend(t.Context(), core.Demo, "demo-0", "entity/6", 9999); err == nil {
		t.Fatal("unbounded period")
	}
}
