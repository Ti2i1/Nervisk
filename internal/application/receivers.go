package application

import (
	"flag"
	"fmt"
	"log"

	"github.com/Ti2i1/SteadyNet/internal/ingest"
)

type Receivers struct{ flows, exporters string }

func ReceiverFlags(fs *flag.FlagSet) *Receivers {
	r := new(Receivers)
	fs.StringVar(&r.flows, "flows", "", "NetFlow/IPFIX/sFlow UDP listen address and port (off by default)")
	fs.StringVar(&r.exporters, "exporters", "", "comma-separated IPs of permitted flow exporters")
	return r
}
func (a *App) StartReceivers(r *Receivers) error {
	if r.flows != "" || r.exporters != "" {
		l, err := ingest.Listen(r.flows, r.exporters)
		if err != nil {
			return fmt.Errorf("Flow-Empfänger: %w", err)
		}
		a.wg.Go(func() {
			if err := a.Engine.FlowCollector.Serve(a.ctx, l); err != nil {
				log.Printf("Flow-Empfänger beendet: %v", err)
			}
		})
	}
	return nil
}
