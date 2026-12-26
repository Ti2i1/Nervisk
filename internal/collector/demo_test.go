package collector

import (
	"context"
	"testing"
	"time"
)

func TestDemoConsistent(t *testing.T) {
	now := time.Unix(1_750_000_000, 0)
	devices, links := Demo(now)
	ids := map[string]bool{}
	for _, d := range devices {
		ids[d.ID] = true
		for _, p := range d.Ports {
			if ids[p.ID] || DemoPoint(p, now.Unix()) != p.Point || p.Usage() > 100 {
				t.Fatal(p)
			}
			ids[p.ID] = true
		}
	}
	for _, l := range links {
		if !ids[l.From] || !ids[l.To] || !ids[l.Port] {
			t.Fatal(l)
		}
	}
}
func TestLocal(t *testing.T) {
	r := Local(context.Background(), time.Now())
	if r.Device.Name == "" || r.Device.ID != "local" {
		t.Fatal(r.Device)
	}
	for _, p := range r.Device.Ports {
		if p.Name == "" || p.ID == "" {
			t.Fatal(p)
		}
	}
}
