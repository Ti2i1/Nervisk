package monitor

import (
	"context"
	"github.com/Ti2i1/SteadyNet/internal/core"
	"github.com/Ti2i1/SteadyNet/internal/storage"
	"testing"
	"time"
)

func open(t *testing.T) *Engine {
	t.Helper()
	store, err := storage.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	e, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	return e
}
func TestDemo(t *testing.T) {
	e := open(t)
	ctx := context.Background()
	if err := e.Bootstrap(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	s, _ := e.State("demo")
	if len(s.Devices) != 9 || len(s.Alarms) < 2 {
		t.Fatal(s.Alarms)
	}
	if err := e.Ack("demo", s.Alarms[0].ID); err != nil {
		t.Fatal(err)
	}
	p := s.Devices[0].Ports[0]
	if err := e.SetLimit("demo", p.ID, 6); err != nil {
		t.Fatal(err)
	}
	next, _ := e.State("demo")
	if s.Devices[0].Ports[0].Threshold == 6 || next.Devices[0].Ports[0].Threshold != 6 {
		t.Fatal("mutation of previous state")
	}
	hist, err := e.History(ctx, "demo", p.ID, s.Time-3600, s.Time, 300)
	if err != nil {
		t.Fatal(err)
	}
	if hist.Points[len(hist.Points)-1] != p.Point {
		t.Fatal("last point")
	}
	if _, err = e.History(ctx, "live", p.ID, s.Time-3600, s.Time, 300); err == nil {
		t.Fatal("mixed source")
	}
}
func TestPolling(t *testing.T) {
	e := open(t)
	now := time.Now().Truncate(time.Second)
	apply := func(i int, status string) {
		at := now.Add(time.Duration(i) * Interval)
		r := core.Reading{Device: core.Device{ID: "router", Status: status, LastSeen: at.Unix(), Ports: []core.Port{{ID: "router:1", Speed: 800, Status: "up"}}}}
		if status == "up" {
			r.Counters = map[string]core.Counter{"router:1": {At: at, RX: uint64(i * 460), Bits: 64}}
		}
		if err := e.Apply(r, at, Interval); err != nil {
			t.Fatal(err)
		}
	}
	apply(0, "up")
	apply(1, "up")
	s, _ := e.State("live")
	if len(s.Alarms) != 1 || s.Alarms[0].Rule != "usage" {
		t.Fatal(s)
	}
	apply(2, "down")
	d, _ := e.State("live")
	if d.Devices[0].Ports[0].Valid || len(d.Alarms) != 2 || d.Devices[0].LastSeen != s.Time {
		t.Fatal(d)
	}
	apply(3, "up")
	back, _ := e.State("live")
	if back.Devices[0].Ports[0].Valid || back.Alarms[1].Closed == 0 {
		t.Fatal(back)
	}
}
