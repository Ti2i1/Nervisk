package collector

import (
	"context"
	"github.com/Ti2i1/SteadyNet/internal/core"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestChecks(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			w.WriteHeader(204)
		case "/redirect":
			http.Redirect(w, r, "/failed", 302)
		default:
			w.WriteHeader(503)
		}
	})
	srv := httptest.NewServer(handler)
	defer srv.Close()
	tlsSrv := httptest.NewUnstartedServer(handler)
	tlsSrv.Config.ErrorLog = log.New(io.Discard, "", 0)
	tlsSrv.StartTLS()
	defer tlsSrv.Close()
	for _, tc := range []struct{ proto, path, status string }{{"tcp", "", "up"}, {"http", "/health", "up"}, {"http", "/failed", "down"}, {"http", "/redirect", "up"}, {"https", "/health", "down"}} {
		test := srv
		if tc.proto == "https" {
			test = tlsSrv
		}
		host, port, _ := net.SplitHostPort(test.Listener.Addr().String())
		n, _ := strconv.Atoi(port)
		target := core.Target{Host: host, Name: "test", Port: uint16(n), Path: tc.path, Protocol: tc.proto, Interval: 15}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		d := Poll(ctx, target, core.Secret{}).Device
		cancel()
		if d.Status != tc.status {
			t.Errorf("%+v => %+v", tc, d)
		}
		if (d.Status == "up" || (tc.proto == "http" && tc.path == "/failed")) && (d.Latency == nil || d.LastSeen == 0) {
			t.Fatal(d)
		}
	}
}

func TestAuthIsDistinctFromOffline(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }))
	defer srv.Close()
	host, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	n, _ := strconv.Atoi(port)
	target := core.Target{ID: "test", Name: "test", Protocol: "http", Host: host, Port: uint16(n), Interval: 5}
	d := Poll(t.Context(), target, core.Secret{}).Device
	if d.Status != "unknown" || d.Failure != "auth" || d.LastSeen == 0 {
		t.Fatal(d)
	}
	target.Protocol, target.Version = "snmp", "2c"
	if Poll(t.Context(), target, core.Secret{}).Device.Failure != "auth" {
		t.Fatal("missing SNMP credentials reported as offline")
	}
	if transportFailure(context.DeadlineExceeded) != "timeout" {
		t.Fatal("deadline misclassified")
	}
}
