package core

import (
	"math"
	"testing"
	"time"
)

func TestRate(t *testing.T) {
	start := time.Unix(1000, 0)
	old := Counter{start, 1 << 60, 5, 64, 1}
	next := Counter{start.Add(2 * time.Second), 1<<60 + 21, 15, 64, 1}
	got := Rate(old, next, 0, 10*time.Second)
	if !got.Valid || got.RX != 84 || got.TX != 40 {
		t.Fatal(got)
	}
	for _, x := range []Counter{
		{start, old.RX, 5, 64, 1}, {next.At, 10, 5, 64, 1}, {next.At, old.RX, 5, 64, 2},
		{start.Add(time.Minute), old.RX, 5, 64, 1}, {next.At, old.RX, 5, 32, 1},
	} {
		if Rate(old, x, 0, 10*time.Second).Valid {
			t.Errorf("accepted %+v", x)
		}
	}
	old = Counter{start, math.MaxUint32 - 10, 15, 32, 1}
	next = Counter{start.Add(time.Second), 20, 20, 32, 1}
	got = Rate(old, next, 1000000000, 5*time.Second)
	if !got.Valid || got.RX != 248 || got.TX != 40 {
		t.Fatal(got)
	}
	next.At = start.Add(4 * time.Second)
	if Rate(old, next, 10000000000, 5*time.Second).Valid {
		t.Fatal("ambiguous counter")
	}
}
func TestThresholds(t *testing.T) {
	p := Port{Speed: 100, Threshold: 85, Status: "up", Point: Point{RX: 75, TX: 73, Valid: true}}
	for _, c := range []struct {
		v             float64
		breach, clear bool
	}{{75, false, true}, {85, true, false}, {84, false, false}, {82, false, false}, {81, false, true}} {
		p.RX = c.v
		decisions := Evaluate(Device{Status: "up", Ports: []Port{p}})
		g := decisions[2]
		if g.Breach != c.breach || g.Clear != c.clear {
			t.Fatal(c, g)
		}
	}
	p.Valid = false
	if len(Evaluate(Device{Status: "up", Ports: []Port{p}})) != 2 {
		t.Fatal("missing data cannot clear usage alarms")
	}
	if len(Evaluate(Device{Status: "down", Ports: []Port{p}})) != 1 {
		t.Fatal("cascading alarms")
	}
}
