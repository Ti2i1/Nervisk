// Package integration provides a limited device API and opt-in AI summaries.
// It never mounts the administrative routes of the browser console.
package integration

import (
	"github.com/Ti2i1/SteadyNet/internal/core"
)

// Summary is deliberately bounded. Only counters and fixed status labels
// leave the process, never names, probe details, messages or addresses.
type Summary struct {
	Version     int    `json:"version"`
	Mode        string `json:"mode"`
	Time        int64  `json:"time"`
	Devices     int    `json:"devices"`
	Online      int    `json:"online"`
	Offline     int    `json:"offline"`
	Unknown     int    `json:"unknown"`
	Maintenance int    `json:"maintenance"`
	Ports       int    `json:"ports"`
	ActivePorts int    `json:"activePorts"`
	Alarms      int    `json:"alarms"`
	Critical    int    `json:"critical"`
	Gateway     string `json:"gateway"`
	DNS         string `json:"dns"`
	Internet    string `json:"internet"`
	Checked     int64  `json:"internetCheckedAt"`
}

func label(status string) string {
	switch status {
	case "up", "down", "warning", "disabled":
		return status
	}
	return "unknown"
}

func summarize(s core.State) Summary {
	out := Summary{Version: 1, Time: s.Time, Mode: s.Mode, Devices: len(s.Devices),
		Gateway: label(s.Watch.Gateway.Status), DNS: label(s.Watch.DNS.Status), Internet: label(s.Watch.Internet.Status), Checked: s.Watch.Internet.Time}
	for _, d := range s.Devices {
		switch d.Status {
		case "up", "warning":
			out.Online++
		case "down":
			out.Offline++
		default:
			out.Unknown++
		}
		if d.Maintenance {
			out.Maintenance++
		}
		out.Ports += len(d.Ports)
		for _, p := range d.Ports {
			if p.Status == "up" {
				out.ActivePorts++
			}
		}
	}
	for _, a := range s.Alarms {
		if a.Closed != 0 {
			continue
		}
		out.Alarms++
		if a.Severity == "critical" {
			out.Critical++
		}
	}
	return out
}
