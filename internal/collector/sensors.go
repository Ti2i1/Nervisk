package collector

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/Ti2i1/SteadyNet/internal/core"
	snmp "github.com/gosnmp/gosnmp"
)

const (
	standardSensors  = ".1.3.6.1.2.1.99.1.1.1"
	ciscoSensors     = ".1.3.6.1.4.1.9.9.91.1.1.1.1"
	ciscoMemory      = ".1.3.6.1.4.1.9.9.48.1.1.1"
	ciscoTemperature = ".1.3.6.1.4.1.9.9.13.1.3.1"
	ciscoFans        = ".1.3.6.1.4.1.9.9.13.1.4.1"
	ciscoSupplies    = ".1.3.6.1.4.1.9.9.13.1.5.1"
	powerPSE         = ".1.3.6.1.2.1.105.1.3.1.1"
	storageEntry     = ".1.3.6.1.2.1.25.2.3.1"
	processorLoad    = ".1.3.6.1.2.1.25.3.3.1.2"
	ethernetFCS      = ".1.3.6.1.2.1.10.7.2.1.3"
	ethernetDuplex   = ".1.3.6.1.2.1.10.7.2.1.19"
	maxSensors       = 192
)

func value(f float64) *float64 { return &f }
func integer(p snmp.SnmpPDU) (int64, bool) {
	switch x := p.Value.(type) {
	case int:
		return int64(x), true
	case int32:
		return int64(x), true
	case int64:
		return x, true
	default:
		n, ok := number(p)
		return int64(n), ok && n <= math.MaxInt64
	}
}

func entityName(parts table, idx int) string {
	row := parts[idx]
	name := textValue(row[7])
	if name == "" {
		name = textValue(row[2])
	}
	return name
}
func sensorName(parts table, idx int, measured uint64) string {
	name := entityName(parts, idx)
	if name == "" {
		name = "Sensor " + strconv.Itoa(idx)
	}
	parent, _ := number(parts[idx][4])
	if measured != 0 && int(measured) != idx {
		parent = measured
	}
	if parent > 0 && parent <= math.MaxInt32 {
		parentName := entityName(parts, int(parent))
		if parentName != "" && parentName != name && !strings.Contains(name, parentName) {
			name = parentName + " · " + name
		}
	}
	return name
}
func addSensor(d *core.Device, s core.Sensor) {
	if len(d.Sensors) >= maxSensors {
		return
	}
	if s.Status == "" {
		s.Status = "up"
	}
	d.Sensors = append(d.Sensors, s)
}

// ENTITY-SENSOR-MIB (RFC 3433) and CISCO-ENTITY-SENSOR-MIB share
// signed fixed-point semantics. Negative precision describes accuracy, not
// a multiplier. Scale 9 means units, 8 milli, 10 kilo.
func physicalSensors(d *core.Device, parts, rows table, cisco bool, seen map[int]bool) {
	for _, idx := range rows.indices() {
		if seen[idx] || len(d.Sensors) >= maxSensors {
			continue
		}
		row := rows[idx]
		kind, _ := number(row[1])
		status, _ := number(row[5])
		var measured uint64
		source := "ENTITY-SENSOR-MIB"
		if cisco {
			source = "CISCO-ENTITY-SENSOR-MIB"
			measured, _ = number(row[8])
		}
		name := sensorName(parts, idx, measured)
		s := core.Sensor{ID: "entity/" + strconv.Itoa(idx), Name: name, Source: source}
		switch kind {
		case 3:
			s.Category, s.Unit = "voltage", "V AC"
		case 4:
			s.Category, s.Unit = "voltage", "V DC"
		case 5:
			s.Category, s.Unit = "current", "A"
		case 6:
			s.Category, s.Unit = "power", "W"
		case 7:
			s.Category, s.Unit = "frequency", "Hz"
		case 8:
			s.Category, s.Unit = "temperature", "°C"
		case 9:
			s.Category, s.Unit = "humidity", "% rF"
		case 10:
			s.Category, s.Unit = "fan", "U/min"
		case 11:
			s.Category, s.Unit = "fan", "m³/min"
		case 12:
			s.Category = "state"
		default:
			if cisco || !strings.EqualFold(textValue(row[6]), "dBm") {
				continue
			}
			s.Category, s.Unit = "optics", "dBm"
		}
		seen[idx] = true
		if status != 1 {
			s.Status = "unknown"
			s.Note = "Nicht verfügbar"
			if status == 3 {
				s.Status, s.Note = "down", "Sensorfehler"
			}
			addSensor(d, s)
			continue
		}
		raw, ok := integer(row[4])
		scale, hasScale := integer(row[2])
		precision, hasPrecision := integer(row[3])
		if !ok || raw <= -1_000_000_000 || raw >= 1_000_000_000 ||
			(kind == 9 && (raw < 0 || raw > 100)) || (kind == 10 && raw < 0) {
			s.Status, s.Note = "unknown", "Kein gültiger Messwert"
		} else if kind == 12 {
			switch raw {
			case 1:
				s.Note = "Ja"
			case 2:
				s.Note = "Nein"
			default:
				s.Status = "unknown"
			}
		} else if !hasScale || scale < 1 || scale > 17 || !hasPrecision || precision < -8 || precision > 9 {
			s.Status, s.Note = "unknown", "Skalierung fehlt oder ist ungültig"
		} else {
			n := float64(raw) * math.Pow10(int(3*(scale-9)-max(precision, 0)))
			s.Value = value(n)
			low := strings.ToLower(name)
			if kind == 6 && (strings.Contains(low, "rx power") || strings.Contains(low, "tx power") || strings.Contains(low, "optical power")) {
				s.Category = "optics"
				if n > 0 {
					s.Note = fmt.Sprintf("%.2f dBm", 10*math.Log10(n*1000))
				}
			}
		}
		addSensor(d, s)
	}
}

func capacities(d *core.Device, rows table, cisco bool) {
	for _, idx := range rows.indices() {
		row := rows[idx]
		var used, total float64
		var s core.Sensor
		if cisco {
			valid, _ := number(row[4])
			a, ok := number(row[5])
			free, ok2 := number(row[6])
			if valid != 1 || !ok || !ok2 {
				continue
			}
			used, total = float64(a), float64(a)+float64(free)
			s = core.Sensor{ID: "pool/" + strconv.Itoa(idx), Name: textValue(row[2]), Source: "CISCO-MEMORY-POOL-MIB", Category: "memory"}
		} else {
			unit, ok := number(row[4])
			n, ok2 := number(row[5])
			a, ok3 := number(row[6])
			if !ok || !ok2 || !ok3 || unit == 0 || a > n {
				continue
			}
			used, total = float64(unit)*float64(a), float64(unit)*float64(n)
			s = core.Sensor{ID: "storage/" + strconv.Itoa(idx), Name: textValue(row[3]), Source: "HOST-RESOURCES-MIB", Category: "storage"}
			switch strings.TrimPrefix(textValue(row[2]), ".") {
			case "1.3.6.1.2.1.25.2.1.2":
				s.Category = "memory"
			case "1.3.6.1.2.1.25.2.1.3":
				s.Category = "memory"
				s.Note = "Virtueller Speicher"
			case "1.3.6.1.2.1.25.2.1.9":
				s.Note = "Flash"
			}
		}
		if total <= 0 {
			continue
		}
		if s.Name == "" {
			s.Name = "#" + strconv.Itoa(idx)
		}
		s.Unit, s.Value, s.Capacity = "B", value(used), value(total)
		addSensor(d, s)
	}
}
