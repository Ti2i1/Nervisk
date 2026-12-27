package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/Ti2i1/SteadyNet/internal/core"
	"github.com/shirou/gopsutil/v4/disk"
)

const day int64 = 86400

// Budget controls one writer and two smaller read caches. Durations are
// independent so shrinking a flow archive never purges incident history.
type Budget struct {
	CacheMiB    int `json:"cacheMiB"`
	ReserveMiB  int `json:"reserveMiB"`
	RawDays     int `json:"rawDays"`
	ArchiveDays int `json:"archiveDays"`
	SensorDays  int `json:"sensorDays"`
	EventDays   int `json:"eventDays"`
	HealthDays  int `json:"healthDays"`
	AlarmDays   int `json:"alarmDays"`
	FlowHours   int `json:"flowHours"`
}

func DefaultBudget() Budget {
	return Budget{CacheMiB: 8, ReserveMiB: 128, RawDays: 7, ArchiveDays: 30, SensorDays: 7, EventDays: 7, HealthDays: 90, AlarmDays: 90, FlowHours: 24}
}

func (b Budget) Validate() error {
	for _, days := range []int{b.RawDays, b.SensorDays, b.ArchiveDays, b.EventDays, b.HealthDays, b.AlarmDays} {
		if days < 1 || days > 3650 {
			return errors.New("retention must be between 1 and 3650 days")
		}
	}
	if b.RawDays > b.ArchiveDays {
		return errors.New("hourly retention cannot be shorter than raw retention")
	}
	if b.CacheMiB < 1 || b.CacheMiB > 256 || b.ReserveMiB < 16 || b.ReserveMiB > 65536 {
		return errors.New("invalid database cache or free disk reserve")
	}
	if b.FlowHours < 1 || b.FlowHours > 24*90 {
		return errors.New("flow retention must be between 1 and 2160 hours")
	}
	return nil
}

func (s *Store) Budget() Budget { return s.budget }

var ErrLowSpace = errors.New("free disk space below reserve, telemetry writes suspended")

type Space struct {
	Known     bool   `json:"known"`
	FreeBytes uint64 `json:"freeBytes"`
	Low       bool   `json:"low"`
}

func (s *Store) Space() Space {
	if p := s.space.Load(); p != nil {
		return *p
	}
	return Space{}
}

func (s *Store) CheckSpace() error {
	if s.owner == nil {
		return nil
	}
	u, err := disk.Usage(filepath.Dir(s.path))
	if err != nil {
		s.space.Store(&Space{Low: s.Space().Low})
		return errors.New("cannot determine available disk space")
	}
	s.space.Store(&Space{Known: true, FreeBytes: u.Free, Low: u.Free < uint64(s.budget.ReserveMiB)<<20})
	if s.Space().Low {
		return ErrLowSpace
	}
	return nil
}

func (s *Store) reader() *sql.DB {
	if s.readers != nil {
		return s.readers
	}
	return s.db
}

type cutoffs struct{ raw, archive, sensors, events, health, alarms int64 }

func (s *Store) Maintain(ctx context.Context, now int64) error {
	if s.Space().Low {
		return ErrLowSpace
	}
	if err := s.PruneFlows(ctx, now/60); err != nil {
		return err
	}
	b := s.budget
	before := func(days int) int64 { return now - int64(days)*day }
	hour := func(days int) int64 { return before(days) / 3600 * 3600 }
	return s.prune(ctx, cutoffs{hour(b.RawDays), hour(b.ArchiveDays), before(b.SensorDays), before(b.EventDays), hour(b.HealthDays), before(b.AlarmDays)})
}

// Use the same deterministic primary keys for aggregation and deletion
// inside one transaction. Re-running after a crash cannot double count data.
func (s *Store) rollupBatch(ctx context.Context, before, archive int64) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if archive < before {
		_, err = tx.ExecContext(ctx, `INSERT INTO sample_hours(port,hour,first_ts,last_ts,n,rx,tx)
 SELECT port,ts-ts%3600,min(ts),max(ts),count(rx),coalesce(sum(rx),0),coalesce(sum(tx),0)
 FROM (SELECT port,ts,rx,tx FROM samples WHERE ts<? ORDER BY ts,port LIMIT 5000)
 WHERE ts>=? GROUP BY port,ts-ts%3600
 ON CONFLICT(port,hour) DO UPDATE SET first_ts=min(first_ts,excluded.first_ts),
 last_ts=max(last_ts,excluded.last_ts),n=n+excluded.n,rx=rx+excluded.rx,tx=tx+excluded.tx`, before, archive)
		if err != nil {
			return 0, err
		}
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM samples WHERE (port,ts) IN
 (SELECT port,ts FROM samples WHERE ts<? ORDER BY ts,port LIMIT 5000)`, before)
	if err != nil {
		return 0, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	return n, tx.Commit()
}

func (s *Store) prune(ctx context.Context, c cutoffs) error {
	for {
		n, err := s.rollupBatch(ctx, c.raw, c.archive)
		if err != nil {
			return err
		}
		if n < 5000 {
			break
		}
	}
	for _, p := range []struct {
		table, key, condition string
		cutoff                int64
	}{
		{"sample_hours", "port,hour", "hour<?", c.archive},
		{"sensor_bins", "device,sensor,unit,bucket", "bucket<?", c.sensors - c.sensors%core.SensorInterval},
		{"events", "id", "ts<?", c.events},
		{"health", "device,hour", "hour<?", c.health},
		{"maintenance", "mode,device", "finish<?", c.alarms},
		{"alarms", "id", "closed>0 AND closed<?", c.alarms},
	} {
		// SQL identifiers here are private constants, independent of user input.
		statement := fmt.Sprintf("DELETE FROM %s WHERE (%s) IN (SELECT %s FROM %s WHERE %s LIMIT 5000)", p.table, p.key, p.key, p.table, p.condition)
		for {
			res, err := s.db.ExecContext(ctx, statement, p.cutoff)
			if err != nil {
				return err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return err
			}
			if n < 5000 {
				break
			}
		}
	}
	return nil
}
