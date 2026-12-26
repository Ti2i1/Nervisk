package collector

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/core"
	snmp "github.com/gosnmp/gosnmp"
)

func TestV3Policy(t *testing.T) {
	c := session(context.Background(), core.Target{Host: "::1", Version: "3", User: "reader", Port: 161}, core.Secret{Auth: "auth-example", Privacy: "privacy-example"})
	params, ok := c.SecurityParameters.(*snmp.UsmSecurityParameters)
	if !ok || c.Version != snmp.Version3 || c.MsgFlags != snmp.AuthPriv || params.AuthenticationProtocol != snmp.SHA256 || params.PrivacyProtocol != snmp.AES {
		t.Fatal("SNMPv3 must use authPriv")
	}
}
func TestCounters(t *testing.T) {
	base := table{3: {2: {Value: []byte("port3")}, 5: {Value: uint32(0xffffffff)}, 7: {Value: 2}, 8: {Value: 2}, 10: {Value: uint32(5)}, 16: {Value: uint32(8)}}}
	ext := table{3: {1: {Value: []byte("Te3")}, 6: {Value: uint64(1 << 58)}, 10: {Value: uint64(1 << 57)}, 15: {Value: uint32(10000)}, 19: {Value: 32}}}
	p, c := interfaces("test", base, ext, time.Now())
	counter := c["test:3"]
	if p[0].Name != "Te3" || p[0].Speed != 10_000_000_000 || counter.RX != 1<<58 || counter.Bits != 64 || counter.Epoch != 32 || p[0].Status != "disabled" {
		t.Fatal(p, c)
	}
	p, c = interfaces("test", base, nil, time.Now())
	if c["test:3"].Bits != 32 || p[0].Speed != 0 {
		t.Fatal(p, c)
	}
}

// Exercise the real BER encoder, UDP transport, request IDs and table walks
// against a tiny loopback agent. No device or network access is required.
func TestSNMPv2Loopback(t *testing.T) {
	server, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	fixture := map[string][]snmp.SnmpPDU{
		ifEntry: {
			{Name: ifEntry + ".2.4", Type: snmp.OctetString, Value: []byte("Uplink")},
			{Name: ifEntry + ".7.4", Type: snmp.Integer, Value: 1},
			{Name: ifEntry + ".8.4", Type: snmp.Integer, Value: 1},
		},
		ifXEntry: {
			{Name: ifXEntry + ".6.4", Type: snmp.Counter64, Value: uint64(8_000_000_000)},
			{Name: ifXEntry + ".10.4", Type: snmp.Counter64, Value: uint64(2_000_000_000)},
			{Name: ifXEntry + ".15.4", Type: snmp.Gauge32, Value: uint32(10000)},
		},
		entity: {
			{Name: entity + ".5.1", Type: snmp.Integer, Value: 3},
			{Name: entity + ".11.1", Type: snmp.OctetString, Value: []byte("DEMO0001")},
			{Name: entity + ".13.1", Type: snmp.OctetString, Value: []byte("Lab-9500")},
		},
		lldpLocal:       {{Name: lldpLocal + ".4", Type: snmp.OctetString, Value: []byte("Uplink")}},
		lldpManagement:  {{Name: lldpManagement + ".123.4.1.1.4.192.0.2.7", Type: snmp.Integer, Value: 2}},
		lldpRemote:      {{Name: lldpRemote + ".123.4.1", Type: snmp.OctetString, Value: []byte("Gi0/2")}},
		cdpCache + ".3": {{Name: cdpCache + ".3.4.3", Type: snmp.Integer, Value: 1}},
		cdpCache + ".4": {{Name: cdpCache + ".4.4.3", Type: snmp.OctetString, Value: []byte{192, 0, 2, 8}}},
		cdpCache + ".7": {{Name: cdpCache + ".7.4.3", Type: snmp.OctetString, Value: []byte("Fa0/22")}},
		lldpNames:       {{Name: lldpNames + ".123.4.1", Type: snmp.OctetString, Value: []byte("access-1")}},
		cdpNames:        {{Name: cdpNames + ".4.3", Type: snmp.OctetString, Value: []byte("access-2")}},
		ethernetDuplex:  {{Name: ethernetDuplex + ".4", Type: snmp.Integer, Value: 3}},
		ethernetFCS:     {{Name: ethernetFCS + ".4", Type: snmp.Counter32, Value: uint32(13)}},
		ciscoSensors: {
			{Name: ciscoSensors + ".1.2", Type: snmp.Integer, Value: 8},
			{Name: ciscoSensors + ".2.2", Type: snmp.Integer, Value: 9},
			{Name: ciscoSensors + ".3.2", Type: snmp.Integer, Value: 1},
			{Name: ciscoSensors + ".4.2", Type: snmp.Integer, Value: 421},
			{Name: ciscoSensors + ".5.2", Type: snmp.Integer, Value: 1},
		},
		ciscoMemory: {
			{Name: ciscoMemory + ".2.1", Type: snmp.OctetString, Value: []byte("Processor")},
			{Name: ciscoMemory + ".4.1", Type: snmp.Integer, Value: 1},
			{Name: ciscoMemory + ".5.1", Type: snmp.Gauge32, Value: uint32(400)},
			{Name: ciscoMemory + ".6.1", Type: snmp.Gauge32, Value: uint32(600)},
		},
		ciscoCPU: {{Name: ciscoCPU + ".1", Type: snmp.Gauge32, Value: uint32(32)}},
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		c := snmp.GoSNMP{Version: snmp.Version2c, Community: "test"}
		buf := make([]byte, 8192)
		for {
			n, from, err := server.ReadFromUDP(buf)
			if err != nil {
				return
			}
			req, err := c.SnmpDecodePacket(buf[:n])
			if err != nil {
				t.Error(err)
				return
			}
			resp := snmp.SnmpPacket{Version: req.Version, Community: req.Community, PDUType: snmp.GetResponse, RequestID: req.RequestID}
			if req.PDUType == snmp.GetRequest {
				resp.Variables = []snmp.SnmpPDU{
					{Name: system + ".1.0", Type: snmp.OctetString, Value: []byte("Cisco Catalyst")},
					{Name: system + ".2.0", Type: snmp.ObjectIdentifier, Value: ".1.3.6.1.4.1.9.1.1"},
					{Name: system + ".3.0", Type: snmp.TimeTicks, Value: uint32(6500)},
					{Name: system + ".5.0", Type: snmp.OctetString, Value: []byte("lab-core")},
				}
			} else if req.PDUType == snmp.GetBulkRequest {
				root := req.Variables[0].Name
				resp.Variables = append(fixture[root], snmp.SnmpPDU{Name: root + ".1000", Type: snmp.EndOfMibView})
			} else {
				t.Errorf("unexpected PDU %d", req.PDUType)
				return
			}
			raw, err := resp.MarshalMsg()
			if err != nil {
				t.Error(err)
				return
			}
			if _, err = server.WriteToUDP(raw, from); err != nil {
				return
			}
		}
	}()
	addr := server.LocalAddr().(*net.UDPAddr)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r := Poll(ctx, core.Target{ID: "test", Name: "Lab", Host: "127.0.0.1", Port: uint16(addr.Port), Protocol: "snmp", Version: "2c", Interval: 10}, core.Secret{Community: "test"})
	server.Close()
	<-done
	d := r.Device
	if d.Status != "up" || d.Kind != "switch" || d.Uptime != 65 || d.Vendor != "Cisco" || d.Model != "Lab-9500" || len(r.Links) != 2 || len(d.Ports) != 1 || r.Counters["test:4"].RX != 8_000_000_000 {
		t.Fatalf("%+v", r)
	}

	if d.Ports[0].Duplex != "Full duplex" || d.Ports[0].FCSErrors == nil || *d.Ports[0].FCSErrors != 13 || len(d.Sensors) != 4 || d.Sensors[3].ID != "network/latency" || *d.Sensors[0].Value != 32 || *d.Sensors[1].Capacity != 1000 || *d.Sensors[2].Value != 42.1 {
		t.Fatal(d.Ports, d.Sensors)
	}

	for _, link := range r.Links {
		if link.Port != "test:4" || link.Local != "Uplink" || (link.Source == "LLDP" && (link.Address != "192.0.2.7" || link.Remote != "Gi0/2")) || (link.Source == "CDP" && (link.Address != "192.0.2.8" || link.Remote != "Fa0/22")) {
			t.Fatal(link)
		}
	}
}
