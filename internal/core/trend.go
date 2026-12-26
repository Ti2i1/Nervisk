package core

// The on-disk resolution of instrument readings is five minutes.
const SensorInterval int64 = 300

type TrendPoint struct {
	Time    int64   `json:"time"`
	Low     float64 `json:"low"`
	High    float64 `json:"high"`
	Mean    float64 `json:"mean"`
	Samples int64   `json:"samples"`
}
type Trend struct {
	Start  int64        `json:"start"`
	End    int64        `json:"end"`
	Step   int64        `json:"step"`
	Points []TrendPoint `json:"points"`
}
