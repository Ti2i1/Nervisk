package integration

import (
	"encoding/json"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/core"
	"github.com/Ti2i1/SteadyNet/internal/monitor"
)

// A fixed vocabulary keeps metric cardinality bounded across restarts.
// IDs, units, timestamps and status are assigned by the server.
var metrics = []struct {
	id, name, category, unit string
	min, max                 float64
}{
	{"temperatureC", "Temperature", "temperature", "°C", -100, 200},
	{"humidityPct", "Relative humidity", "humidity", "% RH", 0, 100},
	{"voltageV", "Voltage", "voltage", "V", 0, 1000},
	{"rssiDbm", "Wi-Fi signal", "network", "dBm", -150, 0},
	{"freeHeapBytes", "Free heap", "memory", "B", 0, 1 << 32},
}

var errPayload = errors.New("invalid telemetry")
var errRate = errors.New("send at most one sample every five seconds")

func decodeSensors(r io.Reader) ([]core.Sensor, error) {
	dec := json.NewDecoder(r)
	if token, err := dec.Token(); err != nil || token != json.Delim('{') {
		return nil, errPayload
	}
	values := make(map[string]float64, len(metrics))
	for dec.More() {
		key, err := dec.Token()
		id, ok := key.(string)
		if err != nil || !ok || len(values) >= len(metrics) {
			return nil, errPayload
		}
		if _, duplicate := values[id]; duplicate {
			return nil, errPayload
		}
		v, err := dec.Token()
		number, ok := v.(float64)
		if err != nil || !ok {
			return nil, errPayload
		}
		values[id] = number
	}
	if token, err := dec.Token(); err != nil || token != json.Delim('}') || len(values) == 0 {
		return nil, errPayload
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errPayload
	}
	sensors := make([]core.Sensor, 0, len(values))
	for _, m := range metrics {
		v, ok := values[m.id]
		if !ok {
			continue
		}
		if v < m.min || v > m.max || m.id == "freeHeapBytes" && v != float64(uint64(v)) {
			return nil, errPayload
		}
		sensors = append(sensors, core.Sensor{ID: m.id, Name: m.name, Category: m.category, Unit: m.unit, Source: "Device API", Status: "up", Value: &v})
	}
	if len(sensors) != len(values) {
		return nil, errPayload
	}
	return sensors, nil
}

const reportInterval = 30 * time.Second

type sender struct {
	mu             sync.Mutex
	id             string
	last, deadline time.Time
}

func (s *sender) publish(e *monitor.Engine, now time.Time, status string, sensors []core.Sensor) error {
	d := core.Device{ID: "push-" + s.id, Name: s.id, Site: "Sensors", Kind: "sensor", Source: "Device API", Status: status, Sensors: sensors}
	switch status {
	case "up":
		d.LastSeen = now.Unix()
	case "unknown":
		d.Message = "Waiting for telemetry"
		return e.Stage(core.Reading{Device: d}, reportInterval)
	case "down":
		d.Message = "No telemetry for 90 seconds"
	}
	return e.Apply(core.Reading{Device: d}, now, reportInterval)
}

func (s *sender) accept(e *monitor.Engine, now time.Time, sensors []core.Sensor) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.last.IsZero() && now.Sub(s.last) < 5*time.Second {
		return errRate
	}
	if err := s.publish(e, now, "up", sensors); err != nil {
		return err
	}
	s.last = now
	s.deadline = now.Add(3 * reportInterval)
	return nil
}

// Share a single watchdog across all senders. Recording missing observations
// at the expected cadence keeps availability reports meaningful during outages.
func (s *sender) check(e *monitor.Engine, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if now.Before(s.deadline) {
		return nil
	}
	if err := s.publish(e, now, "down", nil); err != nil {
		return err
	}
	s.deadline = now.Add(reportInterval)
	return nil
}
