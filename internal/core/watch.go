package core

// WatchConfig selects a directly attached LAN by its adapter and network ID.
// An empty Network leaves active LAN checks off. Internet checks are independent.
type WatchConfig struct {
	Network  string `json:"network"`
	Interval int    `json:"interval"`
	Internet bool   `json:"internet"`
}

type LAN struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Prefix  string `json:"prefix"`
	Address string `json:"address"`
	Gateway string `json:"gateway"`
}

type Peer struct {
	Network  string  `json:"network"`
	Address  string  `json:"address"`
	MAC      string  `json:"mac"`
	Status   string  `json:"status"`
	LastSeen int64   `json:"lastSeen"`
	Latency  float64 `json:"latency"`
	Misses   int     `json:"misses"`
}

type ProbeResult struct {
	Status  string  `json:"status"`
	Detail  string  `json:"detail"`
	Time    int64   `json:"time"`
	Latency float64 `json:"latency"`
}

type WatchState struct {
	Config   WatchConfig `json:"config"`
	Networks []LAN       `json:"networks"`
	Peers    []Peer      `json:"peers"`
	Gateway  ProbeResult       `json:"gateway"`
	DNS      ProbeResult       `json:"dns"`
	Internet ProbeResult       `json:"internet"`
	History  []ProbeResult     `json:"history"`
	Checking bool        `json:"checking"`
	Scanning bool        `json:"scanning"`
	Done     int         `json:"done"`
	Total    int         `json:"total"`
	LastScan int64       `json:"lastScan"`
	NextScan int64       `json:"nextScan"`
	NextTest int64       `json:"nextTest"`
	Notice   string      `json:"notice"`
}
