package integration

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/core"
	"github.com/Ti2i1/SteadyNet/internal/monitor"
	"github.com/Ti2i1/SteadyNet/internal/storage"
)

func testHub(t *testing.T) *Hub {
	t.Helper()
	for _, key := range []string{"STEADYNET_STATUS_KEY", "STEADYNET_AI_KEY", "STEADYNET_AI_URL", "STEADYNET_AI_MODEL", "STEADYNET_DEVICE_DESK_KEY"} {
		t.Setenv(key, "")
	}
	db, err := storage.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	e, err := monitor.New(db)
	if err != nil {
		t.Fatal(err)
	}
	h, err := New(e)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestDeviceBoundary(t *testing.T) {
	h := testHub(t)
	a := deviceAPI{engine: h.engine}
	read, device, other := strings.Repeat("a", 32), strings.Repeat("b", 32), strings.Repeat("c", 32)
	for id, key := range map[string]string{"": read, "desk": device, "lab": other} {
		if err := a.add(id, key); err != nil {
			t.Fatal(err)
		}
	}
	if a.add("other", device) == nil || a.add("desk", strings.Repeat("z", 32)) == nil || a.add("room", "short") == nil {
		t.Fatal("accepted duplicate or weak credentials")
	}
	post := func(path, key, body string, want int) string {
		t.Helper()
		method := "POST"
		if body == "" {
			method = "GET"
		}
		req := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		if body != "wrong-type" {
			req.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s: got %d want %d: %s", path, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	const sample = `{"temperatureC":20.5,"humidityPct":0,"rssiDbm":-63,"voltageV":3.3,"freeHeapBytes":48128}`
	post("status", "", "", 401)
	post("status", "wrong", "", 401)
	post("status?mode=demo", device, "", 400)
	post("status", device, "{}", 405)
	post("telemetry", device, "", 405)
	post("telemetry", device, "wrong-type", 415)
	post("telemetry", read, sample, 403)
	for _, path := range []string{"targets", "analyze", "ack", "integrations", "watch", "state", "../state"} {
		post(path, device, "{}", 404)
	}
	for _, invalid := range []string{`{}`, `[]`, `{"humidityPct":101}`, `{"temperatureC":-101}`, `{"rssiDbm":2}`, `{"voltageV":null}`, `{"rssiDbm":"-50"}`, `{"temperatureC":0,"temperatureC":1}`, `{"freeHeapBytes":1e999}`, `{"id":"lab","humidityPct":25}`, sample + "{}", sample + strings.Repeat(" ", 1024)} {
		post("telemetry", device, invalid, 400)
	}
	response := post("telemetry", device, sample, 200)
	if response != post("status", read, "", 200) || len(response) > 512 || strings.Contains(response, "desk") || strings.Contains(response, "20.5") {
		t.Fatal(response)
	}
	post("telemetry", device, sample, 429)
	post("telemetry", other, `{"temperatureC":30}`, 200)
	state, err := a.engine.State(core.Live)
	if err != nil || len(state.Devices) != 2 || state.Devices[0].ID != "push-desk" || len(state.Devices[0].Sensors) != 5 || state.Devices[1].ID != "push-lab" {
		t.Fatal(state.Devices, err)
	}
	trend, err := a.engine.Trend(t.Context(), core.Live, "push-desk", "humidityPct", 3)
	if err != nil || len(trend.Points) != 1 || trend.Points[0].Mean != 0 || trend.Points[0].Samples != 1 {
		t.Fatal(trend, err)
	}
	demo, _ := a.engine.State(core.Demo)
	if len(demo.Devices) != 0 {
		t.Fatal("live telemetry leaked into simulation")
	}
}

func TestHeartbeatAndRecovery(t *testing.T) {
	h := testHub(t)
	s := sender{id: "desk"}
	now := time.Now()
	sensors, err := decodeSensors(strings.NewReader(`{"temperatureC":23}`))
	if err != nil {
		t.Fatal(err)
	}
	if err = s.accept(h.engine, now, sensors); err != nil {
		t.Fatal(err)
	}
	before, _ := h.engine.State(core.Live)
	if err = s.check(h.engine, now.Add(89*time.Second)); err != nil {
		t.Fatal(err)
	}
	info, _ := h.Info(core.Live)
	if info.Summary.Online != 1 || info.Summary.Alarms != 0 {
		t.Fatal(info)
	}
	if err = s.check(h.engine, now.Add(90*time.Second)); err != nil {
		t.Fatal(err)
	}
	after, _ := h.engine.State(core.Live)
	if after.Devices[0].Sensors[0].Value != nil || before.Devices[0].Sensors[0].Value == nil || after.Devices[0].LastSeen != now.Unix() || summarize(after).Critical != 1 || summarize(after).Offline != 1 {
		t.Fatal(after)
	}
	if err = s.accept(h.engine, now.Add(96*time.Second), sensors); err != nil {
		t.Fatal(err)
	}
	info, _ = h.Info(core.Live)
	if info.Summary.Alarms != 0 || info.Summary.Online != 1 {
		t.Fatal(info)
	}
}

func TestAPIStartup(t *testing.T) {
	h := testHub(t)
	var wg sync.WaitGroup
	ctx, cancel := context.WithCancel(t.Context())
	defer func() { cancel(); wg.Wait() }()
	if err := h.Start(ctx, &wg, Config{}); err != nil || h.api != nil {
		t.Fatal("not off by default")
	}
	for _, cfg := range []Config{{Listen: "0.0.0.0:0"}, {Listen: "192.0.2.1:0"}, {Listen: "192.168.1.1:0"}, {Listen: "127.0.0.1:0"}, {Listen: "127.0.0.1:0", Devices: "desk"}, {Listen: "127.0.0.1:0", Devices: "wrong-id"}} {
		if h.Start(ctx, &wg, cfg) == nil {
			t.Fatal(cfg)
		}
	}
	t.Setenv("STEADYNET_DEVICE_DESK_KEY", strings.Repeat("a", 32))
	if err := h.Start(ctx, &wg, Config{Listen: "127.0.0.1:0", Devices: "desk"}); err != nil {
		t.Fatal(err)
	}
	info, _ := h.Info(core.Live)
	if !info.API || info.Senders != 1 || info.Summary.Unknown != 1 {
		t.Fatal(info)
	}
}

func TestSummaryPrivacy(t *testing.T) {
	s := core.State{Mode: "live", Time: 10, Devices: []core.Device{{Name: "private", Address: "192.0.2.1", Status: "warning", Maintenance: true, Ports: []core.Port{{Status: "up"}}}, {Status: "down"}, {Status: "unknown"}},
		Alarms: []core.Alarm{{Message: "private", Severity: "critical"}, {Closed: 1}}, Watch: core.WatchState{DNS: core.ProbeResult{Status: "private", Detail: "private"}}}
	out := summarize(s)
	b, _ := json.Marshal(out)
	if out.Online != 1 || out.Offline != 1 || out.Unknown != 1 || out.Maintenance != 1 || out.ActivePorts != 1 || out.Critical != 1 || out.Alarms != 1 || strings.Contains(string(b), "private") || strings.Contains(string(b), "192.0.2.1") {
		t.Fatal(string(b))
	}
}

func TestRetireMissingSenderOnly(t *testing.T) {
	h := testHub(t)
	now := time.Now()
	for _, id := range []string{"desk", "rack"} {
		s := sender{id: id}
		if err := s.check(h.engine, now); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.engine.RetireSenders(map[string]bool{"push-rack": true}); err != nil {
		t.Fatal(err)
	}
	state, _ := h.engine.State(core.Live)
	if len(state.Alarms) != 2 || summarize(state).Alarms != 1 {
		t.Fatal(state.Alarms)
	}
	for _, a := range state.Alarms {
		if (a.Device == "push-desk") != (a.Closed != 0) {
			t.Fatal(a)
		}
	}
}

func TestStatusBudget(t *testing.T) {
	var budget statusBudget
	now := time.Now()
	var attempts sync.WaitGroup
	results := make(chan bool, 32)
	for range cap(results) {
		attempts.Go(func() { results <- budget.allow(now) })
	}
	attempts.Wait()
	close(results)
	count := 0
	for allowed := range results {
		if allowed {
			count++
		}
	}
	if count != 5 || budget.allow(now.Add(999*time.Millisecond)) || !budget.allow(now.Add(time.Second)) {
		t.Fatal("incorrect concurrent status limit or refill")
	}
}

func TestStatusLimitIsPerKey(t *testing.T) {
	a := deviceAPI{engine: testHub(t).engine}
	reader, sender := strings.Repeat("r", 32), strings.Repeat("s", 32)
	if err := a.add("", reader); err != nil {
		t.Fatal(err)
	}
	if err := a.add("desk", sender); err != nil {
		t.Fatal(err)
	}
	a.credentials[0].status = &statusBudget{start: time.Now(), count: 5}
	for key, want := range map[string]int{reader: 429, sender: 200} {
		req := httptest.NewRequest("GET", "/api/v1/status", nil)
		req.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, req)
		if w.Code != want || want == 429 && w.Header().Get("Retry-After") != "1" {
			t.Fatalf("unexpected status response %d", w.Code)
		}
	}
}
