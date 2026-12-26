package events

import (
	"strings"
	"testing"

	snmp "github.com/gosnmp/gosnmp"
)

func TestSyslog(t *testing.T) {
	for _, tc := range []struct {
		packet, topic, body string
		severity            int
	}{
		{"<35>Oct 11 22:14:15 device sshd[181]: Login refused", "auth · sshd", "Login refused", 3},
		{`<165>1 2026-03-04T11:31:22Z edge switch - IF01 [info@101 value="x\]y"][d a="b"] Port 8 offline`, "local4 · switch · IF01", "Port 8 offline", 5},
		{"<134>1 - - nginx 22 - - Service ready", "local0 · nginx", "Service ready", 6},
		{"<0>message\r\npassword=private", "kern", "message password=[entfernt]", 0},
		{"<189>%SYS-5-CONFIG_I: Updated", "local7", "%SYS-5-CONFIG_I: Updated", 5},
	} {
		r, ok := parseSyslog([]byte(tc.packet))
		if !ok || r.Topic != tc.topic || r.Message != tc.body || r.Severity != tc.severity {
			t.Errorf("%q: %+v", tc.packet, r)
		}
	}
	for _, bad := range []string{"<192>bad", "<45>1 test", "hello", "<41>1 - - app - - [unclosed", "<8>\x00", "<12>\xff"} {
		if _, ok := parseSyslog([]byte(bad)); ok {
			t.Errorf("accepted %q", bad)
		}
	}
	r, ok := parseSyslog([]byte("<12>" + strings.Repeat("ü", 800)))
	if !ok || len(r.Message) > 1024 {
		t.Fatal("not bounded")
	}
}
func TestTrap(t *testing.T) {
	for _, version := range []snmp.SnmpVersion{snmp.Version1, snmp.Version2c} {
		p := snmp.SnmpPacket{Version: version, Community: "local-test-only", PDUType: snmp.SNMPv2Trap, RequestID: 35, Variables: []snmp.SnmpPDU{
			{Name: ".1.3.6.1.2.1.1.3.0", Type: snmp.TimeTicks, Value: uint32(2200)},
			{Name: trapOID, Type: snmp.ObjectIdentifier, Value: genericOID + "3"},
			{Name: ifIndexOID + "7", Type: snmp.Integer, Value: 7},
			{Name: ".1.3.6.1.2.1.1.5.0", Type: snmp.OctetString, Value: []byte("hidden")},
		}}
		if version == snmp.Version1 {
			p.PDUType = snmp.Trap
			p.SnmpTrap = snmp.SnmpTrap{Enterprise: ".1.3.6.1.4.1.9", GenericTrap: 2, AgentAddress: "192.0.2.9", Timestamp: 1200}
		}
		packet, err := p.MarshalMsg()
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := parseTrap(packet, "wrong"); ok {
			t.Fatal("wrong community accepted")
		}
		e, ok := parseTrap(packet, p.Community)
		if !ok || e.Message != "Verbindung getrennt · ifIndex 7 · "+genericOID+"3" || e.Severity != 3 {
			t.Fatalf("%v: %+v", version, e)
		}
		if _, ok := parseTrap(packet[:5], p.Community); ok {
			t.Fatal("truncated packet accepted")
		}
	}
}
