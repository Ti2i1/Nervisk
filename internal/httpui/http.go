// Package httpui is the optional loopback-only browser transport.
// The desktop application uses native IPC and never starts this server.
package httpui

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/Ti2i1/SteadyNet/internal/core"
	"github.com/Ti2i1/SteadyNet/internal/integration"
	"github.com/Ti2i1/SteadyNet/internal/monitor"
	"github.com/Ti2i1/SteadyNet/internal/storage"
)

func New(e *monitor.Engine, registry *monitor.Registry, hub *integration.Hub, assets fs.FS, host, token string) http.Handler {
	mux := http.NewServeMux()
	answer := func(w http.ResponseWriter, data any, err error) {
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			status := http.StatusInternalServerError
			msg := "Local storage error"
			switch {
			case errors.Is(err, integration.ErrDisabled):
				status, msg = http.StatusServiceUnavailable, err.Error()
			case errors.Is(err, integration.ErrExpired), errors.Is(err, integration.ErrBusy):
				status, msg = http.StatusConflict, err.Error()
			case errors.Is(err, integration.ErrProvider):
				status, msg = http.StatusBadGateway, err.Error()
			case errors.Is(err, storage.ErrNotFound):
				status = http.StatusNotFound
				msg = err.Error()
			case errors.Is(err, monitor.ErrInvalid):
				status = http.StatusBadRequest
				msg = err.Error()
			default:
				log.Printf("API: %v", err)
			}
			w.WriteHeader(status)
			data = map[string]string{"error": msg}
		}
		_ = json.NewEncoder(w).Encode(data)
	}
	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, _ *http.Request) { answer(w, registry.Health(), nil) })
	mux.HandleFunc("GET /api/v1/state", func(w http.ResponseWriter, r *http.Request) {
		s, err := e.State(r.URL.Query().Get("mode"))
		answer(w, s, err)
	})
	mux.HandleFunc("GET /api/v1/audit", func(w http.ResponseWriter, r *http.Request) {
		s, err := e.Audit(r.URL.Query().Get("mode"))
		answer(w, s, err)
	})
	mux.HandleFunc("GET /api/v1/history", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		start, _ := strconv.ParseInt(q.Get("start"), 10, 64)
		end, _ := strconv.ParseInt(q.Get("end"), 10, 64)
		b, _ := strconv.Atoi(q.Get("buckets"))
		s, err := e.History(r.Context(), q.Get("mode"), q.Get("port"), start, end, b)
		answer(w, s, err)
	})
	decode := func(w http.ResponseWriter, r *http.Request, dst any) bool {
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		dec.DisallowUnknownFields()
		if r.Header.Get("Content-Type") != "application/json" || dec.Decode(dst) != nil || dec.Decode(new(any)) != io.EOF {
			answer(w, nil, monitor.ErrInvalid)
			return false
		}
		return true
	}
	mux.HandleFunc("GET /api/v1/integrations", func(w http.ResponseWriter, r *http.Request) {
		info, err := hub.Info(r.URL.Query().Get("mode"))
		answer(w, info, err)
	})
	mux.HandleFunc("POST /api/v1/analyze", func(w http.ResponseWriter, r *http.Request) {
		var input struct{ Preview string }
		if !decode(w, r, &input) {
			return
		}
		result, err := hub.Analyze(r.Context(), input.Preview)
		answer(w, result, err)
	})
	mux.HandleFunc("POST /api/v1/watch", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Mode   string
			Config *core.WatchConfig
		}
		if !decode(w, r, &in) {
			return
		}
		if in.Config == nil {
			answer(w, nil, monitor.ErrInvalid)
			return
		}
		answer(w, true, e.ConfigureWatch(in.Mode, *in.Config))
	})
	mux.HandleFunc("POST /api/v1/watch/check", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Mode string }
		if decode(w, r, &in) {
			answer(w, true, e.CheckNow(in.Mode))
		}
	})
	mux.HandleFunc("POST /api/v1/ack", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Mode string
			ID   int64
		}
		if decode(w, r, &in) {
			answer(w, true, e.Ack(in.Mode, in.ID))
		}
	})
	mux.HandleFunc("POST /api/v1/threshold", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Mode, Port string
			Value      int
		}
		if decode(w, r, &in) {
			answer(w, true, e.SetLimit(in.Mode, in.Port, in.Value))
		}
	})
	mux.HandleFunc("GET /api/v1/trend", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		hours, _ := strconv.Atoi(q.Get("hours"))
		v, err := e.Trend(r.Context(), q.Get("mode"), q.Get("device"), q.Get("metric"), hours)
		answer(w, v, err)
	})
	mux.HandleFunc("GET /api/v1/events", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		severity, err := strconv.Atoi(q.Get("severity"))
		if err != nil {
			answer(w, nil, monitor.ErrInvalid)
			return
		}
		v, err := e.Journal(r.Context(), q.Get("mode"), q.Get("kind"), severity, q.Get("search"))
		answer(w, v, err)
	})
	mux.HandleFunc("GET /api/v1/flow-history", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		start, err1 := strconv.ParseInt(q.Get("start"), 10, 64)
		end, err2 := strconv.ParseInt(q.Get("end"), 10, 64)
		if err1 != nil || err2 != nil {
			answer(w, nil, monitor.ErrInvalid)
			return
		}
		result, err := e.FlowHistory(r.Context(), start, end, q.Get("exporter"))
		answer(w, result, err)
	})
	mux.HandleFunc("GET /api/v1/flows", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		minutes, _ := strconv.Atoi(q.Get("minutes"))
		v, err := e.Flows(q.Get("mode"), minutes, q.Get("exporter"))
		answer(w, v, err)
	})
	mux.HandleFunc("GET /api/v1/report", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		hours, _ := strconv.Atoi(q.Get("hours"))
		report, err := e.Report(r.Context(), q.Get("mode"), hours)
		answer(w, report, err)
	})
	mux.HandleFunc("POST /api/v1/maintenance", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Mode   string
			Window core.Maintenance
		}
		if decode(w, r, &in) {
			answer(w, true, e.SetWindow(in.Mode, in.Window))
		}
	})
	mux.HandleFunc("POST /api/v1/targets", func(w http.ResponseWriter, r *http.Request) {
		var in core.Enrollment
		if decode(w, r, &in) {
			if in.Target.Protocol == "snmp" || in.Secret != (core.Secret{}) {
				answer(w, nil, monitor.ErrInvalid)
				return
			}
			id, err := registry.Add(in)
			answer(w, id, err)
		}
	})
	mux.HandleFunc("POST /api/v1/remove", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ ID string }
		if decode(w, r, &in) {
			answer(w, true, registry.Remove(in.ID))
		}
	})
	mux.Handle("GET /", http.FileServer(http.FS(assets)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; object-src 'none'; form-action 'none'")
		if r.Host != host || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+host {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && (token == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1) {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		mux.ServeHTTP(w, r)
	})
}
