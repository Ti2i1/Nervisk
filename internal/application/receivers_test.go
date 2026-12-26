package application

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	snmp "github.com/gosnmp/gosnmp"
)

func TestEventReceivers(t *testing.T) {
	t.Setenv("STEADYNET_TRAP_COMMUNITY", "test-community")
	dir := t.TempDir()
	a, err := Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := a.StartReceivers(&Receivers{syslog: "127.0.0.1:0", traps: "127.0.0.1:0", sources: "127.0.0.1"}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	wait := func(condition func() bool) {
		t.Helper()
		for !condition() {
			select {
			case <-ctx.Done():
				t.Fatal("receiver timeout")
			case <-time.After(5 * time.Millisecond):
			}
		}
	}
	wait(func() bool { return a.Engine.Traps.Status().Active && a.Engine.Syslog.Status().Active })
	send := func(bind string, b []byte) {
		c, err := net.Dial("udp4", bind)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		if _, err := c.Write(b); err != nil {
			t.Fatal(err)
		}
	}
	msg := []byte("<37>Oct 11 22:14:15 fake.example test: port failed token=hidden")
	send(a.Engine.Syslog.Status().Address, msg)
	send(a.Engine.Syslog.Status().Address, msg)
	for _, community := range []string{"wrong", "test-community"} {
		p := snmp.SnmpPacket{Version: snmp.Version2c, Community: community, PDUType: snmp.SNMPv2Trap, RequestID: 35, Variables: []snmp.SnmpPDU{
			{Name: ".1.3.6.1.2.1.1.3.0", Type: snmp.TimeTicks, Value: uint32(2200)},
			{Name: ".1.3.6.1.6.3.1.1.4.1.0", Type: snmp.ObjectIdentifier, Value: ".1.3.6.1.6.3.1.1.5.3"},
		}}
		b, err := p.MarshalMsg()
		if err != nil {
			t.Fatal(err)
		}
		send(a.Engine.Traps.Status().Address, b)
	}
	wait(func() bool {
		journal, err := a.Engine.Journal(ctx, "live", "", 7, "")
		if err != nil {
			t.Fatal(err)
		}
		var count int64
		for _, e := range journal.Items {
			if e.Source != "127.0.0.1" || strings.Contains(e.Message, "hidden") {
				t.Fatalf("invalid source or redaction: %+v", e)
			}
			count += e.Count
		}
		return count == 3 && journal.Traps.Rejected == 1
	})
	r, err := a.Engine.Journal(ctx, "live", "trap", 4, "")
	if err != nil || len(r.Items) != 1 || r.Items[0].Severity != 3 {
		t.Fatal(err, r)
	}
	demo, err := a.Engine.Journal(ctx, "demo", "syslog", 4, "gi1")
	if err != nil || len(demo.Items) != 1 || demo.Items[0].Device != "demo-2" {
		t.Fatal(err, demo)
	}
}
func TestInvalidReceivers(t *testing.T) {
	t.Setenv("STEADYNET_TRAP_COMMUNITY", "")
	a, err := Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	for _, r := range []Receivers{
		{traps: "127.0.0.1:0", sources: "127.0.0.1"},
		{syslog: "127.0.0.1:0"},
		{flows: "127.0.0.1:0", exporters: "127.0.0.1", syslog: "0.0.0.0:0", sources: "127.0.0.1"},
		{sources: "127.0.0.1"},
	} {
		if err := a.StartReceivers(&r); err == nil {
			t.Fatalf("invalid config %+v", r)
		}
	}
}
