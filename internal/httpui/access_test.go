package httpui

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Ti2i1/SteadyNet/internal/control"
)

func TestListenerIsolation(t *testing.T) {
	var tickets control.Tickets
	operator, reader, native := rand.Text(), rand.Text(), rand.Text()
	var stops, backups int
	webHost, nativeHost := "127.0.0.1:9701", "127.0.0.1:9702"
	browser := NewWithAccess(nil, nil, nil, nil, Access{Host: webHost, Token: operator, Reader: reader, Tickets: &tickets})
	service := NewWithAccess(nil, nil, nil, nil, Access{Host: nativeHost, Token: native, Native: true, Web: webHost, Tickets: &tickets,
		Backup:   func(context.Context) (string, error) { backups++; return "file", nil },
		Shutdown: func(context.Context) error { stops++; return nil }})
	post := func(handler http.Handler, base, route, token, origin, body string, want int) string {
		t.Helper()
		req := httptest.NewRequest("POST", base+"/api/v1/"+route, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("route %s: got %d, want %d", route, w.Code, want)
		}
		return w.Body.String()
	}
	tlsURL, webURL := "https://"+nativeHost, "http://"+webHost
	post(service, "http://"+nativeHost, "stop", native, "", `{"confirm":true}`, 403)
	post(service, tlsURL, "stop", native, webURL, `{"confirm":true}`, 403)
	post(service, tlsURL, "stop", operator, "", `{"confirm":true}`, 401)
	post(service, tlsURL, "stop", native, "", `{}`, 400)
	post(service, tlsURL, "ticket", native, "", `{}`, 400)
	post(browser, webURL, "stop", operator, webURL, `{"confirm":true}`, 404)
	post(browser, webURL, "ticket", native, webURL, `{"readOnly":true}`, 401)
	post(browser, webURL, "threshold", reader, webURL, `{}`, 403)
	post(browser, webURL, "analyze", reader, webURL, `{}`, 403)
	post(service, tlsURL, "backup", native, "", `{"name":"untrusted"}`, 400)
	if stops != 0 || backups != 0 {
		t.Fatal("management boundary")
	}
	post(service, tlsURL, "stop", native, "", `{"confirm":true}`, 200)
	post(service, tlsURL, "backup", native, "", `{}`, 200)
	if stops != 1 || backups != 1 {
		t.Fatal("missing administrative action")
	}
	for _, role := range []bool{false, true} {
		input, _ := json.Marshal(map[string]bool{"readOnly": role})
		data := post(service, tlsURL, "ticket", native, "", string(input), 200)
		var link string
		if json.Unmarshal([]byte(data), &link) != nil || !strings.HasPrefix(link, webURL+"/#ticket=") || strings.Contains(link, operator) || strings.Contains(link, reader) {
			t.Fatal("bad launch link")
		}
		ticket, _ := json.Marshal(map[string]string{"ticket": strings.TrimPrefix(link, webURL+"/#ticket=")})
		post(browser, webURL, "session", "", "http://localhost", string(ticket), 403)
		data = post(browser, webURL, "session", "", webURL, string(ticket), 200)
		var response struct {
			Token    string
			ReadOnly bool
		}
		if json.Unmarshal([]byte(data), &response) != nil || response.ReadOnly != role || role && response.Token != reader || !role && response.Token != operator {
			t.Fatal("wrong role")
		}
		post(browser, webURL, "session", "", webURL, string(ticket), 401)
	}
}

func TestAdmissionLimit(t *testing.T) {
	start, release := make(chan struct{}, 16), make(chan struct{})
	defer close(release)
	access := Access{Host: "localhost", Token: rand.Text()}
	h := access.protect(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { start <- struct{}{}; <-release }))
	do := func() int {
		r := httptest.NewRequest("GET", "http://localhost/api/v1/state", nil)
		r.Header.Set("Authorization", "Bearer "+access.Token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	for range 16 {
		go do()
		<-start
	}
	if do() != http.StatusTooManyRequests {
		t.Fatal("busy handler admitted more work")
	}
}
