package control

import (
	"crypto/rand"
	"errors"
	"sync"
	"time"
)

// Tickets is shared by the TLS management endpoint and the optional web
// listener. A launch URL never carries a reusable bearer token.
type Tickets struct {
	mu      sync.Mutex
	pending map[string]ticket
}

type ticket struct {
	expires time.Time
	reader  bool
}

var ErrTicketsFull = errors.New("too many unused launch links")

func (t *Tickets) Issue(reader bool) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	for id, item := range t.pending {
		if !item.expires.After(now) {
			delete(t.pending, id)
		}
	}
	if len(t.pending) >= 32 {
		return "", ErrTicketsFull
	}
	if t.pending == nil {
		t.pending = make(map[string]ticket)
	}
	id := rand.Text()
	t.pending[id] = ticket{expires: now.Add(time.Minute), reader: reader}
	return id, nil
}

func (t *Tickets) Consume(id string) (reader, valid bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	item, ok := t.pending[id]
	delete(t.pending, id)
	return item.reader, ok && item.expires.After(time.Now())
}
