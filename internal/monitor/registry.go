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
	ctx    context.Context
	mu     sync.Mutex
	jobs   map[string]job
	wg     sync.WaitGroup
	slots  chan struct{}
	engine *Engine
	closed bool
}

func StartRegistry(ctx context.Context, e *Engine) (*Registry, error) {
	targets, err := e.store.Targets()
	if err != nil {
		return nil, err
	}
	registry := &Registry{ctx: ctx, engine: e, slots: make(chan struct{}, 8), jobs: map[string]job{}}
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
	initial := core.Reading{Device: core.Device{ID: t.ID, Name: t.Name, Address: t.Host, Site: t.Site, Kind: "service", Source: strings.ToUpper(t.Protocol), Status: "unknown", Message: "Erste Abfrage läuft"}}
	if t.Parent != "" {
		initial.Links = []core.Link{{From: t.Parent, To: t.ID, Source: "Konfiguration"}}
	}
	if err := r.engine.Apply(initial, time.Now(), interval); err != nil {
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
			select {
			case <-ctx.Done():
				return
			case r.slots <- struct{}{}:
			}
			start := time.Now()
			result := pollTarget(ctx, t, interval)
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
		return core.Reading{Device: core.Device{ID: t.ID, Name: t.Name, Site: t.Site, Address: t.Host, Status: "unknown", Source: "SNMP", Message: "Zugangsdaten fehlen oder sind gesperrt"}}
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
		return "", bad("Umgebungsprofile nur beim lokalen Import erlaubt")
	}
	return r.add(in)
}
func (r *Registry) Import(t core.Target) (string, error) {
	if t.Protocol == "snmp" && t.Profile == "" {
		return "", bad("Import benötigt ein SNMP-Profil")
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
		return "", bad("Umgebungsprofil ist nicht vollständig")
	}
	t.ID = "host-" + rand.Text()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.ctx.Err() != nil {
		return "", context.Canceled
	}
	if t.Parent != "" && t.Parent != "local" {
		if _, ok := r.jobs[t.Parent]; !ok {
			return "", bad("übergeordnetes Gerät fehlt")
		}
	}
	for _, existing := range r.jobs {
		if strings.EqualFold(t.Name, existing.target.Name) && strings.EqualFold(t.Site, existing.target.Site) {
			return "", bad("Gerätename an diesem Standort schon vorhanden")
		}
	}
	if len(r.jobs) >= 256 {
		return "", bad("Grenze für lokale Ziele erreicht")
	}
	key := t.Protocol == "snmp" && t.Profile == ""
	if key {
		payload, err := json.Marshal(in.Secret)
		if err != nil {
			return "", err
		}
		if err := keyring.Set(keyService, credentialID(t), string(payload)); err != nil {
			return "", bad("Betriebssystem-Schlüsselbund nicht verfügbar. Kein Kennwort gespeichert.")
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
			return bad("zuerst untergeordnete Ziele entfernen")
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
			return bad("Ziel entfernt. Eintrag im Schlüsselbund konnte nicht gelöscht werden.")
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

func (n *network) rebuildLinks() {
	names := map[string]string{}
	add := func(name, id string) {
		k := strings.ToLower(strings.TrimSpace(name))
		if k == "" {
			return
		}
		if v, ok := names[k]; ok && v != id {
			names[k] = ""
			return
		}
		names[k] = id
	}
	for _, d := range n.state.Devices {
		add(d.Name, d.ID)
		add(d.Address, d.ID)
		for _, detail := range d.Details {
			if detail.Label == "Systemname" {
				add(detail.Value, d.ID)
			}
		}
	}
	links := []core.Link{}
	seen := map[[2]string]bool{}
	for _, d := range n.state.Devices {
		for _, link := range n.links[d.ID] {
			if link.Source != "Konfiguration" {
				link.To = names[strings.ToLower(link.To)]
			}
			if link.To == "" || link.From == link.To {
				continue
			}
			k := [2]string{min(link.From, link.To), max(link.From, link.To)}
			if seen[k] {
				continue
			}
			seen[k] = true
			links = append(links, link)
		}
	}
	n.state.Links = links
}
