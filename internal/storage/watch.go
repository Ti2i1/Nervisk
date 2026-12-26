package storage

import (
	"database/sql"
	"errors"

	"github.com/Ti2i1/SteadyNet/internal/core"
)

func (s *Store) WatchConfig() (core.WatchConfig, error) {
	var c core.WatchConfig
	err := s.db.QueryRow("SELECT network, interval, internet FROM watch_config WHERE id=1").Scan(&c.Network, &c.Interval, &c.Internet)
	if errors.Is(err, sql.ErrNoRows) {
		return core.WatchConfig{Interval: 300}, nil
	}
	return c, err
}

func (s *Store) SaveWatchConfig(c core.WatchConfig, now int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.Exec(`INSERT INTO watch_config(id,network,interval,internet) VALUES(1,?,?,?)
 ON CONFLICT(id) DO UPDATE SET network=excluded.network,interval=excluded.interval,internet=excluded.internet`,
		c.Network, c.Interval, c.Internet)
	if err != nil {
		return err
	}
	subject := "Off"
	switch {
	case c.Network != "" && c.Internet:
		subject = "LAN and Internet"
	case c.Network != "":
		subject = "LAN"
	case c.Internet:
		subject = "Internet"
	}
	if _, err := tx.Exec("INSERT INTO audit(mode,ts,action,subject,value) VALUES('live',?,'watch',?,?)", now, subject, c.Interval); err != nil {
		return err
	}
	return tx.Commit()
}
