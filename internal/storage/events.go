package storage

import (
	"context"

	"github.com/Ti2i1/SteadyNet/internal/core"
)

const eventCapacity = 20000

func (s *Store) AppendEvents(batch []core.Event) error {
	if len(batch) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`INSERT INTO events(ts,minute,source,kind,severity,topic,message,repeats)
 VALUES(?,?,?,?,?,?,?,1)
 ON CONFLICT(minute,source,kind,severity,topic,message)
 DO UPDATE SET ts=max(ts,excluded.ts), repeats=repeats+1`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, e := range batch {
		if _, err = stmt.Exec(e.Time, e.Time/60, e.Source, e.Kind, e.Severity, e.Topic, e.Message); err != nil {
			return err
		}
	}
	// No AUTOINCREMENT so updates to a repeated event do not consume row IDs.
	if _, err = tx.Exec("DELETE FROM events WHERE id <= (SELECT max(id) FROM events) - ?", eventCapacity); err != nil {
		return err
	}
	return tx.Commit()
}

// Events returns one extra result so the UI can state when it is truncated.
func (s *Store) Events(ctx context.Context, kind string, severity int, search string) ([]core.Event, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,ts,source,kind,severity,topic,message,repeats
 FROM events WHERE severity<=? AND (?='' OR kind=?)
 AND (?='' OR instr(lower(source || ' ' || topic || ' ' || message),lower(?))>0)
 ORDER BY ts DESC,id DESC LIMIT 201`, severity, kind, kind, search, search)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []core.Event{}
	for rows.Next() {
		var e core.Event
		if err := rows.Scan(&e.ID, &e.Time, &e.Source, &e.Kind, &e.Severity, &e.Topic, &e.Message, &e.Count); err != nil {
			return nil, err
		}
		result = append(result, e)
	}
	return result, rows.Err()
}
