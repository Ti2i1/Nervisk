package core

// Event stores the observed UDP source, never a self-asserted sender name.
type Event struct {
	ID       int64  `json:"id"`
	Time     int64  `json:"time"`
	Source   string `json:"source"`
	Kind     string `json:"kind"`
	Severity int    `json:"severity"` // Syslog numeric severity, 0 (emergency) to 7 (debug)
	Topic    string `json:"topic"`
	Message  string `json:"message"`
	Count    int64  `json:"count"`
	Device   string `json:"device,omitempty"`
}
type Receiver struct {
	Address  string `json:"address"`
	Active   bool   `json:"active"`
	Rejected uint64 `json:"rejected"`
}
type Journal struct {
	Syslog Receiver `json:"syslog"`
	Traps  Receiver `json:"traps"`
	Items  []Event  `json:"items"`
	More   bool     `json:"more"`
}
