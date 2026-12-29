package integration

import (
	"context"
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/netutil"

	"github.com/Ti2i1/SteadyNet/internal/core"
	"github.com/Ti2i1/SteadyNet/internal/monitor"
)

type Config struct{ Listen, Cert, KeyFile, Devices string }

const maxDeviceConnections = 64

// Keep one counter per configured key. Unknown clients cannot allocate entries.
type statusBudget struct {
	mu    sync.Mutex
	start time.Time
	count int
}

func (b *statusBudget) allow(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.start.IsZero() || now.Sub(b.start) >= time.Second {
		b.start = now
		b.count = 0
	}
	if b.count >= 5 {
		return false
	}
	b.count++
	return true
}

type credential struct {
	status *statusBudget
	token  string
	device *sender
}
type deviceAPI struct {
	engine      *monitor.Engine
	credentials []credential
	senders     []*sender
}

var validID = regexp.MustCompile("^[a-z][a-z0-9_]{0,30}$")
var validToken = regexp.MustCompile("^[A-Za-z0-9._~-]{32,128}$")

func (a *deviceAPI) add(id, key string) error {
	if !validToken.MatchString(key) {
		return errors.New("expected a 32–128 character device or status key using letters, digits, dot, underscore, tilde or hyphen")
	}
	for _, c := range a.credentials {
		if c.token == key || c.device != nil && c.device.id == id {
			return errors.New("use a unique identity and key for every API client")
		}
	}
	c := credential{token: key, status: &statusBudget{}}
	if id != "" {
		c.device = &sender{id: id}
		a.senders = append(a.senders, c.device)
	}
	a.credentials = append(a.credentials, c)
	return nil
}

func (a *deviceAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	fail := func(code int, msg string) {
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
	}
	if r.Header.Get("Origin") != "" || r.URL.RawQuery != "" {
		fail(400, "Direct requests only, without query parameters")
		return
	}
	auth := r.Header.Get("Authorization")
	var accepted *credential
	for i := range a.credentials {
		c := &a.credentials[i]
		if subtle.ConstantTimeCompare([]byte(auth), []byte("Bearer "+c.token)) == 1 {
			accepted = c
		}
	}
	if accepted == nil || len(r.Header.Values("Authorization")) != 1 {
		w.Header().Set("WWW-Authenticate", "Bearer")
		fail(401, "Invalid API key")
		return
	}
	switch r.URL.Path {
	case "/api/v1/status":
		if r.Method != "GET" {
			w.Header().Set("Allow", "GET")
			fail(405, "Use GET")
			return
		}
		if !accepted.status.allow(time.Now()) {
			w.Header().Set("Retry-After", "1")
			fail(429, "Too many status requests")
			return
		}
	case "/api/v1/telemetry":
		if r.Method != "POST" {
			w.Header().Set("Allow", "POST")
			fail(405, "Use POST")
			return
		}
		if accepted.device == nil {
			fail(403, "Read-only key")
			return
		}
		if t, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || t != "application/json" || len(r.Header.Values("Content-Type")) != 1 {
			fail(415, "Expected application/json")
			return
		}
		sensors, err := decodeSensors(http.MaxBytesReader(w, r.Body, 1024))
		if err != nil {
			fail(400, "Expected a JSON object with supported numeric readings, up to 1024 bytes")
			return
		}
		if err := accepted.device.accept(a.engine, time.Now(), sensors); err != nil {
			if errors.Is(err, errRate) {
				w.Header().Set("Retry-After", "5")
				fail(429, errRate.Error())
				return
			}
			fail(503, "Could not record telemetry")
			return
		}
	default:
		fail(404, "Unknown endpoint")
		return
	}
	s, err := a.engine.State(core.Live)
	if err != nil {
		fail(503, "Status unavailable")
		return
	}
	_ = json.NewEncoder(w).Encode(summarize(s))
}

// Start is called once before exposing the UI. Never share the browser session
// or its management endpoints with network devices.
func (h *Hub) Start(ctx context.Context, wg *sync.WaitGroup, c Config) error {
	if c == (Config{}) {
		return h.engine.RetireSenders(nil)
	}
	addr, err := netip.ParseAddrPort(c.Listen)
	if err != nil || !(addr.Addr().IsLoopback() || addr.Addr().IsPrivate()) || addr.Addr().IsUnspecified() {
		return errors.New("specify an explicit loopback or private IP and port for -api")
	}
	secure := c.Cert != "" || c.KeyFile != ""
	if !secure && !addr.Addr().IsLoopback() {
		return errors.New("LAN access requires both -api-cert and -api-key-file")
	}
	a := &deviceAPI{engine: h.engine}
	if key := os.Getenv("STEADYNET_STATUS_KEY"); key != "" {
		if err := a.add("", key); err != nil {
			return err
		}
	}
	if c.Devices != "" {
		ids := strings.Split(c.Devices, ",")
		if len(ids) > 32 {
			return errors.New("at most 32 device API senders")
		}
		for _, id := range ids {
			if !validID.MatchString(id) {
				return errors.New("device IDs must be lowercase ASCII identifiers up to 31 characters")
			}
			name := "STEADYNET_DEVICE_" + strings.ToUpper(id) + "_KEY"
			if err := a.add(id, os.Getenv(name)); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		}
	}
	if h.ai != nil {
		for _, c := range a.credentials {
			if c.token == h.ai.key {
				return errors.New("use separate credentials for the device API and the AI provider")
			}
		}
	}
	if len(a.credentials) == 0 {
		return errors.New("set STEADYNET_STATUS_KEY or configure -api-devices")
	}
	srv := &http.Server{Handler: a, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 12 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 4096}
	if secure {
		pair, err := tls.LoadX509KeyPair(c.Cert, c.KeyFile)
		if err != nil {
			return fmt.Errorf("device API certificate: %w", err)
		}
		srv.TLSConfig = &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}
	}
	listener, err := net.Listen("tcp", addr.String())
	if err != nil {
		return err
	}
	listener = netutil.LimitListener(listener, maxDeviceConnections)
	now := time.Now()
	configured := make(map[string]bool, len(a.senders))
	for _, s := range a.senders {
		configured["push-"+s.id] = true
		s.deadline = now.Add(3 * reportInterval)
		if err := s.publish(h.engine, now, "unknown", nil); err != nil {
			listener.Close()
			return err
		}
	}
	if err := h.engine.RetireSenders(configured); err != nil {
		listener.Close()
		return err
	}
	h.api = a
	log.Printf("Device API listening on %s (TLS %t)", listener.Addr(), secure)
	wg.Go(func() {
		var err error
		if secure {
			err = srv.ServeTLS(listener, "", "")
		} else {
			err = srv.Serve(listener)
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("Device API stopped: %v", err)
		}
	})
	wg.Go(func() {
		var tick <-chan time.Time
		if len(a.senders) > 0 {
			timer := time.NewTicker(5 * time.Second)
			defer timer.Stop()
			tick = timer.C
		}
		for {
			select {
			case <-ctx.Done():
				shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				if err := srv.Shutdown(shutdown); err != nil {
					_ = srv.Close()
				}
				return
			case now := <-tick:
				for _, s := range a.senders {
					if err := s.check(h.engine, now); err != nil {
						log.Printf("Device heartbeat: %v", err)
					}
				}
			}
		}
	})
	return nil
}
