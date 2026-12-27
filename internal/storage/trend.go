package storage

import (
	"context"
	"database/sql"
	"math"

	"github.com/Ti2i1/SteadyNet/internal/core"
)

func writeSensors(tx *sql.Tx, d core.Device, ts int64) error {
	if len(d.Sensors) == 0 {
		return nil
	}
	stmt, err := tx.Prepare(`INSERT INTO sensor_bins(device,sensor,unit,bucket,n,total,low,high)
 VALUES (?,?,?,?,1,?,?,?)
 ON CONFLICT(device,sensor,unit,bucket) DO UPDATE SET n=n+1,total=total+excluded.total,
 low=min(low,excluded.low),high=max(high,excluded.high)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	bucket := ts - ts%core.SensorInterval
	for _, s := range d.Sensors {
		if s.Value == nil || s.Status == "unknown" || s.Status == "disabled" || math.IsNaN(*s.Value) || math.IsInf(*s.Value, 0) {
			continue
		}
		v := *s.Value
		if _, err := stmt.Exec(d.ID, s.ID, s.Unit, bucket, v, v, v); err != nil {
			return err
		}
	}
	return nil
}

// Reaggregate sums and sample counts so bins with gaps are not overweighted.
func (s *Store) SensorHistory(ctx context.Context, id, metric, unit string, out *core.Trend) error {
	// Older releases used localized unit names as part of the bin key.
	previousUnit := unit
	switch unit {
	case "rpm":
		previousUnit = "U/min"
	case "% RH":
		previousUnit = "% rF"
	}
	rows, err := s.reader().QueryContext(ctx, `SELECT bucket / ? * ?,min(low),max(high),sum(total)/sum(n),sum(n)
 FROM sensor_bins WHERE device=? AND sensor=? AND unit IN (?,?) AND bucket BETWEEN ? AND ?
 GROUP BY 1 ORDER BY 1`, out.Step, out.Step, id, metric, unit, previousUnit, out.Start, out.End)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var p core.TrendPoint
		if err := rows.Scan(&p.Time, &p.Low, &p.High, &p.Mean, &p.Samples); err != nil {
			return err
		}
		out.Points = append(out.Points, p)
	}
	return rows.Err()
}
