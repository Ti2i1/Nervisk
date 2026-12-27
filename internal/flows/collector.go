package flows

import (
	"cmp"
	"context"
	"fmt"
	"math/bits"
	"net/netip"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/ingest"
)

const (
	maxKeys = 2048 // distinct exporter/address/protocol/port combinations per minute
	history = 60
	ranking = 10
)

type Volume struct {
	Bytes    uint64 `json:"bytes"`
	Packets  uint64 `json:"packets"`
	Records  uint64 `json:"records"`
	Sampled  bool   `json:"sampled"`
	Overflow bool   `json:"overflow"`
}

func (v *Volume) add(in Volume) {
	var a, b, c uint64
	v.Bytes, a = bits.Add64(v.Bytes, in.Bytes, 0)
	v.Packets, b = bits.Add64(v.Packets, in.Packets, 0)
	v.Records, c = bits.Add64(v.Records, in.Records, 0)
	if a != 0 {
		v.Bytes = ^uint64(0)
	}
	if b != 0 {
		v.Packets = ^uint64(0)
	}
	if c != 0 {
		v.Records = ^uint64(0)
	}
	v.Sampled = v.Sampled || in.Sampled
	v.Overflow = v.Overflow || in.Overflow || a+b+c > 0
}

type Row struct {
	Name string `json:"name"`
	Volume
}
type Point struct {
	Discarded uint64 `json:"discarded,omitempty"`
	Time      int64  `json:"time"`
	Volume
}
type Report struct {
	Enabled      bool     `json:"enabled"`
	Bind         string   `json:"bind"`
	Exporters    []string `json:"exporters"`
	Dropped      uint64   `json:"dropped"`   // discarded or partially decoded datagrams, receiver lifetime
	Discarded    uint64   `json:"discarded"` // excess records, selected window
	Start        int64    `json:"start"`
	End          int64    `json:"end"`
	Total        Volume   `json:"total"`
	Series       []Point  `json:"series"`
	Sources      []Row    `json:"sources"`
	Destinations []Row    `json:"destinations"`
	Protocols    []Row    `json:"protocols"`
	Ports        []Row    `json:"ports"`
	Formats      []Row    `json:"formats"`
}
type key struct {
	endpoints
	exporter netip.Addr
	format   string
}
type bucket struct {
	generation, saved uint64
	minute            int64
	rows              map[key]Volume
	discarded         map[netip.Addr]uint64
}

type Collector struct {
	flushMu              sync.Mutex
	flushErrors, unsaved atomic.Uint64
	mu                   sync.RWMutex
	decoder              decoder // accessed only on the single receive loop
	enabled              bool
	bind                 string
	exporters            []string
	dropped              atomic.Uint64
	ring                 [history]bucket
}

func (c *Collector) Dropped() uint64 { return c.dropped.Load() }

func (c *Collector) Serve(ctx context.Context, listener *ingest.Listener) error {
	c.mu.Lock()
	c.bind, c.exporters, c.enabled = listener.Address(), listener.Sources(), true
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.enabled = false
		c.mu.Unlock()
	}()
	done := make(chan struct{})
	defer close(done)
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case now := <-ticker.C:
				c.expire(now.Unix() / 60)
			}
		}
	}()
	return listener.Serve(ctx, maxDatagram, 2000, c.receive, func() { c.dropped.Add(1) })
}
func (c *Collector) expire(minute int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.ring {
		if c.ring[i].minute <= minute-history || c.ring[i].minute > minute {
			if c.ring[i].generation != c.ring[i].saved {
				c.unsaved.Add(1)
			}
			c.ring[i] = bucket{}
		}
	}
}
func (c *Collector) receive(sender netip.AddrPort, data []byte, now time.Time) {
	format, records, err := c.decoder.decode(sender, data, now)
	if err != nil {
		c.dropped.Add(1)
	}
	if len(records) > 0 {
		c.record(sender.Addr().Unmap(), format, records, now.Unix()/60)
	}
}
func (c *Collector) record(exporter netip.Addr, format string, records []record, minute int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	b := &c.ring[minute%history]
	if b.minute != minute || b.rows == nil {
		if b.generation != b.saved {
			c.unsaved.Add(1)
		}
		*b = bucket{minute: minute, rows: make(map[key]Volume), discarded: make(map[netip.Addr]uint64)}
	}
	b.generation++
	for _, r := range records {
		k := key{r.endpoints, exporter, format}
		v, ok := b.rows[k]
		if !ok && len(b.rows) >= maxKeys {
			b.discarded[exporter]++
			continue
		}
		v.add(Volume{Bytes: r.bytes, Packets: r.packets, Records: 1, Sampled: r.sampled})
		b.rows[k] = v
	}
}

type summary[K comparable] map[K]Volume

func (s summary[K]) accumulate(k K, in Volume) {
	v := s[k]
	v.add(in)
	s[k] = v
}

func (s summary[K]) top(label func(K) string) []Row {
	// Only sort the small visible ranking. In particular do not stringify every
	// address in a high-cardinality window just to discard almost all of them.
	best := make([]Row, 0, ranking+1)
	for k, v := range s {
		if len(best) == ranking && best[ranking-1].Bytes > v.Bytes {
			continue
		}
		row := Row{label(k), v}
		idx, _ := slices.BinarySearchFunc(best, row, func(a, b Row) int {
			if n := cmp.Compare(b.Bytes, a.Bytes); n != 0 {
				return n
			}
			return cmp.Compare(a.Name, b.Name)
		})
		best = slices.Insert(best, idx, row)
		if len(best) > ranking {
			best = best[:ranking]
		}
	}
	return best
}
func protocol(n uint8) string {
	switch n {
	case 0:
		return "Unknown"
	case 1:
		return "ICMP"
	case 6:
		return "TCP"
	case 17:
		return "UDP"
	case 41:
		return "IPv6"
	case 47:
		return "GRE"
	case 50:
		return "ESP"
	case 51:
		return "AH"
	case 58:
		return "ICMPv6"
	case 89:
		return "OSPF"
	case 132:
		return "SCTP"
	}
	return "IP " + strconv.Itoa(int(n))
}

type portKey struct {
	proto uint8
	port  uint16
}

// Snapshot reports arrival-minute buckets, inclusive of the current minute.
// Minute aggregates survive restarts. Raw datagrams are never retained.
func (c *Collector) Snapshot(now time.Time, minutes int, exporter string) (Report, bool) {
	if minutes != 5 && minutes != 15 && minutes != 60 {
		return Report{}, false
	}
	filter, err := netip.ParseAddr(exporter)
	c.mu.RLock()
	if exporter != "" && (err != nil || !slices.Contains(c.exporters, exporter)) {
		c.mu.RUnlock()
		return Report{}, false
	}
	out := Report{Enabled: c.enabled, Bind: c.bind, Exporters: append([]string{}, c.exporters...), Dropped: c.dropped.Load(), End: now.Unix(), Series: make([]Point, minutes)}
	c.mu.RUnlock()
	out.Start = (out.End/60 - int64(minutes) + 1) * 60
	src, dst := make(summary[netip.Addr]), make(summary[netip.Addr])
	protocols, ports, formats := make(summary[uint8]), make(summary[portKey]), make(summary[string])
	for i := range out.Series {
		p := &out.Series[i]
		p.Time = out.Start + int64(i)*60
		minute := p.Time / 60
		if minute < 0 {
			continue
		}
		c.mu.RLock()
		b := &c.ring[minute%history]
		if b.minute == minute {
			for a, n := range b.discarded {
				if exporter == "" || a == filter {
					out.Discarded += n
				}
			}
			for k, v := range b.rows {
				if exporter != "" && k.exporter != filter {
					continue
				}
				p.Volume.add(v)
				src.accumulate(k.src, v)
				dst.accumulate(k.dst, v)
				protocols.accumulate(k.protocol, v)
				formats.accumulate(k.format, v)
				if k.port != 0 && (k.protocol == 6 || k.protocol == 17 || k.protocol == 132) {
					ports.accumulate(portKey{k.protocol, k.port}, v)
				}
			}
		}
		c.mu.RUnlock()
		out.Total.add(p.Volume)
	}
	out.Sources = src.top(netip.Addr.String)
	out.Destinations = dst.top(netip.Addr.String)
	out.Protocols = protocols.top(protocol)
	out.Formats = formats.top(func(s string) string { return s })
	out.Ports = ports.top(func(k portKey) string { return fmt.Sprintf("%s / %d", protocol(k.proto), k.port) })
	return out, true
}
