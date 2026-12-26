package core

// Sensor is an observation in the unit shown to the user. A missing value is
// independent of the reported state (e.g. power OK but no wattage available).
type Sensor struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Category string   `json:"category"`
	Source   string   `json:"source"`
	Unit     string   `json:"unit,omitempty"`
	Value    *float64 `json:"value"`
	Capacity *float64 `json:"capacity,omitempty"`
	Status   string   `json:"status"`
	Note     string   `json:"note,omitempty"`
}
