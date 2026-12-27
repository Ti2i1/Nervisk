package monitor

import (
	"context"
	"github.com/Ti2i1/SteadyNet/internal/core"
	"github.com/zalando/go-keyring"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestRegistry(t *testing.T) {
	s := httptest.NewServer(http.NotFoundHandler())
	defer s.Close()
	host, port, _ := net.SplitHostPort(s.Listener.Addr().String())
	n, _ := strconv.Atoi(port)
	e := open(t)
	r, err := StartRegistry(context.Background(), e)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	request := core.Enrollment{Target: core.Target{Name: "test", Host: host, Protocol: "http", Port: uint16(n), Interval: 5}}
	id, err := r.Add(request)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.Add(request); err == nil {
		t.Fatal("duplicate target")
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		current, _ := e.State("live")
		if len(current.Alarms) == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("not scheduled", current)
		}
		time.Sleep(10 * time.Millisecond)
	}
	r.Close()
	next, err := StartRegistry(context.Background(), e)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	if err := next.Remove(id); err != nil {
		t.Fatal(err)
	}
	current, _ := e.State("live")
	if len(current.Devices) != 0 || len(current.Alarms) != 1 || current.Alarms[0].Closed == 0 {
		t.Fatal("removal", current)
	}
	a, err := e.Audit("live")
	if err != nil || len(a) != 2 {
		t.Fatal(a, err)
	}
}
func TestKeyring(t *testing.T) {
	keyring.MockInit()
	defer keyring.MockRestore()
	room := core.Target{ID: "device", Name: "Switch", Host: "localhost", Protocol: "snmp", Version: "2c", Interval: 30}
	secret := core.Secret{Community: "sample"}
	e := open(t)
	r, err := startRegistry(t.Context(), e, func(ctx context.Context, _ core.Target, _ time.Duration) core.Reading {
		<-ctx.Done()
		return core.Reading{}
	}, DefaultPollConfig())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	id, err := r.Add(core.Enrollment{Target: room, Secret: secret})
	if err != nil {
		t.Fatal(err)
	}
	stored, err := e.store.Targets()
	if err != nil || len(stored) != 1 {
		t.Fatal(stored, err)
	}
	got, err := readSecret(stored[0])
	if err != nil || got != secret {
		t.Fatal("secret unavailable")
	}
	if err = r.Remove(id); err != nil {
		t.Fatal(err)
	}
	if _, err = readSecret(stored[0]); err == nil {
		t.Fatal("secret retained")
	}
	room.Profile = "LAB"
	if _, err := r.Add(core.Enrollment{Target: room}); err == nil {
		t.Fatal("disallowed profile")
	}
}
func TestTopology(t *testing.T) {
	n := network{state: core.State{Devices: []core.Device{{ID: "a", Name: "CORE"}, {ID: "b", Name: "other", Details: []core.Detail{{Label: "System name", Value: "edge"}}}}}, links: map[string][]core.Link{"a": {{From: "a", To: "EDGE", Source: "LLDP"}, {From: "a", To: "unknown", Source: "LLDP"}}, "b": {{From: "b", To: "core", Source: "CDP"}}}}
	n.rebuildLinks()
	if len(n.state.Links) != 1 || n.state.Links[0].To != "b" {
		t.Fatal(n.state.Links)
	}
}
