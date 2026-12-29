package integration

import (
	"strings"
	"testing"
)

func TestBoundedTelemetrySuffix(t *testing.T) {
	r := strings.NewReader("{\"humidityPct\":34} [" + strings.Repeat("0,", 400) + "0]")
	_, err := decodeSensors(r)
	if err == nil {
		t.Fatal("accepted extra array")
	}
	if r.Len() == 0 {
		t.Fatal(r.Len())
	}
}
