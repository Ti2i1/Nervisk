package storage

import (
	"context"
	"errors"
)

func (s *Store) SaveFlowMinute(ctx context.Context, minute int64, summary, detail []byte) error {
	if s.Space().Low {
		return ErrLowSpace
	}
	if minute < 0 || len(summary) == 0 || len(summary) > 512<<10 || len(detail) == 0 || len(detail) > 1<<20 {
		return errors.New("invalid flow archive size")
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO flow_minutes(minute,summary,detail) VALUES(?,?,?)
 ON CONFLICT(minute) DO UPDATE SET summary=excluded.summary,detail=excluded.detail`, minute, summary, detail)
	return err
}

func (s *Store) ReadFlowMinutes(ctx context.Context, first, last int64, detail bool, visit func(int64, []byte, []byte) error) error {
	if first < 0 || last < first || last-first >= 1440 {
		return errors.New("invalid flow archive range")
	}
	query := "SELECT minute,summary,NULL FROM flow_minutes WHERE minute BETWEEN ? AND ? ORDER BY minute"
	if detail {
		query = "SELECT minute,summary,detail FROM flow_minutes WHERE minute BETWEEN ? AND ? AND detail IS NOT NULL ORDER BY minute"
	}
	rows, err := s.reader().QueryContext(ctx, query, first, last)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var minute int64
		var summary, body []byte
		if err := rows.Scan(&minute, &summary, &body); err != nil {
			return err
		}
		if err := visit(minute, summary, body); err != nil {
			return err
		}
	}
	return rows.Err()
}

// Remove old ranking detail while retaining exporter volume. Run in small
// transactions, including after a long stop or shorter retention setting.
func (s *Store) PruneFlows(ctx context.Context, minute int64) error {
	if s.Space().Low {
		return ErrLowSpace
	}
	for _, item := range []struct {
		query  string
		before int64
	}{
		{"DELETE FROM flow_minutes WHERE minute IN (SELECT minute FROM flow_minutes WHERE minute<=? LIMIT 60)", minute - int64(s.budget.FlowHours)*60},
		{"UPDATE flow_minutes SET detail=NULL WHERE minute IN (SELECT minute FROM flow_minutes WHERE detail IS NOT NULL AND minute<=? LIMIT 60)", minute - 60},
	} {
		for {
			res, err := s.db.ExecContext(ctx, item.query, item.before)
			if err != nil {
				return err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return err
			}
			if n < 60 {
				break
			}
		}
	}
	return nil
}
