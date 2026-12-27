package storage

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/Ti2i1/SteadyNet/internal/core"
)

func TestBackupAndRestore(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "metrics #1.db")
	s, err := Open(path)
	must(t, err)
	defer s.Close()
	target := core.Target{ID: "host-lab", Name: "Lab", Host: "127.0.0.1", Protocol: "tcp", Port: 80, Interval: 30}
	must(t, s.AddTarget(target, 1))
	must(t, s.SaveWatchConfig(core.WatchConfig{Interval: 900}, 2))
	must(t, s.SetLimit("live", "p", 73, 3))
	item := core.Device{ID: target.ID, Ports: []core.Port{{ID: "p", Point: core.Point{Time: 5, RX: 25, TX: 33, Valid: true}}}}
	must(t, s.Write("live", []core.Device{item}, nil, 5))
	backup := filepath.Join(dir, "backup #1.db")
	must(t, s.Backup(t.Context(), backup))
	must(t, s.SetLimit("live", "p", 99, 10))
	if err = s.Backup(t.Context(), backup); !errors.Is(err, os.ErrExist) {
		t.Fatalf("overwrite backup: %v", err)
	}
	restore := filepath.Join(dir, "new")
	must(t, Restore(t.Context(), backup, restore))
	if err = Restore(t.Context(), backup, dir); !errors.Is(err, os.ErrExist) {
		t.Fatal("restore replaced a directory", err)
	}
	x, err := Open(filepath.Join(restore, "metrics.db"))
	must(t, err)
	defer x.Close()
	targets, err := x.Targets()
	must(t, err)
	if len(targets) != 1 || targets[0].ID != target.ID {
		t.Fatal("missing targets")
	}
	c, err := x.WatchConfig()
	must(t, err)
	if c.Interval != 900 {
		t.Fatal("lost watch configuration")
	}
	limits, err := x.Limits("live")
	must(t, err)
	if limits["p"] != 73 {
		t.Fatal("snapshot not isolated")
	}
	points, err := x.History(t.Context(), "p", 0, 10, 1)
	must(t, err)
	if len(points) != 1 || points[0].RX != 25 || points[0].TX != 33 {
		t.Fatal("lost history")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err = s.Backup(ctx, filepath.Join(dir, "cancel.db")); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	bad := filepath.Join(dir, "bad.db")
	must(t, os.WriteFile(bad, make([]byte, 1024), 0600))
	if Restore(t.Context(), bad, filepath.Join(dir, "bad")) == nil {
		t.Fatal("restored invalid database")
	}
	if _, err = os.Stat(filepath.Join(dir, "bad", "metrics.db")); !os.IsNotExist(err) {
		t.Fatal("invalid snapshot published")
	}
}

func TestMigrationIsAtomic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", path)
	must(t, err)
	_, err = db.Exec(`CREATE TABLE targets(id TEXT PRIMARY KEY, config BLOB NOT NULL);
 INSERT INTO targets VALUES('a','{"name":"lab","host":"localhost","protocol":"tcp","port":80,"interval":60}');
 CREATE TABLE alarms(bad_column TEXT);
 PRAGMA user_version=5;`)
	must(t, err)
	must(t, db.Close())
	if _, err = Open(path); err == nil {
		t.Fatal("inconsistent old schema accepted")
	}
	db, err = sql.Open("sqlite", path)
	must(t, err)
	var version, tables int
	must(t, db.QueryRow("PRAGMA user_version").Scan(&version))
	must(t, db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name='samples'").Scan(&tables))
	if version != 5 || tables != 0 {
		t.Fatal("failed upgrade left partial state")
	}
	_, err = db.Exec("DROP TABLE alarms")
	must(t, err)
	must(t, db.Close())
	s, err := Open(path)
	must(t, err)
	targets, err := s.Targets()
	must(t, err)
	if len(targets) != 1 || targets[0].Name != "lab" {
		t.Fatal("configuration lost on migration")
	}
	must(t, s.db.QueryRow("PRAGMA user_version").Scan(&version))
	if version != schemaVersion {
		t.Fatal("version mismatch")
	}
	_, err = s.db.Exec("PRAGMA user_version=9999")
	must(t, err)
	must(t, s.Close())
	if _, err = Open(path); err == nil {
		t.Fatal("newer schema accepted")
	}
}

func TestOnlineSnapshotDuringWrites(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "metrics.db"))
	must(t, err)
	defer s.Close()
	must(t, s.SetLimit("live", "test", 5, 0))
	var wg sync.WaitGroup
	ctx, stop := context.WithCancel(t.Context())
	defer func() { stop(); wg.Wait() }()
	first := make(chan struct{})
	wg.Go(func() {
		defer close(first)
		if err := s.SetLimit("live", "test", 6, 1); err != nil {
			t.Error(err)
		}
	})
	<-first
	wg.Go(func() {
		for i := int64(2); i < 2000 && ctx.Err() == nil; i++ {
			if err := s.SetLimit("live", "test", 5+int(i%95), i); err != nil {
				t.Error(err)
				return
			}
		}
	})
	dst := filepath.Join(dir, "during.db")
	must(t, s.Backup(t.Context(), dst))
	stop()
	wg.Wait()
	x, err := Open(dst)
	must(t, err)
	defer x.Close()
	var current, recorded int
	must(t, x.db.QueryRow("SELECT threshold FROM limits WHERE port='test'").Scan(&current))
	must(t, x.db.QueryRow("SELECT value FROM audit ORDER BY id DESC LIMIT 1").Scan(&recorded))
	if current != recorded || current < 5 {
		t.Fatal("torn configuration transaction")
	}
}
