package watch

import (
	"github.com/Ti2i1/SteadyNet/internal/core"
)

// Demo uses the existing documentation network and never invokes the probes.
func Demo(devices []core.Device, now int64) core.WatchState {
	lan := core.LAN{ID: "example", Name: "Demo LAN", Prefix: "192.0.2.0/24", Address: "192.0.2.5", Gateway: "192.0.2.11"}
	last := now - now%30
	s := core.WatchState{
		Config:   core.WatchConfig{Network: lan.ID, Internet: true, Interval: 300},
		Networks: []core.LAN{lan}, Peers: []core.Peer{}, History: []core.ProbeResult{},
		Gateway:  core.ProbeResult{Status: "up", Detail: lan.Gateway, Time: last, Latency: 1.2},
		DNS:      core.ProbeResult{Status: "up", Detail: "example.org", Time: last, Latency: 4.7},
		LastScan: now - now%300, NextTest: last + 30,
	}
	s.NextScan = s.LastScan + 300
	for _, d := range devices {
		if d.Site != "Berlin" {
			continue
		}
		p := core.Peer{Network: lan.Name, Address: d.Address, Status: d.Status, LastSeen: d.LastSeen}
		if len(d.Ports) > 0 {
			p.MAC = d.Ports[0].MAC
		}
		if d.Latency != nil {
			p.Latency = *d.Latency
		} else {
			p.Misses = 3
		}
		s.Peers = append(s.Peers, p)
	}
	s.Peers = append(s.Peers, core.Peer{Network: lan.Name, Address: "192.0.2.87", MAC: "02:00:00:00:0a:01", Status: "up", LastSeen: s.LastScan, Latency: 2.8})
	s.Done, s.Total = 253, 253
	for i := 59; i >= 0; i-- {
		ts := last - int64(i)*30
		check := core.ProbeResult{Status: "up", Time: ts, Latency: 14.5 + float64(ts/30%7), Detail: "HTTPS 204"}
		if i == 31 || i == 32 {
			check.Status, check.Detail, check.Latency = "down", "HTTPS check failed", 0
		}
		s.History = append(s.History, check)
	}
	s.Internet = s.History[len(s.History)-1]
	return s
}
