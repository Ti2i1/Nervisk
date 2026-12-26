package storage

import (
	"encoding/json"
	"github.com/Ti2i1/SteadyNet/internal/core"
)

func (s *Store) Targets() ([]core.Target, error) {
	rows, err := s.db.Query("SELECT id,config FROM targets ORDER BY rowid")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []core.Target
	for rows.Next() {
		var t core.Target
		var id string
		var config []byte
		if err := rows.Scan(&id, &config); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(config, &t); err != nil {
			return nil, err
		}
		t.ID = id
		if err := t.Validate(); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
func (s *Store) AddTarget(t core.Target, now int64) error {
	config, err := json.Marshal(t)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("INSERT INTO targets(id,config) VALUES(?,?)", t.ID, config); err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO audit(mode,ts,action,subject,value) VALUES('live',?,'add',?,?)", now, t.Name, t.Port); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) DeleteTarget(t core.Target, now int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("DELETE FROM sensor_bins WHERE device=?", t.ID); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM maintenance WHERE device=?", t.ID); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM targets WHERE id=?", t.ID); err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE alarms SET closed=? WHERE mode='live' AND device=? AND closed=0", now, t.ID); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM limits WHERE mode='live' AND instr(port,?)=1", t.ID+":"); err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO audit(mode,ts,action,subject,value) VALUES('live',?,'remove',?,?)", now, t.Name, t.Port); err != nil {
		return err
	}
	return tx.Commit()
}
