package collector

import (
	"math"

	"github.com/Ti2i1/SteadyNet/internal/core"
)

// DemoSensors and the synthetic sensor history share the same clock.
func DemoSensors(index int, ts int64, cisco bool) []core.Sensor {
	if index == 6 {
		return nil
	}
	wave := math.Sin(float64(ts)/61 + float64(index))
	slow := math.Cos(float64(ts)/445 + float64(index))
	rows := []core.Sensor{
		{ID: "cpu/1", Name: "CPU · 1 Min.", Category: "cpu", Value: value(19 + float64(2*index) + 5*wave + 4*slow), Unit: "%"},
		{ID: "pool/1", Name: "Arbeitsspeicher", Category: "memory", Value: value((.42 + float64(index)*.03 + .02*slow) * (8 << 30)), Capacity: value(8 << 30), Unit: "B"},
		{ID: "entity/1", Name: "Gehäuse", Category: "temperature", Value: value(38 + float64(index) + 2*slow + .5*wave), Unit: "°C"},
	}
	if cisco {
		rows = append(rows,
			core.Sensor{ID: "storage/1", Name: "Bootflash", Category: "storage", Value: value(4.6 * (1 << 30)), Capacity: value(16 << 30), Unit: "B"},
			core.Sensor{ID: "entity/3", Name: "Lüfter 1", Category: "fan", Value: value(math.Round(4120 + 40*wave)), Unit: "U/min"},
			core.Sensor{ID: "entity/4", Name: "Te1/0/1 · SFP+ Temperatur", Category: "temperature", Value: value(42 + 1.6*slow), Unit: "°C"},
			core.Sensor{ID: "entity/5", Name: "Te1/0/1 · SFP+ Spannung", Category: "voltage", Value: value(3.30 + .018*wave), Unit: "V DC"},
			core.Sensor{ID: "entity/6", Name: "Te1/0/1 · RX", Category: "optics", Value: value(-3.2 + .22*slow + .04*wave), Unit: "dBm"},
			core.Sensor{ID: "entity/7", Name: "Te1/0/1 · TX", Category: "optics", Value: value(-1.1 + .08*slow + .025*wave), Unit: "dBm"},
			core.Sensor{ID: "env/supply/1", Name: "Netzteil 1", Category: "supply", Note: "Normal"},
			core.Sensor{ID: "env/supply/2", Name: "Netzteil 2", Category: "supply", Note: "Normal"})
		if index != 0 {
			rows = append(rows, core.Sensor{ID: "poe/1", Name: "PoE · Gruppe 1", Category: "poe", Value: value(142 + 14*slow), Capacity: value(370), Unit: "W"})
		}
	}
	for i := range rows {
		rows[i].Status, rows[i].Source = "up", "Simulation"
	}
	return rows
}
