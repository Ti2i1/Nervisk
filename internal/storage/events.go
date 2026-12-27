package storage

import (
	"context"

	"github.com/Ti2i1/SteadyNet/internal/core"
)

const eventCapacity = 20000

func (s *Store) AppendEvents(batch []core.Event) error {
	if s.Space().Low {
		return ErrLowSpace
	}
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
	// Match the text shown in the journal even for traps stored before the
	// switch to English. Incoming syslog messages are sender-provided text.
	rows, err := s.reader().QueryContext(ctx, `WITH journal AS (
 SELECT id,ts,source,kind,severity,topic,repeats,
 CASE WHEN kind='trap' AND instr(message,' · ') > 0 THEN
   CASE substr(message,1,instr(message,' · ')-1)
     WHEN 'Gerätemeldung' THEN 'Device notification'
     WHEN 'Kaltstart' THEN 'Cold start'
     WHEN 'Warmstart' THEN 'Warm start'
     WHEN 'Verbindung getrennt' THEN 'Link down'
     WHEN 'Verbindung hergestellt' THEN 'Link up'
     WHEN 'Anmeldung fehlgeschlagen' THEN 'Authentication failure'
     WHEN 'EGP-Nachbar verloren' THEN 'EGP neighbor lost'
     ELSE substr(message,1,instr(message,' · ')-1)
   END || substr(message,instr(message,' · '))
 ELSE message END AS display_text
 FROM events WHERE severity<=? AND (?='' OR kind=?))
 SELECT id,ts,source,kind,severity,topic,display_text,repeats FROM journal
 WHERE (?='' OR instr(lower(source || ' ' || topic || ' ' || display_text),lower(?))>0)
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
