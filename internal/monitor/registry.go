package monitor

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/collector"
	"github.com/Ti2i1/SteadyNet/internal/core"
	"github.com/Ti2i1/SteadyNet/internal/storage"
	"github.com/zalando/go-keyring"
)

const keyService = "SteadyNet"

func credentialID(t core.Target) string { return t.ID + "@" + t.Host + ":" + strconv.Itoa(int(t.Port)) }
func readSecret(t core.Target) (core.Secret, error) {
	var s core.Secret
	if t.Protocol != "snmp" {
		return s, nil
	}
	if t.Profile != "" {
		prefix := "STEADYNET_" + t.Profile + "_"
		if t.Version == "3" {
			s.Auth = os.Getenv(prefix + "AUTH")
			s.Privacy = os.Getenv(prefix + "PRIVACY")
		} else {
			s.Community = os.Getenv(prefix + "COMMUNITY")
		}
	} else {
		data, err := keyring.Get(keyService, credentialID(t))
		if err != nil {
			return s, err
		}
		if err = json.Unmarshal([]byte(data), &s); err != nil {
			return s, err
		}
	}
	return s, s.Validate(t)
}

type job struct {
	target core.Target
	cancel context.CancelFunc
}

// Registry owns all scheduled targets. One worker per target prevents
// overlapping cycles, with a shared cap on simultaneous network operations.
type Registry struct {
	ctx     context.Context
	mu      sync.Mutex
	jobs    map[string]job
	wg      sync.WaitGroup
	slots   chan struct{}
	engine  *Engine
	closed  bool
	poll    pollFunc
	waiting atomic.Int64
}

type pollFunc func(context.Context, core.Target, time.Duration) core.Reading

func StartRegistry(ctx context.Context, e *Engine) (*Registry, error) {
	return startRegistry(ctx, e, pollTarget)
}

func startRegistry(ctx context.Context, e *Engine, poll pollFunc) (*Registry, error) {
	targets, err := e.store.Targets()
	if err != nil {
		return nil, err
	}
	registry := &Registry{poll: poll, ctx: ctx, engine: e, slots: make(chan struct{}, 8), jobs: map[string]job{}}
	registry.mu.Lock()
	defer registry.mu.Unlock()
	for _, t := range targets {
		registry.schedule(t)
	}
	return registry, nil
}
func (r *Registry) Close() {
	r.mu.Lock()
	r.closed = true
	for _, j := range r.jobs {
		j.cancel()
	}
	r.mu.Unlock()
	r.wg.Wait()
}
func (r *Registry) schedule(t core.Target) {
	ctx, cancel := context.WithCancel(r.ctx)
	r.jobs[t.ID] = job{target: t, cancel: cancel}
	interval := time.Duration(t.Interval) * time.Second
	initial := core.Reading{Device: core.Device{ID: t.ID, Name: t.Name, Address: t.Host, Site: t.Site, Kind: "service", Source: strings.ToUpper(t.Protocol), Status: "unknown", Message: "Waiting for the first poll"}}
	if t.Parent != "" {
		initial.Links = []core.Link{{From: t.Parent, To: t.ID, Source: "Configured"}}
	}
	if err := r.engine.Stage(initial, interval); err != nil {
		log.Printf("target initialization: %v", err)
	}
	r.wg.Go(func() {
		timer := time.NewTimer(0)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			r.waiting.Add(1)
			select {
			case <-ctx.Done():
				r.waiting.Add(-1)
				return
			case r.slots <- struct{}{}:
			}
			r.waiting.Add(-1)
			start := time.Now()
			result := r.poll(ctx, t, interval)
			<-r.slots
			r.mu.Lock()
			if ctx.Err() != nil {
				r.mu.Unlock()
				return
			}
			if err := r.engine.Apply(result, time.Now(), interval); err != nil {
				log.Printf("target measurement: %v", err)
			}
			r.mu.Unlock()
			timer.Reset(max(time.Second, interval-time.Since(start)))
		}
	})
}
func pollTarget(parent context.Context, t core.Target, interval time.Duration) core.Reading {
	secret, err := readSecret(t)
	if err != nil {
		return core.Reading{Device: core.Device{ID: t.ID, Name: t.Name, Site: t.Site, Address: t.Host, Status: "unknown", Source: "SNMP", Message: "Credentials are missing or locked"}}
	}
	ctx, cancel := context.WithTimeout(parent, min(20*time.Second, interval-time.Second))
	defer cancel()
	return collector.Poll(ctx, t, secret)
}
func bad(message string) error { return fmt.Errorf("%w: %s", ErrInvalid, message) }

// Add accepts credentials only as transient input. Environment profiles can
// only be enrolled by an operator through the file import path.
func (r *Registry) Add(in core.Enrollment) (string, error) {
	if in.Target.Profile != "" {
		return "", bad("environment profiles require a local import")
	}
	return r.add(in)
}
func (r *Registry) Import(t core.Target) (string, error) {
	if t.Protocol == "snmp" && t.Profile == "" {
		return "", bad("SNMP imports require a credential profile")
	}
	return r.add(core.Enrollment{Target: t})
}
func (r *Registry) add(in core.Enrollment) (string, error) {
	t := in.Target
	if err := t.Validate(); err != nil {
		return "", bad(err.Error())
	}
	if t.Profile == "" {
		if err := in.Secret.Validate(t); err != nil {
			return "", bad(err.Error())
		}
	} else if _, err := readSecret(t); err != nil {
		return "", bad("incomplete environment profile")
	}
	t.ID = "host-" + rand.Text()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.ctx.Err() != nil {
		return "", context.Canceled
	}
	if t.Parent != "" && t.Parent != "local" {
		if _, ok := r.jobs[t.Parent]; !ok {
			return "", bad("parent device not found")
		}
	}
	for _, existing := range r.jobs {
		if strings.EqualFold(t.Name, existing.target.Name) && strings.EqualFold(t.Site, existing.target.Site) {
			return "", bad("a device with this name already exists at this site")
		}
	}
	if len(r.jobs) >= 256 {
		return "", bad("the limit of 256 local targets has been reached")
	}
	key := t.Protocol == "snmp" && t.Profile == ""
	if key {
		payload, err := json.Marshal(in.Secret)
		if err != nil {
			return "", err
		}
		if err := keyring.Set(keyService, credentialID(t), string(payload)); err != nil {
			return "", bad("the system keyring is unavailable. Credentials were not saved.")
		}
	}
	if err := r.engine.store.AddTarget(t, time.Now().Unix()); err != nil {
		if key {
			_ = keyring.Delete(keyService, credentialID(t))
		}
		return "", err
	}
	r.schedule(t)
	return t.ID, nil
}
func (r *Registry) Remove(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return context.Canceled
	}
	j, ok := r.jobs[id]
	if !ok {
		return storage.ErrNotFound
	}
	for _, child := range r.jobs {
		if child.target.Parent == id {
			return bad("remove child targets first")
		}
	}
	if err := r.engine.remove(j.target); err != nil {
		return err
	}
	j.cancel()
	delete(r.jobs, id)
	if j.target.Protocol == "snmp" && j.target.Profile == "" {
		err := keyring.Delete(keyService, credentialID(j.target))
		if err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return bad("target removed, but the keyring entry could not be deleted.")
		}
	}
	return nil
}

func (e *Engine) remove(t core.Target) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.store.DeleteTarget(t, time.Now().Unix()); err != nil {
		return err
	}
	n := e.networks[core.Live]
	n.state.Devices = slices.DeleteFunc(slices.Clone(n.state.Devices), func(d core.Device) bool { return d.ID == t.ID })
	delete(n.positions, t.ID)
	for i, d := range n.state.Devices {
		n.positions[d.ID] = i
	}
	n.state.Windows = slices.DeleteFunc(slices.Clone(n.state.Windows), func(m core.Maintenance) bool { return m.Device == t.ID })
	delete(n.links, t.ID)
	n.rebuildLinks()
	for id := range n.last {
		if strings.HasPrefix(id, t.ID+":") {
			delete(n.last, id)
		}
	}
	for id := range n.limits {
		if strings.HasPrefix(id, t.ID+":") {
			delete(n.limits, id)
		}
	}
	for k := range n.active {
		if k.device == t.ID {
			delete(n.active, k)
		}
	}
	a, err := e.store.Alarms(core.Live)
	if err != nil {
		return err
	}
	n.state.Alarms = a
	return nil
}
