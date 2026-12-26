package collector

import (
	"math"
	"testing"

	"github.com/Ti2i1/SteadyNet/internal/core"
	snmp "github.com/gosnmp/gosnmp"
)

func TestPhysicalSensorConversions(t *testing.T) {
	rows := table{}
	for i, row := range [][5]int{
		{8, 9, 1, -127, 1},   // temperature, tenths of a degree
		{4, 8, 0, 3300, 1},   // DC voltage, millivolts
		{10, 9, -2, 4200, 1}, // precision describes accuracy only
		{6, 7, 0, 100, 1},    // optical power, microwatts
		{8, 9, 0, 1_000_000_000, 1},
		{8, 9, 0, 22, 3},
		{8, 9, 0, 22, 2},
		{9, 9, 0, 120, 1},
		{12, 0, 0, 2, 1},
		{8, 0, 0, 19, 1},
	} {
		rows[i+1] = map[int]snmp.SnmpPDU{}
		for col, v := range row {
			rows[i+1][col+1] = snmp.SnmpPDU{Value: v}
		}
	}
	parts := table{4: {4: {Value: 610}, 7: {Value: []byte("Rx Power")}}, 610: {7: {Value: []byte("SFP+ 1")}}}
	d := core.Device{}
	seen := map[int]bool{}
	physicalSensors(&d, parts, rows, false, seen)
	physicalSensors(&d, parts, rows, true, seen)
	if len(d.Sensors) != 10 {
		t.Fatal(d.Sensors)
	}
	for i, want := range []float64{-12.7, 3.3, 4200, .0001} {
		s := d.Sensors[i]
		if s.Value == nil || math.Abs(*s.Value-want) > 1e-8 {
			t.Fatalf("%d: %+v", i, s)
		}
	}
	if s := d.Sensors[3]; s.Note != "-10.00 dBm" || s.Category != "optics" || s.Name != "SFP+ 1 · Rx Power" {
		t.Fatal(s)
	}
	for _, s := range d.Sensors[4:] {
		if s.Value != nil {
			t.Error("unexpected value", s)
		}
	}
	if d.Sensors[5].Status != "down" || d.Sensors[6].Status != "unknown" || d.Sensors[8].Note != "Nein" {
		t.Fatal("sensor states")
	}
}
func TestPowerStorageAndFans(t *testing.T) {
	d := core.Device{}
	environment(&d, table{1: {2: {Value: "Fan"}, 3: {Value: 2}}, 2: {3: {Value: 5}}}, "fan")
	environment(&d, table{3: {3: {Value: 42}, 6: {Value: 1}, 7: {Value: -8}}}, "temperature")
	poe(&d, table{1: {2: {Value: 740}, 3: {Value: 1}, 4: {Value: 373}}})
	capacities(&d, table{1: {2: {Value: "Processor"}, 4: {Value: 1}, 5: {Value: 400}, 6: {Value: 200}}, 2: {4: {Value: 2}, 5: {Value: 450}, 6: {Value: 550}}}, true)
	capacities(&d, table{1: {2: {Value: ".1.3.6.1.2.1.25.2.1.9"}, 3: {Value: "bootflash"}, 4: {Value: 4096}, 5: {Value: 800}, 6: {Value: 389}}}, false)
	if len(d.Sensors) != 6 {
		t.Fatal(d.Sensors)
	}
	s := d.Sensors
	if s[0].Status != "warning" || s[1].Status != "disabled" || *s[2].Value != -8 || *s[3].Capacity != 740 || *s[3].Value != 373 || *s[4].Capacity != 600 || *s[5].Value != 4096*389 || s[5].Note != "Flash" {
		t.Fatal(s)
	}
}
