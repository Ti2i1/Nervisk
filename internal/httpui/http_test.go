package httpui

import (
	"context"
	"github.com/Ti2i1/SteadyNet/internal/integration"
	"github.com/Ti2i1/SteadyNet/internal/monitor"
	"github.com/Ti2i1/SteadyNet/internal/storage"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestLocalAPI(t *testing.T) {
	db, err := storage.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	e, err := monitor.New(db)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.Bootstrap(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}
	r, err := monitor.StartRegistry(context.Background(), e)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for _, env := range []string{"STEADYNET_AI_URL", "STEADYNET_AI_MODEL", "STEADYNET_AI_KEY"} {
		t.Setenv(env, "")
	}
	hub, err := integration.New(e)
	if err != nil {
		t.Fatal(err)
	}
	server := New(e, r, hub, fstest.MapFS{"index.html": {Data: []byte("test")}}, "127.0.0.1:1234", "testtoken")
	cases := []struct {
		route, body, token, origin string
		code                       int
	}{
		{"/", "", "", "", 200},
		{"/api/v1/health", "", "", "", 401},
		{"/api/v1/health", "", "testtoken", "", 200},
		{"/api/v1/state?mode=demo", "", "", "", 401},
		{"/api/v1/state?mode=live", "", "wrong", "", 401},
		{"/api/v1/state?mode=live", "", "testtoken", "http://localhost:5000", 403},
		{"/api/v1/state?mode=live", "", "testtoken", "", 200},
		{"/api/v1/integrations?mode=demo", "", "testtoken", "", 200},
		{"/api/v1/integrations?mode=live", "", "", "", 401},
		{"/api/v1/analyze", `{"preview":"test"}`, "testtoken", "", 503},
		{"/api/v1/analyze", "{}", "", "", 401},
		{"/api/v1/watch", `{"mode":"demo","config":{"interval":60}}`, "testtoken", "", 400},
		{"/api/v1/watch", `{"mode":"live","config":{"network":"other","interval":60}}`, "testtoken", "", 400},
		{"/api/v1/watch", `{"mode":"live","config":{"interval":10}}`, "testtoken", "", 400},
		{"/api/v1/watch", `{"mode":"live","config":{"interval":60}}`, "testtoken", "", 200},
		{"/api/v1/watch/check", `{"mode":"demo"}`, "testtoken", "", 400},
		{"/api/v1/watch/check", `{"mode":"live"}`, "", "", 401},
		{"/api/v1/watch/check", `{"mode":"live"}`, "testtoken", "", 200},
		{"/api/v1/trend?mode=demo&device=demo-0&metric=entity%2F6&hours=3", "", "testtoken", "", 200},
		{"/api/v1/trend?mode=live&device=demo-0&metric=entity%2F6&hours=3", "", "testtoken", "", 404},
		{"/api/v1/trend?mode=demo&device=demo-0&metric=cpu%2F1&hours=5", "", "testtoken", "", 400},
		{"/api/v1/events?mode=live&severity=5", "", "", "", 401},
		{"/api/v1/events?mode=live&kind=trap&severity=5", "", "testtoken", "", 200},
		{"/api/v1/events?mode=demo&kind=syslog&severity=7", "", "testtoken", "", 200},
		{"/api/v1/events?mode=demo&kind=bad&severity=2", "", "testtoken", "", 400},
		{"/api/v1/events?mode=live&severity=8", "", "testtoken", "", 400},
		{"/api/v1/events?mode=live&severity=four", "", "testtoken", "", 400},
		{"/api/v1/flows?mode=live&minutes=5", "", "", "", 401},
		{"/api/v1/flows?mode=live&minutes=15", "", "testtoken", "", 200},
		{"/api/v1/flows?mode=demo&minutes=60&exporter=192.0.2.1", "", "testtoken", "", 200},
		{"/api/v1/flows?mode=demo&minutes=60&exporter=192.0.2.21", "", "testtoken", "", 400},
		{"/api/v1/flows?mode=live&minutes=-15", "", "testtoken", "", 400},
		{"/api/v1/flows?mode=unknown&minutes=60", "", "testtoken", "", 400},
		{"/api/v1/state?mode=unknown", "", "testtoken", "", 400},
		{"/api/v1/history?mode=demo&port=demo-0:1&start=1&end=700000&buckets=400", "", "testtoken", "", 400},
		{"/api/v1/ack", `{"id":10,"mode":"live"}`, "testtoken", "", 404},
		{"/api/v1/ack", `{"id":1,"mode":"demo"}{}`, "testtoken", "", 400},
		{"/api/v1/ack", `{"id":1,"mode":"demo","unknown":true}`, "testtoken", "", 400},
		{"/api/v1/threshold", `{"mode":"demo","port":"demo-0:1","value":70}`, "testtoken", "", 200},
		{"/api/v1/threshold", `{"mode":"demo","port":"demo-0:1","value":3}`, "testtoken", "", 400},
		{"/api/v1/targets", `{"target":{"protocol":"snmp"}}`, "testtoken", "", 400},
		{"/api/v1/targets", `{"target":{"host":"192.0.2.0/24","protocol":"tcp","interval":5,"name":"bad","port":80}}`, "testtoken", "", 400},
		{"/api/v1/remove", `{"id":"local"}`, "testtoken", "", 404},
	}
	for _, c := range cases {
		method := http.MethodGet
		if c.body != "" {
			method = http.MethodPost
		}
		req := httptest.NewRequest(method, "http://127.0.0.1:1234"+c.route, strings.NewReader(c.body))
		req.Header.Set("Authorization", "Bearer "+c.token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", c.origin)
		w := httptest.NewRecorder()
		server.ServeHTTP(w, req)
		if w.Code != c.code {
			t.Errorf("%s status %d wanted %d: %s", c.route, w.Code, c.code, w.Body.String())
		}
		if w.Header().Get("Content-Security-Policy") == "" {
			t.Error("missing CSP")
		}
	}
	req := httptest.NewRequest("GET", "http://wrong.local/api/v1/state?mode=live", nil)
	req.Header.Set("Authorization", "Bearer testtoken")
	w := httptest.NewRecorder()
	server.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatalf("invalid host: %d", w.Code)
	}
}
