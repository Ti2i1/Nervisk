package integration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/core"
)

func TestExplicitAIRequest(t *testing.T) {
	h := testHub(t)
	if _, err := h.Analyze(t.Context(), ""); err != ErrDisabled {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "http://example.test/ai", "https://user:pass@example.test/ai", "https://example.test/ai?key=secret", "https://example.test/ai#secret"} {
		if _, err := newProvider(bad, "test", "test-provider-key"); err == nil {
			t.Fatal("bad provider accepted")
		}
	}
	var count atomic.Int32
	var payload string
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		if r.Header.Get("Authorization") != "Bearer test-provider-key" || r.URL.Path != "/v1/chat/completions" || r.Method != "POST" {
			t.Error("wrong request")
		}
		var body struct {
			Model    string
			Messages []struct{ Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Messages) != 2 || body.Messages[1].Content != payload || body.Model != "test-model" {
			t.Error("payload did not match preview")
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"Check gateway."}}]}`)
	}))
	defer ts.Close()
	var err error
	h.ai, err = newProvider(ts.URL+"/v1/chat/completions", "test-model", "test-provider-key")
	if err != nil {
		t.Fatal(err)
	}
	h.ai.client.Transport = ts.Client().Transport
	info, err := h.Info(core.Live)
	if err != nil || count.Load() != 0 || info.Preview == "" {
		t.Fatal(info, err)
	}
	data, _ := json.Marshal(info)
	if strings.Contains(string(data), "test-provider-key") {
		t.Fatal("key leak")
	}
	b, _ := json.Marshal(info.Summary)
	payload = string(b)
	if err := h.engine.Apply(core.Reading{Device: core.Device{ID: "local", Name: "must stay private", Status: "up"}}, time.Now(), time.Second); err != nil {
		t.Fatal(err)
	}
	answer, err := h.Analyze(t.Context(), info.Preview)
	if err != nil || answer != "Check gateway." || count.Load() != 1 {
		t.Fatal(answer, err)
	}
	if _, err = h.Analyze(t.Context(), info.Preview); err != ErrExpired {
		t.Fatal("preview was reusable")
	}
	h.previews["old"] = preview{expires: time.Now().Add(-time.Hour)}
	if _, err = h.Analyze(t.Context(), "old"); err != ErrExpired {
		t.Fatal("accepted expired preview")
	}
}

func TestProviderErrorsAndRedirect(t *testing.T) {
	for _, code := range []int{200, 307, 401, 500} {
		ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/ai" {
				t.Error("redirect followed")
			}
			w.Header().Set("Location", "/other")
			w.WriteHeader(code)
			fmt.Fprint(w, strings.Repeat("private", 12000))
		}))
		p, err := newProvider(ts.URL+"/ai", "test", "test-provider-key")
		if err != nil {
			t.Fatal(err)
		}
		p.client.Transport = ts.Client().Transport
		if answer, err := p.analyze(t.Context(), Summary{}); answer != "" || err != ErrProvider {
			t.Fatal("raw provider error or response returned")
		}
		ts.Close()
	}
}
