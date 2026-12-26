package collector

import (
	"fmt"
	"github.com/Ti2i1/SteadyNet/internal/core"
	"hash/fnv"
	"math"
	"time"
)

// Demo is a deterministic network on documentation-only addresses. It never
// opens a socket. Device IDs and synthetic counters stay out of live storage.
func Demo(now time.Time) ([]core.Device, []core.Link) {
	type spec struct {
		name, vendor, model, kind, site string
		count                           int
	}
	specs := []spec{
		{"CORE-SW-01", "Cisco", "Catalyst 9500", "switch", "Berlin", 12},
		{"EDGE-FW-01", "Fortinet", "FortiGate 100F", "firewall", "Berlin", 4},
		{"DIST-SW-02", "Cisco", "Catalyst 9300", "switch", "Berlin", 8},
		{"VPN-RTR-01", "Juniper", "SRX300", "router", "Hamburg", 4},
		{"NAS-01", "Synology", "RS3621xs+", "server", "Berlin", 2},
		{"WLAN-AP-01", "Aruba", "AP-515", "ap", "Berlin", 1},
		{"WLAN-AP-02", "Aruba", "AP-515", "ap", "Berlin", 1},
		{"ACCESS-SW-01", "Cisco", "Catalyst 9200", "switch", "Hamburg", 6},
		{"APP-SRV-01", "Dell", "PowerEdge R650", "server", "Berlin", 2},
	}
	ts := now.Unix()
	devices := make([]core.Device, 0, len(specs))
	for i, s := range specs {
		delay := float64(4+i*3)/10 + math.Abs(math.Sin(float64(ts)/32+float64(i)))*0.43
		d := core.Device{ID: fmt.Sprintf("demo-%d", i), Name: s.name, Kind: s.kind, Site: s.site, Model: s.model, Vendor: s.vendor,
			Status: "up", Source: "Simulation", Address: fmt.Sprintf("192.0.2.%d", i+10), LastSeen: ts,
			Latency: &delay, Uptime: uint64(ts%(86400*12) + int64(i+1)*86400*14)}
		if s.site == "Hamburg" {
			d.Address = fmt.Sprintf("198.51.100.%d", i+10)
			delay += 8.7
		}
		if i == 6 {
			d.Status = "down"
			d.Message = "Keine Antwort im Demo-Netz"
			d.LastSeen = ts - 960
			d.Latency = nil
			d.Uptime = 0
		}
		d.Details = []core.Detail{
			{Label: "Seriennummer", Value: fmt.Sprintf("DEMO-%04d", i+1)},
			{Label: "CPU", Value: fmt.Sprintf("%d %%", 19+2*i+int(5*math.Sin(float64(ts)/61)))},
			{Label: "RAM", Value: fmt.Sprintf("%d %%", 42+i*3)},
			{Label: "Temperatur", Value: fmt.Sprintf("%d °C", 38+i)},
		}
		if s.vendor == "Cisco" {
			d.Details = append(d.Details, core.Detail{Label: "Software", Value: "IOS XE 17.12.4"}, core.Detail{Label: "Flash", Value: "4,6 / 16 GB"}, core.Detail{Label: "Netzteile", Value: "2 / 2 OK"}, core.Detail{Label: "Lüfter", Value: "4.120 U/min"}, core.Detail{Label: "SFP+ · Uplink", Value: "42 °C · 3,30 V"}, core.Detail{Label: "Optik RX / TX", Value: "−3,2 / −1,1 dBm"})
		}
		for j := 0; j < s.count; j++ {
			speed := uint64(1_000_000_000)
			name := fmt.Sprintf("Gi1/0/%d", j+1)
			if i == 0 && j < 6 || i == 2 && j < 2 || s.kind == "server" || i == 1 && j == 0 {
				speed *= 10
				name = fmt.Sprintf("Te1/0/%d", j+1)
			}
			if s.kind != "switch" {
				name = fmt.Sprintf("eth%d", j)
			}
			p := core.Port{ID: fmt.Sprintf("%s:%d", d.ID, j+1), Name: name, Speed: speed, MAC: fmt.Sprintf("02:00:00:00:%02x:%02x", i, j+1), MTU: 1500, Duplex: "full", Status: "up"}
			if i == 0 {
				p.Alias = []string{"WAN-Uplink", "Distribution", "Standort Hamburg", "Storage", "Anwendungen", "Backup", "Büro 1", "Büro 2", "VoIP", "Drucker", "Management", "Reserve"}[j]
			}
			if i == 0 && j == 11 {
				p.Status = "disabled"
			}
			if i == 2 && j == 2 {
				p.Alias = "WLAN-AP-01"
				p.Discards = 42
				p.Errors = 3
			}
			if i == 6 {
				p.Status = "unknown"
			}
			p.Point = DemoPoint(p, ts)
			d.Ports = append(d.Ports, p)
		}
		devices = append(devices, d)
	}
	links := []core.Link{}
	for _, pair := range [][3]int{{0, 1, 0}, {0, 2, 1}, {0, 3, 2}, {0, 4, 3}, {0, 8, 4}, {2, 5, 2}, {2, 6, 3}, {3, 7, 1}} {
		d := devices[pair[0]]
		links = append(links, core.Link{From: d.ID, To: devices[pair[1]].ID, Port: d.Ports[pair[2]].ID, Source: "Simulation"})
	}
	return devices, links
}

// Multi-scale signals are repeatable for the same timestamp, even after a
// restart. A busy access port supplies an example threshold incident.
func DemoPoint(p core.Port, ts int64) core.Point {
	pt := core.Point{Time: ts}
	if p.Status != "up" {
		return pt
	}
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(p.ID))
	seed := float64(hash.Sum32() % 1000)
	t := float64(ts) + seed*31
	wave := func(t float64) float64 {
		return .105*math.Sin(t/380) + .065*math.Sin(t/119) + .048*math.Sin(t/47) + .023*math.Sin(t/16) + .014*math.Cos(t/7) + .095*math.Pow(math.Max(0, math.Sin(t/94)), 5)
	}
	rx, tx := .13+math.Mod(seed, 37)/100, .09+math.Mod(seed, 20)/100
	if p.ID == "demo-0:1" {
		rx = .565
		tx = .218
	}
	rx = math.Max(.01, math.Min(.945, rx+wave(t)))
	tx = math.Max(.015, tx+wave(t+700)*.53)
	if p.ID == "demo-2:3" {
		rx = .915 + .026*math.Sin(t/43)
	}
	pt.Valid = true
	pt.RX = rx * float64(p.Speed)
	pt.TX = tx * float64(p.Speed)
	return pt
}
