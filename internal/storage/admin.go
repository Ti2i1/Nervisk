package storage

import (
	"context"
	"errors"
	"time"
)

// Admin records requests, not their outcome. The subject deliberately omits
// directory names and user-controlled text.
func (s *Store) Admin(ctx context.Context, action string) error {
	switch action {
	case "backup", "stop":
	default:
		return errors.New("invalid administrative action")
	}
	_, err := s.db.ExecContext(ctx, "INSERT INTO audit(mode,ts,action,subject,value) VALUES('live',?,?,'local service',0)", time.Now().Unix(), action)
	return err
}
