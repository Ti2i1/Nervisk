package integration

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAmbiguousTelemetryType(t *testing.T) {
	a := deviceAPI{engine: testHub(t).engine}
	key := strings.Repeat("x", 32)
	if err := a.add("probe", key); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/v1/telemetry", strings.NewReader("{\"humidityPct\":34}"))
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Add("Content-Type", "text/plain")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)
	if w.Code != 415 {
		t.Fatal(w.Code)
	}
}
