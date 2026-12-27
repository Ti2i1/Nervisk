package monitor

import (
	"testing"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/core"
)

func TestBatchPublicationIsAtomic(t *testing.T) {
	e := open(t)
	now := time.Now()
	batch := func(status string) []observation {
		var rows []observation
		for _, id := range []string{"a", "b"} {
			rows = append(rows, observation{core.Reading{Device: core.Device{ID: id, Status: status, Name: id, Ports: []core.Port{{ID: id + ":1", Status: "up"}}}}, Interval})
		}
		return rows
	}
	if err := e.stage(batch("unknown")); err != nil {
		t.Fatal(err)
	}
	initial, _ := e.State(core.Live)
	if err := e.applyBatch(batch("up"), now); err != nil {
		t.Fatal(err)
	}
	up, _ := e.State(core.Live)
	if err := e.applyBatch(batch("down"), now.Add(Interval)); err != nil {
		t.Fatal(err)
	}
	down, _ := e.State(core.Live)
	for i := range initial.Devices {
		if initial.Devices[i].Status != "unknown" || up.Devices[i].Status != "up" || up.Devices[i].Ports[0].Status != "up" || down.Devices[i].Ports[0].Status != "unknown" {
			t.Fatal("previous snapshot changed in place")
		}
	}
	if len(down.Alarms) != 2 || len(up.Alarms) != 0 {
		t.Fatal("inconsistent alarm transitions")
	}
	if err := e.store.Close(); err != nil {
		t.Fatal(err)
	}
	if err := e.applyBatch(batch("up"), now.Add(2*Interval)); err == nil {
		t.Fatal("failed commit not reported")
	}
	after, _ := e.State(core.Live)
	if len(after.Alarms) != 2 || after.Devices[0].Status != "down" || after.Devices[1].Status != "down" || after.Time != down.Time {
		t.Fatal("failed batch changed state")
	}
}
