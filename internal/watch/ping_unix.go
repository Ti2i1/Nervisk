//go:build !windows

package watch

import (
	"context"
	"net"
	"net/netip"
	"time"

	probing "github.com/prometheus-community/pro-bing"
)

func ping(ctx context.Context, source, target netip.Addr) (time.Duration, error) {
	p := probing.New(target.String())
	p.SetIPAddr(&net.IPAddr{IP: target.AsSlice()})
	p.Source = source.String()
	p.Count = 1
	p.Timeout = echoTimeout
	p.SetLogger(probing.NoopLogger{})
	if err := p.RunWithContext(ctx); err != nil {
		return 0, err
	}
	stats := p.Statistics()
	if stats.PacketsRecv == 0 {
		return 0, errNoReply
	}
	return stats.AvgRtt, nil
}
