package watch

import (
	"cmp"
	"context"
	"errors"
	"net/netip"
	"slices"
	"sync"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/core"
)

type Monitor struct {
	mu         sync.Mutex
	state      core.WatchState
	selected   segment
	peers      map[netip.Addr]core.Peer
	reschedule chan struct{}
	stopScan   context.CancelFunc
	stopTest   context.CancelFunc
	revision   uint64
	list       func() ([]segment, error)
	echo       echoFunc
	internet   func(context.Context) (core.ProbeResult, core.ProbeResult)
}

func New(config core.WatchConfig) *Monitor {
	m := &Monitor{
		list: networks, echo: ping, internet: checkInternet,
		reschedule: make(chan struct{}, 1),
	}
	m.reset(config)
	return m
}

func (m *Monitor) reset(config core.WatchConfig) {
	m.revision++
	if m.stopScan != nil {
		m.stopScan()
	}
	if m.stopTest != nil {
		m.stopTest()
	}
	m.peers = make(map[netip.Addr]core.Peer)
	m.selected = segment{}
	m.state = core.WatchState{Config: config, Networks: m.state.Networks}
	m.state.Gateway = core.ProbeResult{Status: "disabled", Detail: "No LAN selected"}
	if config.Network != "" {
		m.state.Gateway = core.ProbeResult{Status: "unknown", Detail: "Waiting for the selected LAN"}
	}
	m.state.DNS = core.ProbeResult{Status: "disabled", Detail: "Internet checks are off"}
	if config.Internet {
		m.state.DNS = core.ProbeResult{Status: "unknown", Detail: "Waiting for first check"}
	}
	m.state.Internet = m.state.DNS
}

func (m *Monitor) Snapshot() core.WatchState {
	m.mu.Lock()
	defer m.mu.Unlock()
	// Published slices are immutable. Rebuild the ordered list only after a
	// peer changes, never for a second reader of the same observations.
	if m.state.Peers == nil {
		peers := make([]core.Peer, 0, len(m.peers))
		for _, peer := range m.peers {
			peers = append(peers, peer)
		}
		sortPeers(peers)
		m.state.Peers = peers
	}
	out := m.state
	if out.History == nil {
		out.History = []core.ProbeResult{}
	}
	if out.Networks == nil {
		out.Networks = []core.LAN{}
	}
	return out
}

func sortPeers(peers []core.Peer) {
	slices.SortFunc(peers, func(a, b core.Peer) int {
		if a.Network != b.Network {
			return cmp.Compare(a.Network, b.Network)
		}
		return netip.MustParseAddr(a.Address).Compare(netip.MustParseAddr(b.Address))
	})
}

// Configure holds the same lock for validation, persistence and activation.
// A failed write leaves the previous schedule intact.
func (m *Monitor) Configure(config core.WatchConfig, save func() error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if config.Interval != 60 && config.Interval != 300 && config.Interval != 900 {
		return errors.New("select a scan interval of 1, 5 or 15 minutes")
	}
	if config.Network != "" && !slices.ContainsFunc(m.state.Networks, func(n core.LAN) bool { return n.ID == config.Network }) {
		return errors.New("select an available local network")
	}
	if config != m.state.Config {
		if err := save(); err != nil {
			return err
		}
		m.reset(config)
	}
	m.request()
	return nil
}

func (m *Monitor) CheckNow() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.request()
}

func (m *Monitor) request() {
	select {
	case m.reschedule <- struct{}{}:
	default:
	}
}

// Run has a single scheduling owner. Changing settings cancels the previous
// generation, and a late reply can never populate another network's results.
func (m *Monitor) Run(ctx context.Context) {
	var jobs sync.WaitGroup
	defer jobs.Wait()
	// Every configured check period is a multiple of the inventory period.
	// A manual request wakes the loop immediately and starts a fresh cycle.
	const inventoryPeriod = 15 * time.Second
	timer := time.NewTimer(inventoryPeriod)
	defer timer.Stop()
	force := true
	for ctx.Err() == nil {
		now := time.Now()
		m.refreshNetworks()
		m.schedule(ctx, &jobs, now.Unix(), force)
		timer.Reset(max(time.Second, inventoryPeriod-time.Since(now)))
		select {
		case <-ctx.Done():
			return
		case <-m.reschedule:
			force = true
		case <-timer.C:
			force = false
		}
	}
}

func (m *Monitor) refreshNetworks() {
	available, err := m.list()
	m.mu.Lock()
	defer m.mu.Unlock()
	config := m.state.Config
	m.state.Networks = make([]core.LAN, 0, len(available))
	cached := []core.Peer{}
	var selected segment
	for _, lan := range available {
		m.state.Networks = append(m.state.Networks, lan.LAN)
		if lan.ID == config.Network {
			selected = lan
		}
		if config.Network == "" {
			for ip, mac := range lan.cache {
				if lan.host(ip) {
					cached = append(cached, core.Peer{Network: lan.Name, Address: ip.String(), MAC: mac, Status: "cached"})
				}
			}
		}
	}
	if selected.ID != m.selected.ID || selected.source != m.selected.source {
		m.reset(config)
	}
	m.selected = selected
	if config.Network == "" {
		sortPeers(cached)
		m.state.Peers = cached
	} else if selected.ID != "" {
		for ip, mac := range selected.cache {
			if !selected.host(ip) {
				continue
			}
			p, known := m.peers[ip]
			if !known || p.MAC != "" && p.MAC != mac {
				p = core.Peer{Network: selected.Name, Address: ip.String(), Status: "cached"}
			}
			if !known || p.MAC != mac {
				m.state.Peers = nil
				p.MAC = mac
				m.peers[ip] = p
			}
		}
	}
	switch {
	case err != nil:
		m.state.Notice = "Unable to read network adapters."
	case config.Network != "" && selected.ID == "":
		m.state.Notice = "The selected LAN is disconnected. Scans will resume when it returns."
	case !m.state.Scanning && m.state.LastScan == 0:
		m.state.Notice = ""
	}
}

func (m *Monitor) schedule(ctx context.Context, jobs *sync.WaitGroup, now int64, force bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	state := &m.state
	lan, revision := m.selected, m.revision
	internet := state.Config.Internet
	if (internet || lan.ID != "") && !state.Checking && (force || now >= state.NextTest) {
		state.Checking = true
		state.NextTest = now + int64(testPeriod/time.Second)
		testCtx, cancel := context.WithCancel(ctx)
		m.stopTest = cancel
		jobs.Go(func() {
			defer cancel()
			gateway := checkGateway(testCtx, lan, m.echo)
			var dns, connection core.ProbeResult
			if internet {
				dns, connection = m.internet(testCtx)
			}
			m.mu.Lock()
			defer m.mu.Unlock()
			if m.revision != revision {
				return
			}
			state.Checking = false
			if lan.ID != "" {
				state.Gateway = gateway
			}
			if internet {
				state.DNS, state.Internet = dns, connection
				history := state.History
				if len(history) >= 60 {
					history = history[1:]
				}
				state.History = append(history[:len(history):len(history)], connection)
			}
		})
	}
	if lan.ID == "" || state.Scanning || (!force && now < state.NextScan) {
		return
	}
	targets := lan.targets()
	state.Done, state.Total = 0, len(targets)
	state.Scanning, state.Notice = true, ""
	state.NextScan = now + int64(state.Config.Interval)
	scanCtx, cancel := context.WithCancel(ctx)
	m.stopScan = cancel
	jobs.Go(func() {
		defer cancel()
		failures := 0
		scan(scanCtx, lan, targets, m.echo, func(r observation) {
			m.mu.Lock()
			defer m.mu.Unlock()
			if m.revision != revision {
				return
			}
			state.Done++
			if r.err != nil && !errors.Is(r.err, errNoReply) {
				failures++
			}
			p, known := m.peers[r.address]
			if !known && r.err != nil {
				return
			}
			p.Network, p.Address = lan.Name, r.address.String()
			state.Peers = nil
			m.peers[r.address] = observe(p, r, time.Now().Unix())
		})
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.revision != revision {
			return
		}
		state.Scanning = false
		state.LastScan = time.Now().Unix()
		if failures != 0 {
			state.Notice = "Some echo requests could not be sent. Check the adapter and ICMP permissions."
		}
	})
}
