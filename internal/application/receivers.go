package application

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/Ti2i1/SteadyNet/internal/events"
	"github.com/Ti2i1/SteadyNet/internal/ingest"
)

type Receivers struct{ flows, exporters, syslog, traps, sources string }

func ReceiverFlags(fs *flag.FlagSet) *Receivers {
	r := new(Receivers)
	fs.StringVar(&r.flows, "flows", "", "NetFlow/IPFIX/sFlow UDP listen address and port (off by default)")
	fs.StringVar(&r.exporters, "exporters", "", "comma-separated IPs of permitted flow exporters")
	fs.StringVar(&r.syslog, "syslog", "", "Syslog UDP listen address and port (off by default)")
	fs.StringVar(&r.traps, "traps", "", "SNMP v1/v2c trap UDP address and port (requires STEADYNET_TRAP_COMMUNITY)")
	fs.StringVar(&r.sources, "event-sources", "", "comma-separated IPs of permitted syslog and trap senders")
	return r
}
func (a *App) StartReceivers(r *Receivers) error {
	if r.sources != "" && r.syslog == "" && r.traps == "" {
		return errors.New("specify a syslog or trap receiver for the event sources")
	}
	community := ""
	if r.traps != "" {
		community = os.Getenv("STEADYNET_TRAP_COMMUNITY")
		if len(community) == 0 || len(community) > 255 {
			return errors.New("STEADYNET_TRAP_COMMUNITY is missing or exceeds 255 bytes")
		}
	}
	// Validate every socket before accepting any traffic.
	var listeners []*ingest.Listener
	var start []func()
	defer func() {
		for _, l := range listeners {
			l.Close()
		}
	}()
	if (r.flows != "" || r.exporters != "") && a.Engine.FlowArchiveError() != nil {
		log.Print("Flow archive could not be verified. Flow ingestion disabled to preserve stored data.")
	} else if r.flows != "" || r.exporters != "" {
		l, err := ingest.Listen(r.flows, r.exporters)
		if err != nil {
			return fmt.Errorf("flow receiver: %w", err)
		}
		listeners = append(listeners, l)
		start = append(start, func() {
			if err := a.Engine.FlowCollector.Serve(a.ctx, l); err != nil {
				log.Printf("Flow receiver stopped: %v", err)
			}
		})
	}
	for _, cfg := range []struct {
		name, bind string
		receiver   *events.Receiver
		decode     events.Decoder
	}{{"Syslog", r.syslog, &a.Engine.Syslog, events.Syslog}, {"Trap", r.traps, &a.Engine.Traps, events.Traps(community)}} {
		if cfg.bind == "" {
			continue
		}
		l, err := ingest.Listen(cfg.bind, r.sources)
		if err != nil {
			return fmt.Errorf("%s receiver: %w", cfg.name, err)
		}
		listeners = append(listeners, l)
		start = append(start, func() {
			if err := cfg.receiver.Serve(a.ctx, l, cfg.decode, a.store.AppendEvents); err != nil {
				log.Printf("%s receiver stopped: %v", cfg.name, err)
			}
		})
	}
	for _, run := range start {
		a.wg.Go(run)
	}
	listeners = nil
	return nil
}
