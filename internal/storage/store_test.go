package storage

import (
	"context"
	"errors"
	"github.com/Ti2i1/SteadyNet/internal/core"
	"path/filepath"
	"testing"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func TestLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "store.db")
	s, err := Open(path)
	must(t, err)
	c := core.Decision{Alarm: core.Alarm{Device: "test", Rule: "usage", Message: "threshold"}, Breach: true}
	for i := 1; i <= 3; i++ {
		must(t, s.Write("live", nil, []core.Decision{c}, int64(i)))
	}
	a, err := s.Alarms("live")
	must(t, err)
	if len(a) != 1 || a[0].Opened != 1 {
		t.Fatal(a)
	}
	if !errors.Is(s.Ack("demo", a[0].ID, 4), ErrNotFound) {
		t.Fatal("cross-mode ACK")
	}
	must(t, s.Ack("live", a[0].ID, 4))
	if !errors.Is(s.Ack("live", a[0].ID, 5), ErrNotFound) {
		t.Fatal("duplicate ACK")
	}
	must(t, s.SetLimit("live", "abc", 72, 6))
	if s.SetLimit("live", "abc", 101, 6) == nil {
		t.Fatal("unbounded threshold")
	}
	must(t, s.Close())
	s, err = Open(path)
	must(t, err)
	defer s.Close()
	l, err := s.Limits("live")
	must(t, err)
	if l["abc"] != 72 {
		t.Fatal(l)
	}
	c.Clear = true
	c.Breach = false
	must(t, s.Write("live", nil, []core.Decision{c}, 10))
	c.Clear = false
	c.Breach = true
	must(t, s.Write("live", nil, []core.Decision{c}, 11))
	a, err = s.Alarms("live")
	must(t, err)
	if len(a) != 2 || a[0].Opened != 11 || a[0].Acked != 0 || a[1].Closed != 10 || a[1].Acked != 4 {
		t.Fatal(a)
	}
	audit, err := s.Audit("live")
	must(t, err)
	if len(audit) != 2 || audit[0].Value != 72 {
		t.Fatal(audit)
	}
	must(t, s.Prune(30, 20))
	a, err = s.Alarms("live")
	must(t, err)
	if len(a) != 1 {
		t.Fatal(a)
	}
}
func TestHistory(t *testing.T) {
	s, err := Open(":memory:")
	must(t, err)
	defer s.Close()
	for i := int64(0); i < 6; i++ {
		d := core.Device{Ports: []core.Port{{ID: "test", Point: core.Point{Time: i, RX: float64(i), Valid: i < 4}}}}
		must(t, s.Write("live", []core.Device{d}, nil, i))
		d.Ports[0].RX = 10
		must(t, s.Write("demo", []core.Device{d}, nil, i))
	}
	pts, err := s.History(context.Background(), "test", 0, 6, 2)
	must(t, err)
	if len(pts) != 3 || pts[0].RX != .5 || pts[1].RX != 2.5 || pts[2].Valid {
		t.Fatal(pts)
	}
	must(t, s.Prune(4, 4))
	pts, err = s.History(context.Background(), "test", 0, 6, 2)
	must(t, err)
	if len(pts) != 1 {
		t.Fatal(pts)
	}
}

func TestPreviousReleaseReadings(t *testing.T) {
	s, err := Open(":memory:")
	must(t, err)
	defer s.Close()

	incident := core.Decision{Breach: true, Alarm: core.Alarm{
		Rule: "usage", Device: "switch", Port: "adapter", Severity: "warning",
		Message: "Büro · LAN · Auslastung über 85 %",
	}}
	must(t, s.Write(core.Live, nil, []core.Decision{incident}, 300))
	alarms, err := s.Alarms(core.Live)
	must(t, err)
	if len(alarms) != 1 || alarms[0].Message != "Büro · LAN · Utilization reached 85%" {
		t.Fatal(alarms)
	}

	for _, unit := range [][2]string{{"U/min", "rpm"}, {"% rF", "% RH"}} {
		for i, name := range []string{unit[0], unit[1], "V DC"} {
			reading := float64(i + 1)
			sensor := core.Sensor{ID: "sensor", Unit: name, Status: "up", Value: &reading}
			d := core.Device{ID: unit[1], Sensors: []core.Sensor{sensor}}
			must(t, s.Write(core.Live, []core.Device{d}, nil, 300))
		}
		report := core.Trend{Start: 0, End: 600, Step: 300}
		must(t, s.SensorHistory(t.Context(), unit[1], "sensor", unit[1], &report))
		if len(report.Points) != 1 || report.Points[0].Samples != 2 || report.Points[0].Mean != 1.5 {
			t.Fatal(report)
		}
	}
}
