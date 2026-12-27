package httpui

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/control"
	"github.com/Ti2i1/SteadyNet/internal/monitor"
)

// Access is local to one listener. Never share a web bearer with a native
// listener or expose a management function to the unauthenticated asset mux.
type Access struct {
	Host, Token, Reader string
	Native              bool
	Tickets             *control.Tickets
	Web                 string
	Backup              func(context.Context) (string, error)
	Shutdown            func(context.Context) error
}

type answerFunc func(http.ResponseWriter, any, error)
type decodeFunc func(http.ResponseWriter, *http.Request, any) bool

func (a Access) management(mux *http.ServeMux, answer answerFunc, decode decodeFunc) {
	if !a.Native {
		if a.Tickets != nil && a.Reader != "" && a.Token != "" {
			mux.HandleFunc("POST /api/v1/session", func(w http.ResponseWriter, r *http.Request) {
				var input struct {
					Ticket string `json:"ticket"`
				}
				if !decode(w, r, &input) {
					return
				}
				reader, ok := a.Tickets.Consume(input.Ticket)
				if !ok {
					http.Error(w, "Invalid or expired link", http.StatusUnauthorized)
					return
				}
				token := a.Token
				if reader {
					token = a.Reader
				}
				answer(w, struct {
					Token    string `json:"token"`
					ReadOnly bool   `json:"readOnly"`
				}{token, reader}, nil)
			})
		}
		return
	}
	if a.Tickets != nil && a.Web != "" {
		mux.HandleFunc("POST /api/v1/ticket", func(w http.ResponseWriter, r *http.Request) {
			var in struct {
				ReadOnly *bool `json:"readOnly"`
			}
			if !decode(w, r, &in) {
				return
			}
			if in.ReadOnly == nil {
				answer(w, nil, monitor.ErrInvalid)
				return
			}
			id, err := a.Tickets.Issue(*in.ReadOnly)
			if errors.Is(err, control.ErrTicketsFull) {
				w.Header().Set("Retry-After", "60")
				http.Error(w, "Too many unused links", http.StatusTooManyRequests)
				return
			}
			answer(w, "http://"+a.Web+"/#ticket="+id, err)
		})
	}
	if a.Backup != nil {
		mux.HandleFunc("POST /api/v1/backup", func(w http.ResponseWriter, r *http.Request) {
			var input *struct{}
			if !decode(w, r, &input) {
				return
			}
			if input == nil {
				answer(w, nil, monitor.ErrInvalid)
				return
			}
			// Do not extend the write deadline on general console requests.
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(11 * time.Minute))
			path, err := a.Backup(r.Context())
			answer(w, path, err)
		})
	}
	if a.Shutdown != nil {
		mux.HandleFunc("POST /api/v1/stop", func(w http.ResponseWriter, r *http.Request) {
			var in struct {
				Confirm bool `json:"confirm"`
			}
			if !decode(w, r, &in) {
				return
			}
			if !in.Confirm {
				answer(w, nil, monitor.ErrInvalid)
				return
			}
			answer(w, true, a.Shutdown(r.Context()))
		})
	}
}

func bearer(header, key string) bool {
	return key != "" && subtle.ConstantTimeCompare([]byte(header), []byte("Bearer "+key)) == 1
}

func (a Access) protect(next http.Handler) http.Handler {
	slots := make(chan struct{}, 16)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; object-src 'none'; form-action 'none'")
		origin := r.Header.Get("Origin")
		if r.Host != a.Host || a.Native && (r.TLS == nil || origin != "") || origin != "" && origin != "http://"+a.Host {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		api := strings.HasPrefix(r.URL.Path, "/api/")
		exchange := !a.Native && a.Tickets != nil && r.Method == http.MethodPost && r.URL.Path == "/api/v1/session"
		if (api || a.Native) && !exchange {
			header := r.Header.Get("Authorization")
			if !bearer(header, a.Token) {
				if a.Native || !bearer(header, a.Reader) {
					http.Error(w, "Unauthorized", http.StatusUnauthorized)
					return
				}
				if r.Method != http.MethodGet && r.Method != http.MethodHead {
					http.Error(w, "Read-only session", http.StatusForbidden)
					return
				}
			}
		}
		if api {
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			default:
				w.Header().Set("Retry-After", "1")
				http.Error(w, "Service busy", http.StatusTooManyRequests)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
