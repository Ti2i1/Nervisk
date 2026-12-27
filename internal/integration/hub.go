package integration

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"sync"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/monitor"
)

// Hub is shared by the desktop and loopback transports.
type Hub struct {
	engine   *monitor.Engine
	api      *deviceAPI
	ai       *provider
	mu       sync.Mutex
	previews map[string]preview
	busy     bool
}

type Info struct {
	API      bool    `json:"api"`
	Senders  int     `json:"senders"`
	Provider string  `json:"provider"`
	Model    string  `json:"model"`
	Preview  string  `json:"preview"`
	Summary  Summary `json:"summary"`
}

type preview struct {
	summary Summary
	expires time.Time
}

func New(e *monitor.Engine) (*Hub, error) {
	p, err := newProvider(os.Getenv("STEADYNET_AI_URL"), os.Getenv("STEADYNET_AI_MODEL"), os.Getenv("STEADYNET_AI_KEY"))
	if err != nil {
		return nil, err
	}
	return &Hub{engine: e, ai: p, previews: make(map[string]preview)}, nil
}

// Info captures the exact payload a user can choose to send. The caller
// never supplies a prompt, model, URL or new data in the analysis request.
func (h *Hub) Info(mode string) (Info, error) {
	s, err := h.engine.State(mode)
	if err != nil {
		return Info{}, err
	}
	info := Info{Summary: summarize(s)}
	if h.api != nil {
		info.API = true
		info.Senders = len(h.api.senders)
	}
	if h.ai == nil {
		return info, nil
	}
	info.Provider = h.ai.host
	info.Model = h.ai.model
	info.Preview = rand.Text()
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	for k, p := range h.previews {
		if !p.expires.After(now) {
			delete(h.previews, k)
		}
	}
	if len(h.previews) >= 16 {
		var oldest string
		for k, p := range h.previews {
			if oldest == "" || p.expires.Before(h.previews[oldest].expires) {
				oldest = k
			}
		}
		delete(h.previews, oldest)
	}
	h.previews[info.Preview] = preview{info.Summary, now.Add(5 * time.Minute)}
	return info, nil
}

var (
	ErrDisabled = errors.New("AI is not configured")
	ErrExpired  = errors.New("Refresh the preview before sending another summary")
	ErrBusy     = errors.New("Another analysis is in progress")
	ErrProvider = errors.New("The provider did not return a usable analysis. Check the endpoint, model and API key")
)

func (h *Hub) Analyze(ctx context.Context, id string) (string, error) {
	if h.ai == nil {
		return "", ErrDisabled
	}
	h.mu.Lock()
	p, ok := h.previews[id]
	if !ok || !time.Now().Before(p.expires) {
		h.mu.Unlock()
		return "", ErrExpired
	}
	if h.busy {
		h.mu.Unlock()
		return "", ErrBusy
	}
	delete(h.previews, id)
	h.busy = true
	h.mu.Unlock()
	defer func() { h.mu.Lock(); h.busy = false; h.mu.Unlock() }()
	return h.ai.analyze(ctx, p.summary)
}
