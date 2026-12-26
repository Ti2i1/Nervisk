package collector

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/core"
	snmp "github.com/gosnmp/gosnmp"
)

func environment(d *core.Device, rows table, category string) {
	for _, idx := range rows.indices() {
		row := rows[idx]
		s := core.Sensor{ID: "env/" + category + "/" + strconv.Itoa(idx), Name: textValue(row[2]), Source: "CISCO-ENVMON-MIB", Category: category}
		if s.Name == "" {
			s.Name = "#" + strconv.Itoa(idx)
		}
		col := 3
		if category == "temperature" {
			col = 6
			raw, ok := integer(row[7]) // Rev1 handles negative temperatures.
			if !ok {
				raw, ok = integer(row[3])
			}
			if ok {
				s.Unit, s.Value = "°C", value(float64(raw))
			}
		}
		switch n, _ := number(row[col]); n {
		case 1:
			s.Note = "Normal"
		case 2:
			s.Status, s.Note = "warning", "Warnung"
		case 3:
			s.Status, s.Note = "down", "Kritisch"
		case 4:
			s.Status, s.Note = "down", "Abgeschaltet"
		case 5:
			s.Status, s.Note, s.Value = "disabled", "Nicht bestückt", nil
		case 6:
			s.Status, s.Note, s.Value = "down", "Ausgefallen", nil
		default:
			s.Status, s.Note = "unknown", "Status unbekannt"
		}
		addSensor(d, s)
	}
}

func poe(d *core.Device, rows table) {
	for _, idx := range rows.indices() {
		row := rows[idx]
		budget, ok := number(row[2])
		watts, hasValue := number(row[4])
		status, _ := number(row[3])
		s := core.Sensor{ID: "poe/" + strconv.Itoa(idx), Name: fmt.Sprintf("PoE · Gruppe %d", idx), Category: "poe", Source: "POWER-ETHERNET-MIB", Unit: "W"}
		if hasValue {
			s.Value = value(float64(watts))
		}
		if ok && budget > 0 {
			s.Capacity = value(float64(budget))
		}
		switch status {
		case 1:
			s.Status = "up"
		case 2:
			s.Status = "disabled"
		case 3:
			s.Status = "down"
			s.Note = "Fehler"
		default:
			s.Status = "unknown"
		}
		addSensor(d, s)
	}
}

// Read optional tables only after the base system, counters and neighbours.
// Non-responding optional MIBs must not turn a healthy device into an outage.
// Limit time spent here, particularly on agents without bulk support.
func profiles(ctx context.Context, c *snmp.GoSNMP, d *core.Device, parts table, cisco bool) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	c.Context = ctx
	tableAt := func(root string, budget int) table {
		rows := table{}
		if ctx.Err() == nil {
			_ = walk(ctx, c, root, budget, func(p snmp.SnmpPDU) { rows.put(root, p) })
		}
		return rows
	}
	column := func(root string, limit int, visit func(string, uint64)) {
		if ctx.Err() != nil {
			return
		}
		_ = walk(ctx, c, root, limit, func(p snmp.SnmpPDU) {
			idx := strings.TrimPrefix(p.Name, root+".")
			if _, err := strconv.ParseUint(idx, 10, 31); err != nil {
				return
			}
			if n, ok := number(p); ok {
				visit(idx, n)
			}
		})
	}
	ports := map[string]*core.Port{}
	for i := range d.Ports {
		ports[d.Ports[i].ID] = &d.Ports[i]
	}
	column(ethernetDuplex, 512, func(index string, v uint64) {
		if p := ports[d.ID+":"+index]; p != nil {
			switch v {
			case 2:
				p.Duplex = "Halbduplex"
			case 3:
				p.Duplex = "Vollduplex"
			}
		}
	})
	column(ethernetFCS, 512, func(index string, v uint64) {
		if p := ports[d.ID+":"+index]; p != nil {
			p.FCSErrors = &v
		}
	})
	if cisco {
		column(ciscoCPU, 16, func(index string, v uint64) {
			if v <= 100 {
				addSensor(d, core.Sensor{ID: "cpu/" + index, Name: "CPU " + index + " · 1 Min.", Source: "CISCO-PROCESS-MIB", Category: "cpu", Value: value(float64(v)), Unit: "%"})
			}
		})
		capacities(d, tableAt(ciscoMemory, 256), true)
		environment(d, tableAt(ciscoSupplies, 96), "supply")
		environment(d, tableAt(ciscoFans, 192), "fan")
		environment(d, tableAt(ciscoTemperature, 256), "temperature")
	}
	if d.Kind == "switch" || cisco {
		poe(d, tableAt(powerPSE, 96))
	}
	if !cisco {
		var total, count uint64
		column(processorLoad, 256, func(_ string, v uint64) {
			if v <= 100 {
				total += v
				count++
			}
		})
		if count != 0 {
			addSensor(d, core.Sensor{ID: "cpu/host", Name: fmt.Sprintf("CPU · %d Kerne · 1 Min.", count), Source: "HOST-RESOURCES-MIB", Category: "cpu", Value: value(float64(total) / float64(count)), Unit: "%"})
		}
	}
	capacities(d, tableAt(storageEntry, 512), false)
	seen := map[int]bool{}
	physicalSensors(d, parts, tableAt(standardSensors, 2048), false, seen)
	if cisco {
		physicalSensors(d, parts, tableAt(ciscoSensors, 2048), true, seen)
	}
}
