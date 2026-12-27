// Package storage keeps local telemetry and the alarm lifecycle in SQLite.
package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/Ti2i1/SteadyNet/internal/core"
	_ "modernc.org/sqlite"
)

type Store struct {
	budget    Budget
	readers   *sql.DB
	space     atomic.Pointer[Space]
	db        *sql.DB
	path      string
	owner     *os.File
	backupMu  sync.Mutex
	closeOnce sync.Once
	closeErr  error
}

var (
	ErrNotFound = errors.New("Record not found")
	ErrInUse    = errors.New("another SteadyNet process owns this database, connect to that service instead")
)

func Open(path string) (*Store, error) {
	return OpenWithBudget(path, DefaultBudget())
}

func OpenWithBudget(path string, b Budget) (*Store, error) {
	if err := b.Validate(); err != nil {
		return nil, err
	}
	s := &Store{path: path, budget: b}
	if path != ":memory:" {
		if strings.ContainsAny(path, "?\x00") || strings.HasPrefix(path, "file:") {
			return nil, errors.New("expected a local database path")
		}
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return nil, err
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			return nil, err
		}
		if err = claim(f); err != nil {
			f.Close()
			return nil, err
		}
		s.owner = f
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		s.Close()
		return nil, err
	}
	s.db = db
	db.SetMaxOpenConns(1)
	if err = migrate(db, b.CacheMiB); err != nil {
		s.Close()
		return nil, err
	}
	if s.owner != nil {
		uri, err := sqliteURI(path, fmt.Sprintf("mode=ro&_pragma=query_only(1)&_pragma=trusted_schema(0)&_pragma=busy_timeout(5000)&_pragma=cache_size(-%d)", max(512, b.CacheMiB*256)))
		if err == nil {
			s.readers, err = sql.Open("sqlite", uri)
		}
		if err == nil {
			s.readers.SetMaxOpenConns(2)
			err = s.readers.Ping()
		}
		if err != nil {
			s.Close()
			return nil, err
		}
		_ = s.CheckSpace()
	}
	return s, nil
}

func (s *Store) Close() error {
	s.closeOnce.Do(func() {
		s.backupMu.Lock()
		defer s.backupMu.Unlock()
		if s.readers != nil {
			s.closeErr = s.readers.Close()
		}
		if s.db != nil {
			s.closeErr = errors.Join(s.closeErr, s.db.Close())
		}
		if s.owner != nil {
			s.closeErr = errors.Join(s.closeErr, s.owner.Close())
		}
	})
	return s.closeErr
}

const schemaVersion = 8

// Versions 0 through 5 share the original idempotent upgrade to version 6.
// Later versions each carry their own ordered DDL. Keep schema and version
// in the same transaction so interrupted upgrades can be safely retried.
var migrations = [...]struct {
	version int
	sql     string
}{
	{6, ` CREATE TABLE IF NOT EXISTS samples (
   port TEXT NOT NULL, ts INTEGER NOT NULL, rx REAL, tx REAL,
   PRIMARY KEY(port,ts)
 ) WITHOUT ROWID;
 CREATE INDEX IF NOT EXISTS samples_time ON samples(ts);
 CREATE TABLE IF NOT EXISTS limits (
   mode TEXT NOT NULL, port TEXT NOT NULL, threshold INTEGER NOT NULL CHECK(threshold BETWEEN 5 AND 100),
   PRIMARY KEY(mode,port)
 ) WITHOUT ROWID;
 CREATE TABLE IF NOT EXISTS alarms (
   id INTEGER PRIMARY KEY AUTOINCREMENT, mode TEXT NOT NULL, device TEXT NOT NULL,
   port TEXT NOT NULL, rule TEXT NOT NULL, severity TEXT NOT NULL,
   message TEXT NOT NULL, opened INTEGER NOT NULL, acked INTEGER NOT NULL DEFAULT 0, closed INTEGER NOT NULL DEFAULT 0
 );
 CREATE UNIQUE INDEX IF NOT EXISTS incident ON alarms(mode,device,port,rule) WHERE closed=0;
 CREATE INDEX IF NOT EXISTS alarm_history ON alarms(mode,opened DESC);
 CREATE TABLE IF NOT EXISTS audit (
   id INTEGER PRIMARY KEY AUTOINCREMENT, mode TEXT NOT NULL, ts INTEGER NOT NULL, action TEXT NOT NULL,
   subject TEXT NOT NULL, value INTEGER NOT NULL
 );
 CREATE TABLE IF NOT EXISTS targets (id TEXT PRIMARY KEY, config BLOB NOT NULL);
 CREATE TABLE IF NOT EXISTS maintenance (mode TEXT NOT NULL,device TEXT NOT NULL,start INTEGER NOT NULL,finish INTEGER NOT NULL,PRIMARY KEY(mode,device)) WITHOUT ROWID;
 CREATE TABLE IF NOT EXISTS health (device TEXT NOT NULL,hour INTEGER NOT NULL, up INTEGER NOT NULL,down INTEGER NOT NULL,
 unknown INTEGER NOT NULL,maintenance INTEGER NOT NULL,timed INTEGER NOT NULL,ms REAL NOT NULL,sent INTEGER NOT NULL,received INTEGER NOT NULL,PRIMARY KEY(device,hour)) WITHOUT ROWID;
 CREATE INDEX IF NOT EXISTS health_hour ON health(hour);
 CREATE TABLE IF NOT EXISTS events (
 id INTEGER PRIMARY KEY,ts INTEGER NOT NULL, minute INTEGER NOT NULL,
 source TEXT NOT NULL,kind TEXT NOT NULL CHECK(kind IN ('syslog','trap')),
 severity INTEGER NOT NULL CHECK(severity BETWEEN 0 AND 7),
 topic TEXT NOT NULL,message TEXT NOT NULL,repeats INTEGER NOT NULL,
 UNIQUE(minute,source,kind,severity,topic,message)
 );
 CREATE INDEX IF NOT EXISTS events_time ON events(ts,id);
 CREATE TABLE IF NOT EXISTS sensor_bins (
 device TEXT NOT NULL,sensor TEXT NOT NULL,unit TEXT NOT NULL,bucket INTEGER NOT NULL,
 n INTEGER NOT NULL,total REAL NOT NULL,low REAL NOT NULL,high REAL NOT NULL,
 PRIMARY KEY (device,sensor,unit,bucket)
 ) WITHOUT ROWID;
 CREATE INDEX IF NOT EXISTS sensor_time ON sensor_bins(bucket);
 CREATE TABLE IF NOT EXISTS watch_config (
   id INTEGER PRIMARY KEY CHECK(id=1), network TEXT NOT NULL,
   interval INTEGER NOT NULL CHECK(interval IN (60,300,900)),
   internet INTEGER NOT NULL CHECK(internet IN (0,1))
 );
`},
	{7, `CREATE TABLE sample_hours (
 port TEXT NOT NULL, hour INTEGER NOT NULL, first_ts INTEGER NOT NULL, last_ts INTEGER NOT NULL,
 n INTEGER NOT NULL, rx REAL NOT NULL, tx REAL NOT NULL, PRIMARY KEY(port,hour)
 ) WITHOUT ROWID;
 CREATE INDEX sample_hours_time ON sample_hours(hour);
 CREATE INDEX closed_alarms_time ON alarms(closed) WHERE closed>0;`},
	{8, `CREATE TABLE flow_minutes(
 minute INTEGER PRIMARY KEY CHECK(minute>=0),
 summary BLOB NOT NULL CHECK(length(summary) BETWEEN 1 AND 524288),
 detail BLOB CHECK(detail IS NULL OR length(detail) BETWEEN 1 AND 1048576));
 CREATE INDEX flow_detail_time ON flow_minutes(minute) WHERE detail IS NOT NULL;`},
}

func migrate(db *sql.DB, cacheMiB int) error {
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version < 0 || version > schemaVersion {
		return fmt.Errorf("unsupported schema version %d", version)
	}
	if _, err := db.Exec(fmt.Sprintf(`PRAGMA busy_timeout=5000; PRAGMA journal_mode=WAL;
 PRAGMA synchronous=FULL; PRAGMA cache_size=-%d; PRAGMA foreign_keys=ON;
 PRAGMA trusted_schema=OFF;`, cacheMiB*1024)); err != nil {
		return err
	}
	if version == schemaVersion {
		return nil
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, m := range migrations {
		if m.version <= version {
			continue
		}
		if _, err = tx.Exec(m.sql); err != nil {
			return fmt.Errorf("upgrade to schema %d: %w", m.version, err)
		}
		if _, err = tx.Exec(fmt.Sprintf("PRAGMA user_version=%d", m.version)); err != nil {
			return err
		}
		version = m.version
	}
	if version != schemaVersion {
		return errors.New("missing database migration")
	}
	return tx.Commit()
}

func (s *Store) Limits(mode string) (map[string]int, error) {
	out := make(map[string]int)
	rows, err := s.db.Query("SELECT port,threshold FROM limits WHERE mode=?", mode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var port string
		var value int
		if err := rows.Scan(&port, &value); err != nil {
			return nil, err
		}
		out[port] = value
	}
	return out, rows.Err()
}
func (s *Store) SetLimit(mode, port string, value int, now int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("INSERT INTO limits VALUES(?,?,?) ON CONFLICT(mode,port) DO UPDATE SET threshold=excluded.threshold", mode, port, value); err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO audit(mode,ts,action,subject,value) VALUES(?,?,'threshold',?,?)", mode, now, port, value); err != nil {
		return err
	}
	return tx.Commit()
}

// Write atomically commits a batch of observations and its alarm transitions.
// Only real readings enter samples. Historical simulation is generated on demand.
func (s *Store) Write(mode string, devices []core.Device, changes []core.Decision, now int64) error {
	if mode == core.Live && len(devices) > 0 && s.Space().Low {
		return ErrLowSpace
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if mode == core.Live {
		stmt, err := tx.Prepare("INSERT OR REPLACE INTO samples VALUES(?,?,?,?)")
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, d := range devices {
			if d.ID != "" {
				if err = writeSensors(tx, d, now); err != nil {
					return err
				}
				if err = rollup(tx, d, now); err != nil {
					return err
				}
			}
			for _, p := range d.Ports {
				var rx, tt any
				if p.Valid {
					rx, tt = p.RX, p.TX
				}
				if _, err = stmt.Exec(p.ID, p.Time, rx, tt); err != nil {
					return err
				}
			}
		}
	}
	for _, c := range changes {
		if c.Breach {
			_, err = tx.Exec(`INSERT INTO alarms(mode,device,port,rule,severity,message,opened)
    VALUES(?,?,?,?,?,?,?) ON CONFLICT(mode,device,port,rule) WHERE closed=0 DO NOTHING`, mode, c.Device, c.Port, c.Rule, c.Severity, c.Message, now)
		} else if c.Clear {
			_, err = tx.Exec("UPDATE alarms SET closed=? WHERE mode=? AND device=? AND port=? AND rule=? AND closed=0", now, mode, c.Device, c.Port, c.Rule)
		}
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Prune applies explicit cutoffs without keeping an hourly archive.
func (s *Store) Prune(before, alarmBefore int64) error {
	return s.prune(context.Background(), cutoffs{before, before, before, before, alarmBefore, alarmBefore})
}

func (s *Store) History(ctx context.Context, port string, start, end, step int64) ([]core.Point, error) {
	if step < 1 || start >= end {
		return nil, errors.New("invalid time range")
	}
	rows, err := s.reader().QueryContext(ctx, `WITH data(ts,n,rx,tx,archived) AS (
 SELECT ts,rx IS NOT NULL,rx,tx,0 FROM samples WHERE port=? AND ts>=? AND ts<=?
 UNION ALL
 SELECT last_ts,n,rx,tx,1 FROM sample_hours WHERE port=? AND hour>=? AND hour<=? AND first_ts>=? AND last_ts<=?
 )
 SELECT max(ts),sum(rx)/nullif(sum(n),0),sum(tx)/nullif(sum(n),0),max(archived),sum(n)
 FROM data GROUP BY (ts-?)/? ORDER BY max(ts)`, port, start, end, port, start-start%3600, end, start, end, start, step)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []core.Point{}
	for rows.Next() {
		var p core.Point
		var rx, tx sql.NullFloat64
		if err = rows.Scan(&p.Time, &rx, &tx, &p.Aggregated, &p.Observations); err != nil {
			return nil, err
		}
		p.RX, p.TX, p.Valid = rx.Float64, tx.Float64, rx.Valid && tx.Valid
		out = append(out, p)
	}
	return out, rows.Err()
}
func (s *Store) Alarms(mode string) ([]core.Alarm, error) {
	rows, err := s.db.Query(`SELECT id,device,port,rule,severity,message,opened,acked,closed FROM alarms
 WHERE mode=? AND (closed=0 OR id IN (SELECT id FROM alarms WHERE mode=? AND closed>0 ORDER BY closed DESC LIMIT 200))
 ORDER BY (closed=0) DESC, (acked=0) DESC, (severity='critical') DESC, opened DESC,id DESC`, mode, mode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []core.Alarm{}
	for rows.Next() {
		var a core.Alarm
		if err = rows.Scan(&a.ID, &a.Device, &a.Port, &a.Rule, &a.Severity, &a.Message, &a.Opened, &a.Acked, &a.Closed); err != nil {
			return nil, err
		}
		a.Message = alarmMessage(a)
		out = append(out, a)
	}
	return out, rows.Err()
}

// Keep the original incident and threshold, including any device-provided name.
func alarmMessage(a core.Alarm) string {
	if a.Rule == "availability" && a.Message == "Gerät oder Dienst nicht erreichbar" {
		return "Device or service unreachable"
	}
	separator := " · "
	i := strings.LastIndex(a.Message, separator)
	if i < 0 {
		return a.Message
	}
	name, text := a.Message[:i+len(separator)], a.Message[i+len(separator):]
	switch {
	case a.Rule == "link" && text == "Verbindung ausgefallen":
		return name + "Link down"
	case a.Rule == "usage" && strings.HasPrefix(text, "Auslastung über "):
		return name + "Utilization reached " + strings.TrimSuffix(strings.TrimPrefix(text, "Auslastung über "), " %") + "%"
	case strings.HasPrefix(a.Rule, "sensor:") && text == "Hardwarefehler":
		return name + "Hardware failure"
	case strings.HasPrefix(a.Rule, "sensor:") && text == "Hardwarewarnung":
		return name + "Hardware warning"
	default:
		return a.Message
	}
}

func (s *Store) Ack(mode string, id, now int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec("UPDATE alarms SET acked=? WHERE id=? AND mode=? AND closed=0 AND acked=0", now, id, mode)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	if _, err = tx.Exec("INSERT INTO audit(mode,ts,action,subject,value) VALUES(?,?,'ack','alarm',?)", mode, now, id); err != nil {
		return err
	}
	return tx.Commit()
}

type AuditEntry struct {
	Time    int64  `json:"time"`
	Action  string `json:"action"`
	Subject string `json:"subject"`
	Value   int64  `json:"value"`
}

func (s *Store) Audit(mode string) ([]AuditEntry, error) {
	rows, err := s.db.Query("SELECT ts,action,subject,value FROM audit WHERE mode=? ORDER BY id DESC LIMIT 100", mode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditEntry{}
	for rows.Next() {
		var e AuditEntry
		if err = rows.Scan(&e.Time, &e.Action, &e.Subject, &e.Value); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
