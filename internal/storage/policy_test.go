package storage

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/Ti2i1/SteadyNet/internal/core"
)

func TestRetentionSplitsHoursWithoutDoubleCounting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	b := DefaultBudget()
	b.RawDays, b.ArchiveDays = 1, 3
	s, err := OpenWithBudget(path, b)
	must(t, err)
	defer s.Close()
	now := int64(10) * day
	start := now - 2*day
	// Two ports and 6000 observations force the transaction boundary
	// through both ports' hours. One sample per port is deliberately missing.
	_, err = s.db.Exec(`WITH RECURSIVE seq(i) AS (SELECT 0 UNION ALL SELECT i+1 FROM seq WHERE i<2999)
 INSERT INTO samples SELECT p,?+i,nullif(i,0),nullif(i*2,0) FROM seq CROSS JOIN (SELECT 'p' AS p UNION ALL SELECT 'q')`, start)
	must(t, err)
	_, err = s.db.Exec("INSERT INTO samples VALUES('p',?,3000,6000),('lost',?,NULL,NULL),('expired',?,1,1)", now-1, start, now-5*day)
	must(t, err)
	n, err := s.rollupBatch(t.Context(), now-day, now-3*day)
	must(t, err)
	if n != 5000 {
		t.Fatal(n)
	}
	must(t, s.Close())
	s, err = OpenWithBudget(path, b)
	must(t, err)
	defer s.Close()
	for range 2 {
		must(t, s.Maintain(t.Context(), now))
	}
	points, err := s.History(t.Context(), "p", start, now, 3600)
	must(t, err)
	if len(points) != 2 || points[0].RX != 1500 || points[0].TX != 3000 || !points[0].Aggregated || points[0].Observations != 2999 || points[1].Aggregated {
		t.Fatal(points)
	}
	weighted, err := s.History(t.Context(), "p", start, now, 3*day)
	must(t, err)
	if len(weighted) != 1 || weighted[0].RX != 1500.5 || weighted[0].Observations != 3000 {
		t.Fatal(weighted)
	}
	missing, err := s.History(t.Context(), "lost", start, now, 3600)
	must(t, err)
	if len(missing) != 1 || missing[0].Valid || !missing[0].Aggregated {
		t.Fatal(missing)
	}
	var expired int
	must(t, s.db.QueryRow("SELECT count(*) FROM sample_hours WHERE port='expired'").Scan(&expired))
	if expired != 0 {
		t.Fatal("expired data kept")
	}
	must(t, s.Maintain(t.Context(), now+5*day))
	must(t, s.db.QueryRow("SELECT count(*) FROM sample_hours").Scan(&expired))
	if expired != 0 {
		t.Fatal("archive grew without bound")
	}
}

func TestRetentionFailureRollsBack(t *testing.T) {
	s, err := Open(":memory:")
	must(t, err)
	defer s.Close()
	_, err = s.db.Exec(`INSERT INTO samples VALUES('p',3600,1,1);
 CREATE TRIGGER halt BEFORE DELETE ON samples BEGIN SELECT raise(ABORT,'stop'); END;`)
	must(t, err)
	if _, err = s.rollupBatch(t.Context(), 7200, 0); err == nil {
		t.Fatal("delete failure not propagated")
	}
	var raw, hours int
	must(t, s.db.QueryRow("SELECT (SELECT count(*) FROM samples),(SELECT count(*) FROM sample_hours)").Scan(&raw, &hours))
	if raw != 1 || hours != 0 {
		t.Fatal("partially applied aggregation")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err = s.Maintain(ctx, day*10); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestLowSpaceRejectsTelemetryAndPreservesSettings(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "low.db"))
	must(t, err)
	defer s.Close()
	must(t, s.SetLimit("live", "p", 81, 1))
	s.space.Store(&Space{Known: true, Low: true})
	if err = s.Write("live", []core.Device{{ID: "test"}}, nil, 2); !errors.Is(err, ErrLowSpace) {
		t.Fatal(err)
	}
	if err = s.AppendEvents([]core.Event{{}}); !errors.Is(err, ErrLowSpace) {
		t.Fatal(err)
	}
	if err = s.Maintain(t.Context(), day*5); !errors.Is(err, ErrLowSpace) {
		t.Fatal(err)
	}
	v, err := s.Limits("live")
	must(t, err)
	if v["p"] != 81 {
		t.Fatal("low space altered settings")
	}
	s.space.Store(&Space{Known: true})
	must(t, s.Write("live", []core.Device{{ID: "test"}}, nil, 3))
	if _, err = s.reader().Exec("UPDATE limits SET threshold=33"); err == nil {
		t.Fatal("report reader can write")
	}
	if s.reader().Stats().MaxOpenConnections != 2 {
		t.Fatal("unbounded readers")
	}
}

func TestMigrateSchemaSix(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", path)
	must(t, err)
	_, err = db.Exec(migrations[0].sql + " PRAGMA user_version=6; INSERT INTO limits VALUES('live','p',71);")
	must(t, err)
	must(t, db.Close())
	s, err := Open(path)
	must(t, err)
	defer s.Close()
	limits, err := s.Limits("live")
	must(t, err)
	if limits["p"] != 71 {
		t.Fatal("lost settings")
	}
	must(t, s.Maintain(t.Context(), day*8))
}
