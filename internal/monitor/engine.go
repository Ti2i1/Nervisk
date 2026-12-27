// Package monitor serializes measurement commits while keeping collection
// independent of desktop clients. Published state is never mutated in place.
package monitor

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/collector"
	"github.com/Ti2i1/SteadyNet/internal/core"
	"github.com/Ti2i1/SteadyNet/internal/events"
	"github.com/Ti2i1/SteadyNet/internal/flows"
	"github.com/Ti2i1/SteadyNet/internal/storage"
	"github.com/Ti2i1/SteadyNet/internal/watch"
)

const Interval = 5 * time.Second
const Day = 86400
const Retention = 7 * Day

var ErrInvalid = errors.New("Invalid input")

type key struct{ device, port, rule string }
type network struct {
	state     core.State
	positions map[string]int
	limits    map[string]int
	active    map[key]bool
	links     map[string][]core.Link
	last      map[string]core.Counter
}
type Engine struct {
	flowRestoreErr error
	flushFailed    atomic.Bool
	started        time.Time
	lastSample     atomic.Int64
	internalErrors atomic.Uint64
	Watch          *watch.Monitor
	Syslog, Traps  events.Receiver
	FlowCollector  flows.Collector
	mu             sync.RWMutex
	store          *storage.Store
	networks       map[string]*network
}

func New(store *storage.Store) (*Engine, error) {
	config, err := store.WatchConfig()
	if err != nil {
		return nil, err
	}
	e := &Engine{started: time.Now(), store: store, networks: map[string]*network{}, Watch: watch.New(config)}
	restore, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err = e.FlowCollector.Restore(restore, store, e.started); err != nil {
		e.flowRestoreErr = err
		e.internalErrors.Add(1)
	}
	for _, mode := range []string{core.Live, core.Demo} {
		limits, err := store.Limits(mode)
		if err != nil {
			return nil, err
		}
		alarms, err := store.Alarms(mode)
		if err != nil {
			return nil, err
		}
		n := &network{
			state:     core.State{Mode: mode, Interval: int(Interval / time.Second), Devices: []core.Device{}, Links: []core.Link{}, Alarms: alarms},
			positions: map[string]int{}, limits: limits, active: map[key]bool{}, links: map[string][]core.Link{}, last: map[string]core.Counter{},
		}
		for _, a := range alarms {
			if a.Closed == 0 {
				n.active[key{a.Device, a.Port, a.Rule}] = true
			}
		}
		n.state.Windows, err = store.Windows(mode, time.Now().Unix())
		if err != nil {
			return nil, err
		}
		e.networks[mode] = n
	}
	return e, nil
}

func (e *Engine) Bootstrap(ctx context.Context, now time.Time) error {
	if e.store.Space().Low {
		return nil
	}
	if err := e.store.Maintain(ctx, now.Unix()); err != nil {
		return err
	}
	return e.Tick(ctx, now)
}
func (e *Engine) Tick(ctx context.Context, now time.Time) error {
	r := collector.Local(ctx, now)
	if err := e.Apply(r, now, Interval); err != nil {
		return err
	}
	e.lastSample.Store(now.Unix())
	devices, links := collector.Demo(now)
	e.mu.Lock()
	defer e.mu.Unlock()
	n := e.networks[core.Demo]
	if err := e.publish(n, devices, now.Unix(), true); err != nil {
		return err
	}
	n.state.Links = links
	n.state.Neighbors = demoNeighbors(devices, links)
	return nil
}

// Stage makes an initial placeholder visible without recording a measurement.
func (e *Engine) Stage(r core.Reading, interval time.Duration) error {
	return e.stage([]observation{{r, interval}})
}

type observation struct {
	reading  core.Reading
	interval time.Duration
}

func (e *Engine) stage(batch []observation) error {
	if len(batch) == 0 {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	n := e.networks[core.Live]
	devices := make([]core.Device, len(batch))
	for i, x := range batch {
		d := x.reading.Device
		d.Interval = int(x.interval / time.Second)
		devices[i] = d
	}
	if err := e.publish(n, devices, time.Now().Unix(), false); err != nil {
		return err
	}
	for _, x := range batch {
		n.links[x.reading.Device.ID] = x.reading.Links
	}
	n.rebuildLinks()
	return nil
}

// Apply takes ownership of a collector result. A failed poll can preserve the
// last known inventory, but it can never reuse the previous rate as live data.
func (e *Engine) Apply(r core.Reading, now time.Time, interval time.Duration) error {
	return e.applyBatch([]observation{{r, interval}}, now)
}

// The scheduler provides at most one result per device. Commit the entire
// batch before advancing counter baselines or replacing the live inventory.
func (e *Engine) applyBatch(batch []observation, now time.Time) error {
	if len(batch) == 0 {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	n := e.networks[core.Live]
	devices := make([]core.Device, len(batch))
	previous := make([][]core.Port, len(batch))
	changed := false
	for i, x := range batch {
		r := &batch[i].reading
		var old *core.Device
		if idx, ok := n.positions[r.Device.ID]; ok {
			old = &n.state.Devices[idx]
			previous[i] = old.Ports
		}
		d := n.prepare(r, old, now, x.interval)
		devices[i] = d
		if old == nil || old.Name != d.Name || old.Address != d.Address ||
			!slices.Equal(old.Details, d.Details) || !slices.Equal(n.links[d.ID], r.Links) {
			changed = true
		}
	}
	if err := e.publish(n, devices, now.Unix(), true); err != nil {
		return err
	}
	for i, x := range batch {
		d := devices[i]
		for _, p := range previous[i] {
			delete(n.last, p.ID)
		}
		for _, p := range d.Ports {
			if c, ok := x.reading.Counters[p.ID]; ok && p.Status == "up" {
				n.last[p.ID] = c
			}
		}
		if changed {
			n.links[d.ID] = slices.Clone(x.reading.Links)
		}
	}
	if changed {
		n.rebuildLinks()
	}
	return nil
}

func (n *network) prepare(r *core.Reading, old *core.Device, now time.Time, interval time.Duration) core.Device {
	d := r.Device
	d.Interval = int(interval / time.Second)
	if old != nil && (d.Status == "down" || d.Status == "unknown") {
		if d.LastSeen == 0 || d.Latency == nil {
			d.LastSeen = old.LastSeen
		}
		if len(old.Sensors) > 0 {
			ids := map[string]bool{}
			for _, s := range d.Sensors {
				ids[s.ID] = true
			}
			for _, s := range old.Sensors {
				if !ids[s.ID] {
					s.Status, s.Note, s.Value = "unknown", "No current reading", nil
					d.Sensors = append(d.Sensors, s)
				}
			}
		}
		d.Ports = slices.Clone(old.Ports)
		for i := range d.Ports {
			d.Ports[i].Status = "unknown"
		}
		if len(d.Details) == 0 {
			d.Details = old.Details
		}
		if d.Model == "" {
			d.Model = old.Model
		}
		d.Vendor = old.Vendor
		if d.Kind == "" || d.Kind == "unknown" {
			d.Kind = old.Kind
		}
		r.Links = n.links[d.ID]
	}
	for i := range d.Ports {
		p := &d.Ports[i]
		p.Point = core.Point{Time: now.Unix()}
		if c, ok := r.Counters[p.ID]; ok && p.Status == "up" {
			p.Point = core.Rate(n.last[p.ID], c, p.Speed, interval*3)
		}
	}
	return d
}

func (e *Engine) publish(n *network, devices []core.Device, ts int64, record bool) error {
	changes := []core.Decision{}

	for i := range devices {
		d := &devices[i]
		if d.Ports == nil {
			d.Ports = []core.Port{}
		}
		if d.Details == nil {
			d.Details = []core.Detail{}
		}
		for j := range d.Ports {
			p := &d.Ports[j]
			p.Threshold = core.DefaultThreshold
			if v, ok := n.limits[p.ID]; ok {
				p.Threshold = v
			}
		}
		d.Maintenance = n.inMaintenance(d.ID, ts)
		if !d.Maintenance && d.Failure == "auth" && !n.active[key{d.ID, "", "auth"}] {
			changes = append(changes, core.Decision{Breach: true, Alarm: core.Alarm{Device: d.ID, Rule: "auth", Severity: "warning", Message: "Check credentials or access permissions"}})
		} else if (d.Status == "up" || d.Status == "warning") && n.active[key{d.ID, "", "auth"}] {
			changes = append(changes, core.Decision{Clear: true, Alarm: core.Alarm{Device: d.ID, Rule: "auth"}})
		}
		for _, c := range core.Evaluate(*d) {
			if d.Maintenance && c.Breach {
				continue
			}
			k := key{d.ID, c.Port, c.Rule}
			if c.Breach && !n.active[k] || c.Clear && n.active[k] {
				changes = append(changes, c)
			}
		}
	}
	var samples []core.Device
	if record && n.state.Mode == core.Live {
		samples = devices
	}
	if len(samples) > 0 || len(changes) > 0 {
		if err := e.store.Write(n.state.Mode, samples, changes, ts); err != nil {
			return err
		}
	}
	if len(changes) > 0 {
		alarms, err := e.store.Alarms(n.state.Mode)
		if err != nil {
			return err
		}
		n.state.Alarms = alarms
		for _, c := range changes {
			k := key{c.Device, c.Port, c.Rule}
			if c.Clear {
				delete(n.active, k)
			} else {
				n.active[k] = true
			}
		}
	}
	for _, d := range devices {
		if idx, ok := n.positions[d.ID]; ok {
			n.state.Devices[idx] = d
		} else {
			n.positions[d.ID] = len(n.state.Devices)
			n.state.Devices = append(n.state.Devices, d)
		}
	}
	n.state.Time = max(ts, n.state.Time)
	return nil
}

func (e *Engine) Run(ctx context.Context, report func(error)) {
	ticker := time.NewTicker(Interval)
	defer ticker.Stop()
	flush := time.NewTicker(15 * time.Second)
	defer flush.Stop()
	var prunedMinute int64
	space := time.NewTicker(30 * time.Second)
	defer space.Stop()
	gc := time.NewTicker(time.Hour)
	defer gc.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := e.Tick(ctx, time.Now()); err != nil {
				e.internalErrors.Add(1)
				report(err)
			}
		case at := <-flush.C:
			if ctx.Err() != nil {
				return
			}
			err := e.FlushFlows(ctx)
			minute := at.Unix() / 60
			if err == nil && minute != prunedMinute {
				err = e.store.PruneFlows(ctx, minute)
				if err == nil {
					prunedMinute = minute
				}
			}
			if err != nil && ctx.Err() == nil {
				e.internalErrors.Add(1)
				report(err)
			}
		case <-space.C:
			if err := e.store.CheckSpace(); err != nil {
				e.internalErrors.Add(1)
				report(err)
			}
		case t := <-gc.C:
			if err := e.store.Maintain(ctx, t.Unix()); err != nil {
				e.internalErrors.Add(1)
				report(err)
			}
		}
	}
}

// Reports only need the published inventory. Keep watch data out of their hot path.
func (e *Engine) networkState(mode string) (core.State, error) {
	e.mu.RLock()
	n, ok := e.networks[mode]
	if !ok {
		e.mu.RUnlock()
		return core.State{}, ErrInvalid
	}
	state := n.state
	// Clone the top-level inventory once per read, instead of once for every
	// incoming measurement. Published device slices remain immutable.
	state.Devices = slices.Clone(state.Devices)
	e.mu.RUnlock()
	if mode == core.Live {
		now := time.Now().Unix()
		for i := range state.Devices {
			markStale(&state.Devices[i], now)
		}
	}
	return state, nil
}

func (e *Engine) State(mode string) (core.State, error) {
	state, err := e.networkState(mode)
	if err != nil {
		return core.State{}, err
	}
	if mode == core.Demo {
		state.Watch = watch.Demo(state.Devices, state.Time)
	} else {
		state.Watch = e.Watch.Snapshot()
	}
	return state, nil
}

// RetireSenders resolves stale alarms when a previously provisioned sender
// is removed from the startup configuration. Historical samples remain intact.
func (e *Engine) RetireSenders(configured map[string]bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := e.networks[core.Live]
	var changes []core.Decision
	for _, a := range n.state.Alarms {
		if a.Closed == 0 && strings.HasPrefix(a.Device, "push-") && !configured[a.Device] {
			changes = append(changes, core.Decision{Alarm: a, Clear: true})
		}
	}
	if len(changes) == 0 {
		return nil
	}
	if err := e.store.Write(core.Live, nil, changes, time.Now().Unix()); err != nil {
		return err
	}
	alarms, err := e.store.Alarms(core.Live)
	if err != nil {
		return err
	}
	n.state.Alarms = alarms
	for _, c := range changes {
		delete(n.active, key{c.Device, c.Port, c.Rule})
	}
	return nil
}

func (e *Engine) ConfigureWatch(mode string, config core.WatchConfig) error {
	if mode != core.Live {
		return ErrInvalid
	}
	var storeErr error
	err := e.Watch.Configure(config, func() error {
		storeErr = e.store.SaveWatchConfig(config, time.Now().Unix())
		return storeErr
	})
	if storeErr != nil {
		return storeErr
	}
	if err != nil {
		return fmt.Errorf("%w: %s", ErrInvalid, err)
	}
	return nil
}

func (e *Engine) CheckNow(mode string) error {
	if mode != core.Live {
		return ErrInvalid
	}
	e.Watch.CheckNow()
	return nil
}

func (e *Engine) Audit(mode string) ([]storage.AuditEntry, error) {
	if _, ok := e.networks[mode]; !ok {
		return nil, ErrInvalid
	}
	return e.store.Audit(mode)
}
func (e *Engine) Ack(mode string, id int64) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	n, ok := e.networks[mode]
	if !ok || id <= 0 {
		return ErrInvalid
	}
	if err := e.store.Ack(mode, id, time.Now().Unix()); err != nil {
		return err
	}
	a, err := e.store.Alarms(mode)
	if err != nil {
		return err
	}
	n.state.Alarms = a
	return nil
}
func (e *Engine) SetLimit(mode, port string, value int) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	n, ok := e.networks[mode]
	if !ok || value < 5 || value > 100 {
		return ErrInvalid
	}
	now := time.Now().Unix()
	for _, d := range n.state.Devices {
		for _, p := range d.Ports {
			if p.ID == port {
				if p.Speed == 0 {
					return fmt.Errorf("%w: unknown port speed", ErrInvalid)
				}
				if err := e.store.SetLimit(mode, port, value, now); err != nil {
					return err
				}
				n.limits[port] = value
				d.Ports = slices.Clone(d.Ports)
				return e.publish(n, []core.Device{d}, now, false)
			}
		}
	}
	return storage.ErrNotFound
}

type Series struct {
	Source string       `json:"source"`
	Start  int64        `json:"start"`
	End    int64        `json:"end"`
	Step   int64        `json:"step"`
	Points []core.Point `json:"points"`
}

func (e *Engine) History(ctx context.Context, mode, port string, start, end int64, buckets int) (Series, error) {
	retention := int64(Retention)
	if mode == core.Live {
		retention = int64(e.store.Budget().ArchiveDays) * Day
	}
	if start <= 0 || end <= start || end-start > retention || buckets < 2 || buckets > 10000 {
		return Series{}, ErrInvalid
	}
	state, err := e.networkState(mode)
	if err != nil {
		return Series{}, err
	}
	if end > state.Time+60 {
		return Series{}, ErrInvalid
	}
	var target core.Port
	interval := state.Interval
findPort:
	for _, d := range state.Devices {
		for _, p := range d.Ports {
			if p.ID == port {
				target = p
				if mode == core.Live {
					interval = max(interval, d.Interval)
				}
				break findPort
			}
		}
	}
	if target.ID == "" {
		return Series{}, storage.ErrNotFound
	}
	step := max(int64(state.Interval), (end-start+int64(buckets)-1)/int64(buckets))
	out := Series{Source: "live", Start: start, End: end, Step: max(step, int64(interval)), Points: []core.Point{}}
	if mode == core.Demo {
		out.Source = "simulated"
		out.Points = make([]core.Point, 0, (end-start)/step+1)
		for t := end; t >= start; t -= step {
			out.Points = append(out.Points, collector.DemoPoint(target, t))
		}
		slices.Reverse(out.Points)
	} else {
		out.Points, err = e.store.History(ctx, port, start, end, step)
	}
	return out, err
}

// markStale operates on the reader's copy. A delayed or failed commit cannot
// keep old values looking live. Staleness by itself never resolves an alarm.
func markStale(d *core.Device, now int64) {
	if d.NextPoll == 0 || now <= d.NextPoll+max(30, int64(d.Interval)) {
		return
	}
	d.Status, d.Failure, d.Message = "unknown", "stale", "No recent measurement"
	d.Latency = nil
	d.Ports = slices.Clone(d.Ports)
	for i := range d.Ports {
		d.Ports[i].Status = "unknown"
		d.Ports[i].Point = core.Point{Time: d.Ports[i].Time}
	}
	d.Sensors = slices.Clone(d.Sensors)
	for i := range d.Sensors {
		d.Sensors[i].Status = "unknown"
		d.Sensors[i].Value = nil
	}
}
