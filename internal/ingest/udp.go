// Package ingest owns the optional, explicitly configured UDP receivers.
package ingest

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"
)

// Listener accepts only the configured exporters. The IP allow-list is not
// authentication. Bind on a trusted management network and filter at its edge.
type Listener struct {
	conn    *net.UDPConn
	allowed map[netip.Addr]bool
}

func unicast(addr netip.Addr) bool {
	return addr.IsLoopback() || addr.IsGlobalUnicast() || addr.IsLinkLocalUnicast()
}

func Listen(bind, sources string) (*Listener, error) {
	endpoint, err := netip.ParseAddrPort(bind)
	if err != nil || !unicast(endpoint.Addr().Unmap()) {
		return nil, errors.New("UDP-Empfänger benötigt eine einzelne lokale IP-Adresse mit Port")
	}
	allowed := map[netip.Addr]bool{}
	for part := range strings.SplitSeq(sources, ",") {
		addr, err := netip.ParseAddr(strings.TrimSpace(part))
		addr = addr.Unmap()
		if err != nil || !unicast(addr) {
			return nil, errors.New("einzelne IP-Adressen als UDP-Absender angeben")
		}
		allowed[addr] = true
		if len(allowed) > 64 {
			return nil, errors.New("höchstens 64 UDP-Absender je Empfänger")
		}
	}
	network := "udp6"
	if endpoint.Addr().Unmap().Is4() {
		network = "udp4"
	}
	conn, err := net.ListenUDP(network, net.UDPAddrFromAddrPort(endpoint))
	if err != nil {
		return nil, err
	}
	return &Listener{conn, allowed}, nil
}

func (l *Listener) Address() string { return l.conn.LocalAddr().String() }
func (l *Listener) Sources() []string {
	out := make([]string, 0, len(l.allowed))
	for addr := range l.allowed {
		out = append(out, addr.String())
	}
	slices.Sort(out)
	return out
}
func (l *Listener) Close() error { return l.conn.Close() }

// Serve serializes packet delivery until cancellation and closes the socket.
// The caller must not keep the data slice. Read full datagrams so oversized messages
// can be rejected without a platform-specific truncation error.
// Foreign senders are rejected before any protocol decoder is invoked.
func (l *Listener) Serve(ctx context.Context, maxBytes, perSecond int, receive func(netip.AddrPort, []byte, time.Time), drop func()) error {
	defer l.Close()
	stop := context.AfterFunc(ctx, func() { _ = l.Close() })
	defer stop()
	buf := make([]byte, 65536)
	var second int64
	count := 0
	for ctx.Err() == nil {
		n, remote, err := l.conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		if !l.allowed[remote.Addr().Unmap()] || n == 0 || n > maxBytes {
			drop()
			continue
		}
		now := time.Now()
		if second != now.Unix() {
			second = now.Unix()
			count = 0
		}
		if count >= perSecond {
			drop()
			continue
		}
		count++
		receive(remote, buf[:n:n], now)
	}
	return nil
}
