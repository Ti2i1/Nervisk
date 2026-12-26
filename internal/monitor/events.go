package monitor

import (
	"context"
	"net/netip"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Ti2i1/SteadyNet/internal/core"
)

func (e *Engine) Journal(ctx context.Context, mode, kind string, severity int, search string) (core.Journal, error) {
	var out core.Journal
	search = strings.TrimSpace(search)
	if len(search) > 128 || !utf8.ValidString(search) || severity < 0 || severity > 7 || (kind != "" && kind != "trap" && kind != "syslog") {
		return out, ErrInvalid
	}
	state, err := e.State(mode)
	if err != nil {
		return out, err
	}
	if mode == core.Demo {
		out.Items = demoEvents(time.Now().Unix(), kind, severity, search)
	} else {
		out.Syslog, out.Traps = e.Syslog.Status(), e.Traps.Status()
		out.Items, err = e.store.Events(ctx, kind, severity, search)
		if err != nil {
			return core.Journal{}, err
		}
		if len(out.Items) > 200 {
			out.More = true
			out.Items = out.Items[:200]
		}
	}
	// Do not infer identity from a self-asserted sender name or a shared IP.
	byIP := make(map[netip.Addr]string)
	for _, d := range state.Devices {
		a, err := netip.ParseAddr(d.Address)
		if err != nil {
			continue
		}
		a = a.Unmap()
		if _, exists := byIP[a]; exists {
			byIP[a] = ""
		} else {
			byIP[a] = d.ID
		}
	}
	for i := range out.Items {
		addr, _ := netip.ParseAddr(out.Items[i].Source)
		out.Items[i].Device = byIP[addr.Unmap()]
	}
	return out, nil
}

func demoEvents(now int64, kind string, severity int, search string) []core.Event {
	events := []core.Event{
		{Source: "192.0.2.12", Kind: "syslog", Severity: 4, Topic: "local7 · IF", Message: "Gi1/0/3 · Auslastung über dem Grenzwert", Count: 5},
		{Source: "192.0.2.10", Kind: "trap", Severity: 6, Topic: "SNMP v2c", Message: "Verbindung hergestellt · ifIndex 4 · .1.3.6.1.6.3.1.1.5.4", Count: 1},
		{Source: "192.0.2.10", Kind: "trap", Severity: 3, Topic: "SNMP v2c", Message: "Verbindung getrennt · ifIndex 4 · .1.3.6.1.6.3.1.1.5.3", Count: 1},
		{Source: "192.0.2.14", Kind: "syslog", Severity: 6, Topic: "daemon · backup", Message: "Sicherung abgeschlossen", Count: 1},
		{Source: "192.0.2.11", Kind: "syslog", Severity: 5, Topic: "local6 · HA", Message: "Status der Standby-Einheit synchronisiert", Count: 1},
		{Source: "198.51.100.17", Kind: "syslog", Severity: 3, Topic: "local7 · AP", Message: "Keine Antwort vom Access Point am Uplink", Count: 3},
		{Source: "198.51.100.13", Kind: "trap", Severity: 4, Topic: "SNMP v2c", Message: "Kaltstart · .1.3.6.1.6.3.1.1.5.1", Count: 1},
		{Source: "192.0.2.15", Kind: "syslog", Severity: 7, Topic: "daemon · radio", Message: "Neue Kanalbelegung berechnet", Count: 1},
	}
	items := []core.Event{}
	for i, ev := range events {
		if (kind != "" && kind != ev.Kind) || ev.Severity > severity || !strings.Contains(strings.ToLower(ev.Source+" "+ev.Topic+" "+ev.Message), strings.ToLower(search)) {
			continue
		}
		ev.ID = int64(i + 1)
		ev.Time = now - now%60 - 54 - int64(i*i*54)
		items = append(items, ev)
	}
	return items
}
