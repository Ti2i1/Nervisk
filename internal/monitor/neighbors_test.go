package monitor

import (
	"testing"

	"github.com/Ti2i1/SteadyNet/internal/core"
)

func TestNeighborConflicts(t *testing.T) {
	n := network{state: core.State{Devices: []core.Device{
		{ID: "a", Name: "CORE"},
		{ID: "b", Name: "SW-01", Address: "2001:db8:0::1"},
		{ID: "c", Name: "sw-01", Address: "192.0.2.3"},
		{ID: "d", Name: "edge", Address: "192.0.2.9"},
	}}, links: map[string][]core.Link{"a": {
		{From: "a", To: "sw-01", Source: "LLDP"},
		{From: "a", To: "SW-01", Address: "2001:db8::1", Source: "CDP"},
		{From: "a", To: "EDGE", Address: "192.0.2.3", Source: "LLDP"},
		{From: "a", To: "unknown", Source: "LLDP"},
		{From: "a", To: "edge.", Source: "LLDP"},
		{From: "a", To: "core", Source: "LLDP"},
	}}}
	n.rebuildLinks()
	r := n.state.Neighbors
	if len(r) != 6 || len(n.state.Links) != 2 || !r[0].Conflict || r[1].To != "b" || !r[2].Conflict || r[3].To != "" || r[3].Conflict || r[4].To != "d" || !r[5].Conflict {
		t.Fatal(n.state)
	}
}
