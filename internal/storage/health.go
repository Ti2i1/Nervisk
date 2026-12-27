package storage

import (
	"context"
	"database/sql"
	"github.com/Ti2i1/SteadyNet/internal/core"
)

func rollup(tx *sql.Tx, d core.Device, now int64) error {
	h := core.Check(d, d.Maintenance)
	_, err := tx.Exec(`INSERT INTO health(device,hour,up,down,unknown,maintenance,timed,ms,sent,received)
 VALUES(?,?,?,?,?,?,?,?,?,?) ON CONFLICT(device,hour) DO UPDATE SET
 up=up+excluded.up,down=down+excluded.down,unknown=unknown+excluded.unknown,
 maintenance=maintenance+excluded.maintenance,timed=timed+excluded.timed,ms=ms+excluded.ms,
 sent=sent+excluded.sent,received=received+excluded.received`, d.ID, now/3600*3600, h.Up, h.Down, h.Unknown, h.Maintenance, h.Timed, h.Milliseconds, h.Sent, h.Received)
	return err
}
func (s *Store) Report(ctx context.Context, r *core.Report) error {
	rows, err := s.reader().QueryContext(ctx, `SELECT device,(hour-?)/?,sum(up),sum(down),sum(unknown),sum(maintenance),sum(timed),sum(ms),sum(sent),sum(received)
 FROM health WHERE hour>=? AND hour<? GROUP BY device,(hour-?)/?`, r.Start, r.Step, r.Start, r.End, r.Start, r.Step)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var h core.Health
		var id string
		var i int
		if err := rows.Scan(&id, &i, &h.Up, &h.Down, &h.Unknown, &h.Maintenance, &h.Timed, &h.Milliseconds, &h.Sent, &h.Received); err != nil {
			return err
		}
		if bins, ok := r.Devices[id]; ok && i >= 0 && i < len(bins) {
			bins[i] = h
		}
	}
	return rows.Err()
}
func (s *Store) Windows(mode string, now int64) ([]core.Maintenance, error) {
	rows, err := s.db.Query("SELECT device,start,finish FROM maintenance WHERE mode=? AND finish>? ORDER BY start", mode, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []core.Maintenance{}
	for rows.Next() {
		var m core.Maintenance
		if err := rows.Scan(&m.Device, &m.Start, &m.End); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
func (s *Store) SetWindow(mode string, m core.Maintenance, now int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("DELETE FROM maintenance WHERE mode=? AND device=?", mode, m.Device); err != nil {
		return err
	}
	if m.End > 0 {
		if _, err = tx.Exec("INSERT INTO maintenance VALUES(?,?,?,?)", mode, m.Device, m.Start, m.End); err != nil {
			return err
		}
	}
	if _, err = tx.Exec("INSERT INTO audit(mode,ts,action,subject,value) VALUES(?,?,'maintenance',?,?)", mode, now, m.Device, m.End); err != nil {
		return err
	}
	return tx.Commit()
}
