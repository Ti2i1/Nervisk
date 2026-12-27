// Package core defines the wire format shared by the desktop and local service.
package core

import (
	"fmt"
	"math"
	"time"
)

const (
	Live             = "live"
	Demo             = "demo"
	DefaultThreshold = 85
)

type Device struct {
	Failure     string   `json:"failure,omitempty"`
	LastAttempt int64    `json:"lastAttempt,omitempty"`
	NextPoll    int64    `json:"nextPoll,omitempty"`
	Sensors     []Sensor `json:"sensors,omitempty"`
	Sent        int      `json:"-"`
	Received    int      `json:"-"`
	Maintenance bool     `json:"maintenance"`
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Site        string   `json:"site"`
	Kind        string   `json:"kind"`
	Address     string   `json:"address"`
	Vendor      string   `json:"vendor"`
	Model       string   `json:"model"`
	Status      string   `json:"status"` // up, warning, down, unknown
	Source      string   `json:"source"`
	Interval    int      `json:"interval"`
	LastSeen    int64    `json:"lastSeen"`
	Uptime      uint64   `json:"uptime"`
	Latency     *float64 `json:"latency"`
	Details     []Detail `json:"details"`
	Ports       []Port   `json:"ports"`
	Message     string   `json:"message,omitempty"`
}
type Detail struct {
	Label string `json:"label"`
	Value string `json:"value"`
}
type Link struct {
	Name     string `json:"name,omitempty"`
	Address  string `json:"address,omitempty"`
	Local    string `json:"local,omitempty"`
	Remote   string `json:"remote,omitempty"`
	Conflict bool   `json:"conflict,omitempty"`
	From     string `json:"from"`
	To       string `json:"to"`
	Port     string `json:"port"`
	Source   string `json:"source"`
}
type Port struct {
	FCSErrors *uint64 `json:"fcsErrors,omitempty"`
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Alias     string  `json:"alias"`
	Speed     uint64  `json:"speed"` // bit/s per direction, 0 means unreported
	MTU       int     `json:"mtu"`
	MAC       string  `json:"mac"`
	Duplex    string  `json:"duplex"`
	Status    string  `json:"status"`
	Errors    uint64  `json:"errors"`
	Discards  uint64  `json:"discards"`
	Threshold int     `json:"threshold"`
	Point
}

// Point keeps missing measurements distinct from actual zero traffic.
type Point struct {
	Aggregated   bool    `json:"aggregated,omitempty"`
	Observations int     `json:"observations,omitempty"`
	Time         int64   `json:"time"`
	RX           float64 `json:"rx"`
	TX           float64 `json:"tx"`
	Valid        bool    `json:"valid"`
}

func (p Port) Usage() float64 {
	if p.Speed == 0 || !p.Valid {
		return 0
	}
	return math.Max(p.RX, p.TX) * 100 / float64(p.Speed)
}

type Counter struct {
	At     time.Time
	RX, TX uint64
	Bits   int
	// Epoch changes on discontinuity (e.g. ifCounterDiscontinuityTime).
	Epoch uint64
}

// Rate uses unsigned integer subtraction before converting to float. A reset
// or outage starts a fresh baseline rather than inventing a traffic spike.
func Rate(prev, next Counter, speed uint64, maxGap time.Duration) Point {
	out := Point{Time: next.At.Unix()}
	dt := next.At.Sub(prev.At)
	if prev.At.IsZero() || dt <= 0 || dt > maxGap || prev.Epoch != next.Epoch || prev.Bits != next.Bits {
		return out
	}
	if next.Bits == 32 {
		// At least one full wrap could fit between samples. Rate is ambiguous.
		if speed == 0 || dt.Seconds()*float64(speed) >= math.Exp2(35) {
			return out
		}
	} else if next.Bits != 64 {
		return out
	}
	delta := func(a, b uint64) (float64, bool) {
		if b < a {
			// A narrow boundary check avoids interpreting ordinary resets as wraps.
			if next.Bits != 32 || a < 0xf0000000 || b > 0x0fffffff {
				return 0, false
			}
			b += 1 << 32
		}
		v := float64(b-a) * 8 / dt.Seconds()
		return v, speed == 0 || v <= float64(speed)*1.1
	}
	rx, ok := delta(prev.RX, next.RX)
	if !ok {
		return out
	}
	tx, ok := delta(prev.TX, next.TX)
	if !ok {
		return out
	}
	out.RX, out.TX, out.Valid = rx, tx, true
	return out
}

type Alarm struct {
	ID       int64  `json:"id"`
	Device   string `json:"device"`
	Port     string `json:"port"`
	Rule     string `json:"rule"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
	Opened   int64  `json:"opened"`
	Acked    int64  `json:"acked"`
	Closed   int64  `json:"closed"`
}
type State struct {
	Watch     WatchState    `json:"watch"`
	Neighbors []Link        `json:"neighbors,omitempty"`
	Windows   []Maintenance `json:"windows"`
	Mode      string        `json:"mode"`
	Time      int64         `json:"time"`
	Interval  int           `json:"interval"`
	Devices   []Device      `json:"devices"`
	Links     []Link        `json:"links"`
	Alarms    []Alarm       `json:"alarms"`
}
type Reading struct {
	Device   Device
	Counters map[string]Counter
	Links    []Link
}

// Evaluate produces one decision per known condition. No decision for
// missing data: losing contact with a switch must not clear a port alarm.
type Decision struct {
	Alarm
	Breach bool
	Clear  bool
}

func Evaluate(d Device) []Decision {
	var out []Decision
	if d.Status == "unknown" {
		return out
	}
	out = append(out, Decision{
		Alarm:  Alarm{Device: d.ID, Rule: "availability", Severity: "critical", Message: "Device or service unreachable"},
		Breach: d.Status == "down", Clear: d.Status != "down",
	})
	if d.Status == "down" {
		return out
	}
	for _, s := range d.Sensors {
		if s.Status == "unknown" || s.Status == "" {
			continue
		}
		for _, level := range []struct{ state, severity, label string }{{"down", "critical", "Hardware failure"}, {"warning", "warning", "Hardware warning"}} {
			out = append(out, Decision{Alarm: Alarm{Device: d.ID, Rule: "sensor:" + level.state + ":" + s.ID, Severity: level.severity, Message: s.Name + " · " + level.label}, Breach: s.Status == level.state, Clear: s.Status != level.state})
		}
	}
	for _, p := range d.Ports {
		if p.Status == "unknown" {
			continue
		}
		out = append(out, Decision{
			Alarm:  Alarm{Device: d.ID, Port: p.ID, Rule: "link", Severity: "critical", Message: fmt.Sprintf("%s · Link down", p.Name)},
			Breach: p.Status == "down", Clear: p.Status != "down",
		})
		if p.Speed == 0 || !p.Valid || p.Status != "up" {
			continue
		}
		out = append(out, Decision{
			Alarm:  Alarm{Device: d.ID, Port: p.ID, Rule: "usage", Severity: "warning", Message: fmt.Sprintf("%s · Utilization reached %d%%", p.Name, p.Threshold)},
			Breach: p.Usage() >= float64(p.Threshold), Clear: p.Usage() < float64(p.Threshold-3),
		})
	}
	return out
}
