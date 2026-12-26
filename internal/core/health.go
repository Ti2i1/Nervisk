package core

// Maintenance is half-open. An end timestamp is the first second back in service.
type Maintenance struct {
	Device string `json:"device"`
	Start  int64  `json:"start"`
	End    int64  `json:"end"`
}

func (m Maintenance) Active(ts int64) bool { return ts >= m.Start && ts < m.End }

// Health summarizes checks rather than inventing downtime between observations.
type Health struct {
	Up           int     `json:"up"`
	Down         int     `json:"down"`
	Unknown      int     `json:"unknown"`
	Maintenance  int     `json:"maintenance"`
	Timed        int     `json:"timed"`
	Milliseconds float64 `json:"milliseconds"`
	Sent         int     `json:"sent"`
	Received     int     `json:"received"`
}

func Check(d Device, paused bool) Health {
	h := Health{}
	if paused {
		h.Maintenance = 1
		return h
	}
	switch d.Status {
	case "up", "warning":
		h.Up = 1
	case "down":
		h.Down = 1
	default:
		h.Unknown = 1
		return h
	}
	if d.Latency != nil {
		h.Timed = 1
		h.Milliseconds = *d.Latency
	}
	h.Sent = d.Sent
	h.Received = d.Received
	return h
}

type Report struct {
	Start   int64               `json:"start"`
	End     int64               `json:"end"`
	Step    int64               `json:"step"`
	Devices map[string][]Health `json:"devices"`
}
