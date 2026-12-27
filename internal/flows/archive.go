package flows

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/netip"
	"slices"
	"time"
)

// Archive separates protocol decoding from persistence. The writer replaces
// a whole arrival minute, so a retry never adds the same observation twice.
type Archive interface {
	SaveFlowMinute(context.Context, int64, []byte, []byte) error
	ReadFlowMinutes(context.Context, int64, int64, bool, func(int64, []byte, []byte) error) error
}

type total struct {
	Volume
	Discarded uint64 `json:"discarded"`
}
type entry struct {
	Source      netip.Addr `json:"s"`
	Destination netip.Addr `json:"d"`
	Exporter    netip.Addr `json:"e"`
	Format      string     `json:"f"`
	Protocol    uint8      `json:"p"`
	Port        uint16     `json:"n"`
	Volume
}

var errArchive = errors.New("invalid flow archive minute")

func (b bucket) summary() map[netip.Addr]total {
	m := make(map[netip.Addr]total, len(b.discarded))
	for a, d := range b.discarded {
		m[a] = total{Discarded: d}
	}
	for k, v := range b.rows {
		t := m[k.exporter]
		t.add(v)
		m[k.exporter] = t
	}
	return m
}

func (b bucket) encode() ([]byte, []byte, error) {
	// Addresses are retained only in short-lived ranking detail. Historical
	// volumes are per exporter. No captured datagram is stored.
	rows := make([]entry, 0, len(b.rows))
	for k, v := range b.rows {
		rows = append(rows, entry{k.src, k.dst, k.exporter, k.format, k.protocol, k.port, v})
	}
	summary, err := json.Marshal(b.summary())
	if err != nil {
		return nil, nil, err
	}
	detail, err := json.Marshal(rows)
	return summary, detail, err
}

func totals(data []byte) (map[netip.Addr]total, error) {
	var m map[netip.Addr]total
	if len(data) > 512<<10 || json.Unmarshal(data, &m) != nil || len(m) == 0 || len(m) > maxKeys+64 {
		return nil, errArchive
	}
	for a := range m {
		if !a.IsValid() || a.Zone() != "" {
			return nil, errArchive
		}
	}
	return m, nil
}

func decodeMinute(minute int64, summary, detail []byte) (bucket, error) {
	var b bucket
	m, err := totals(summary)
	if err != nil {
		return b, err
	}
	var rows []entry
	if minute < 0 || len(detail) > 1<<20 || json.Unmarshal(detail, &rows) != nil || len(rows) > maxKeys {
		return b, errArchive
	}
	b = bucket{minute: minute, rows: make(map[key]Volume, len(rows)), discarded: make(map[netip.Addr]uint64)}
	for _, row := range rows {
		switch row.Format {
		case "sFlow v5", "NetFlow v5", "NetFlow v9", "IPFIX":
		default:
			return bucket{}, errArchive
		}
		if !row.Source.IsValid() || row.Source.BitLen() != row.Destination.BitLen() || row.Source.Zone() != "" || row.Destination.Zone() != "" || !row.Exporter.IsValid() || row.Volume.Records == 0 {
			return bucket{}, errArchive
		}
		k := key{endpoints{row.Source, row.Destination, row.Protocol, row.Port}, row.Exporter, row.Format}
		if _, ok := b.rows[k]; ok {
			return bucket{}, errArchive
		}
		b.rows[k] = row.Volume
	}
	for a, t := range m {
		if t.Discarded != 0 {
			b.discarded[a] = t.Discarded
		}
	}
	if !maps.Equal(m, b.summary()) {
		return bucket{}, errArchive
	}
	return b, nil
}

// Restore runs before the UDP listener is started. Only the current hour
// enters the hot ring, regardless of the database retention setting.
func (c *Collector) Restore(ctx context.Context, store Archive, now time.Time) error {
	minute := now.Unix() / 60
	var ring [history]bucket
	senders := map[string]bool{}
	err := store.ReadFlowMinutes(ctx, max(0, minute-history+1), minute, true, func(at int64, summary, detail []byte) error {
		b, err := decodeMinute(at, summary, detail)
		if err != nil {
			return err
		}
		ring[at%history] = b
		for k := range b.rows {
			if len(senders) < 64 {
				senders[k.exporter.String()] = true
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ring = ring
	c.exporters = slices.Sorted(maps.Keys(senders))
	return nil
}

// Flush copies one changed bucket under the read lock, then releases it
// before encoding and writing. New arrivals remain dirty for the next pass.
func (c *Collector) Flush(ctx context.Context, store Archive) error {
	c.flushMu.Lock()
	defer c.flushMu.Unlock()
	for i := range c.ring {
		c.mu.RLock()
		b := c.ring[i]
		if b.generation == b.saved {
			c.mu.RUnlock()
			continue
		}
		b.rows = maps.Clone(b.rows)
		b.discarded = maps.Clone(b.discarded)
		c.mu.RUnlock()
		summary, detail, err := b.encode()
		if err == nil {
			err = store.SaveFlowMinute(ctx, b.minute, summary, detail)
		}
		if err != nil {
			c.flushErrors.Add(1)
			return err
		}
		c.mu.Lock()
		if c.ring[i].minute == b.minute {
			c.ring[i].saved = b.generation
		}
		c.mu.Unlock()
	}
	return nil
}

func (c *Collector) ArchiveStats() (failures, unsaved uint64) {
	return c.flushErrors.Load(), c.unsaved.Load()
}

// History reads durable volume totals, with at most 1440 requested minutes
// per call. Older endpoint addresses are not needed to answer the query.
func History(ctx context.Context, store Archive, first, last int64, exporter string) ([]Point, error) {
	if first < 0 || last < first || last-first >= 1440 || last > 1<<55 {
		return nil, errArchive
	}
	filter, err := netip.ParseAddr(exporter)
	if exporter != "" && (err != nil || filter.Zone() != "") {
		return nil, errArchive
	}
	points := make([]Point, 0, last-first+1)
	err = store.ReadFlowMinutes(ctx, first, last, false, func(at int64, summary, _ []byte) error {
		m, err := totals(summary)
		if err != nil {
			return err
		}
		p := Point{Time: at * 60}
		for a, t := range m {
			if exporter == "" || filter == a {
				p.add(t.Volume)
				p.Discarded += t.Discarded
			}
		}
		if p.Records > 0 || p.Discarded > 0 {
			points = append(points, p)
		}
		return nil
	})
	return points, err
}
