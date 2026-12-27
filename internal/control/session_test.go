package control

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestSessionIsolationAndReconnect(t *testing.T) {
	dir := t.TempDir()
	establish := func(rotate bool) (Session, func()) {
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		s, pair, err := CreateSession(dir, l.Addr().String(), "127.0.0.1:9731", rotate)
		if err != nil {
			l.Close()
			t.Fatal(err)
		}
		if err = s.Save(dir); err != nil {
			l.Close()
			t.Fatal(err)
		}
		srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer "+s.Native || r.URL.Path != "/api/v1/health" {
				w.WriteHeader(401)
				return
			}
			io.WriteString(w, "true")
		})}
		go srv.Serve(tls.NewListener(l, &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS13}))
		return s, func() { srv.Close(); l.Close() }
	}
	c := &Client{Dir: dir}
	defer c.Close()
	first, stop := establish(false)
	defer stop()
	call := func() error {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		_, err := c.Do(ctx, "GET", "health", nil)
		return err
	}
	if err := call(); err != nil {
		t.Fatal(err)
	}
	stop()
	if call() == nil {
		t.Fatal("failed to notice outage")
	}
	second, closeSecond := establish(false)
	defer closeSecond()
	if second.Operator != first.Operator || first.Native == second.Native || second.Reader != first.Reader {
		t.Fatal("wrong session lifetime")
	}
	if err := call(); err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{"https://example.invalid", "//bad", "../health", "health#other", "health\r\n"} {
		if _, err := c.Do(t.Context(), "GET", route, nil); err == nil {
			t.Fatal("arbitrary destination")
		}
	}
	second.Certificate = first.Certificate

	if err := second.Save(dir); err != nil {
		t.Fatal(err)
	}
	if call() == nil {
		t.Fatal("accepted a different TLS identity")
	}
	next, _, err := CreateSession(dir, "127.0.0.1:22", first.Web, true)
	if err != nil || next.Operator == first.Operator || next.Reader == first.Reader {
		t.Fatal("rotation failed", err)
	}
	if _, _, err = CreateSession(dir, "0.0.0.0:1234", "", false); err == nil {
		t.Fatal("non-loopback control")
	}
	if runtime.GOOS != "windows" {
		if err = os.Chmod(filepath.Join(dir, filename), 0644); err != nil {
			t.Fatal(err)
		}
		if _, err = Load(dir); err == nil {
			t.Fatal("public descriptor accepted")
		}
	}
}
