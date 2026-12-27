package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"modernc.org/sqlite"
)

// sqliteURI prevents a path from supplying connection parameters.
func sqliteURI(path, query string) (string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path, RawQuery: query}).String(), nil
}

func openReader(path string, immutable bool) (*sql.DB, error) {
	q := "mode=ro&_pragma=trusted_schema(0)&_pragma=busy_timeout(5000)"
	if immutable {
		q += "&immutable=1"
	}
	uri, err := sqliteURI(path, q)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", uri)
	if err == nil {
		db.SetMaxOpenConns(1)
	}
	return db, err
}

func verifySnapshot(ctx context.Context, path string) error {
	db, err := openReader(path, true)
	if err != nil {
		return err
	}
	defer db.Close()
	var version int
	if err = db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version < 6 || version > schemaVersion {
		return fmt.Errorf("unsupported snapshot schema %d", version)
	}
	var verdict string
	if err = db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&verdict); err != nil {
		return err
	}
	if verdict != "ok" {
		return errors.New("snapshot failed integrity check")
	}
	tables := []string{"samples", "targets", "alarms", "audit", "limits", "maintenance", "health", "watch_config", "events", "sensor_bins"}
	if version >= 8 {
		tables = append(tables, "flow_minutes")
	}
	if version >= 7 {
		tables = append(tables, "sample_hours")
	}
	for _, table := range tables {
		var found int
		if err = db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema WHERE type='table' AND name=?", table).Scan(&found); err != nil {
			return err
		}
		if found != 1 {
			return fmt.Errorf("snapshot missing %s", table)
		}
	}
	s := Store{db: db}
	if _, err = s.Targets(); err != nil {
		return errors.New("invalid target configuration in snapshot")
	}
	if _, err = s.WatchConfig(); err != nil {
		return errors.New("invalid watch configuration in snapshot")
	}
	return nil
}

// snapshot creates a private file beside its destination and publishes the
// checked result with a hard link. Existing files are never overwritten.
func snapshot(ctx context.Context, dest string, create func(string) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		if err != nil {
			return err
		}
		return os.ErrExist
	}
	f, err := os.CreateTemp(filepath.Dir(dest), ".steadynet-snapshot-*")
	if err != nil {
		return err
	}
	temp := f.Name()
	defer os.Remove(temp)
	if err = f.Close(); err != nil {
		return err
	}
	if err = create(temp); err != nil {
		return err
	}
	if err = verifySnapshot(ctx, temp); err != nil {
		return err
	}
	file, err := os.OpenFile(temp, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	if err = errors.Join(file.Sync(), file.Close(), ctx.Err()); err != nil {
		return err
	}
	return os.Link(temp, dest)
}

// Backup reads a pinned WAL snapshot from a dedicated read connection.
// Normal commits can continue. The caller must bound the lifetime of the
// read transaction because it delays WAL recycling.
func (s *Store) Backup(ctx context.Context, dest string) error {
	if s.owner == nil {
		return errors.New("backup requires a file database")
	}
	if !s.backupMu.TryLock() {
		return errors.New("backup in progress")
	}
	defer s.backupMu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	if err := s.db.PingContext(ctx); err != nil {
		return err
	}
	return snapshot(ctx, dest, func(temp string) error {
		db, err := openReader(s.path, false)
		if err != nil {
			return err
		}
		defer db.Close()
		conn, err := db.Conn(ctx)
		if err != nil {
			return err
		}
		defer conn.Close()
		if _, err = conn.ExecContext(ctx, "BEGIN"); err != nil {
			return err
		}
		defer conn.ExecContext(context.Background(), "ROLLBACK")
		var version int
		if err = conn.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
			return err
		}
		dst, err := sqliteURI(temp, "mode=rw")
		if err != nil {
			return err
		}
		return conn.Raw(func(driver any) (result error) {
			src, ok := driver.(interface {
				NewBackup(string) (*sqlite.Backup, error)
			})
			if !ok {
				return errors.New("online backup unavailable")
			}
			job, err := src.NewBackup(dst)
			if err != nil {
				return err
			}
			defer func() { result = errors.Join(result, job.Finish()) }()
			for ctx.Err() == nil {
				more, err := job.Step(128)
				if err != nil || !more {
					return err
				}
			}
			return ctx.Err()
		})
	})
}

// Restore accepts a standalone trusted snapshot. It never replaces an
// existing directory or starts any collector.
func Restore(ctx context.Context, source, dir string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	src, err := os.Open(source)
	if err != nil {
		return err
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() < 512 {
		return errors.New("invalid snapshot file")
	}
	if _, err = os.Lstat(source + "-wal"); !os.IsNotExist(err) {
		return errors.New("restore requires a standalone backup without a WAL")
	}
	if err = os.Mkdir(dir, 0700); err != nil {
		return err
	}
	err = snapshot(ctx, filepath.Join(dir, "metrics.db"), func(temp string) error {
		f, err := os.OpenFile(temp, os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		n, err := io.CopyN(f, src, info.Size())
		if err = errors.Join(err, f.Close(), ctx.Err()); err != nil {
			return err
		}
		if n != info.Size() {
			return io.ErrUnexpectedEOF
		}
		return nil
	})
	if err != nil {
		// Remove only the new directory, and only if empty.
		_ = os.Remove(dir)
	}
	return err
}
