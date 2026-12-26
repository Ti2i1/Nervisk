package collector

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/core"
	probing "github.com/prometheus-community/pro-bing"
)

func baseDevice(t core.Target) core.Device {
	return core.Device{ID: t.ID, Name: t.Name, Address: t.Host, Site: t.Site, Source: strings.ToUpper(t.Protocol), Kind: "service", Model: strings.ToUpper(t.Protocol), Status: "unknown", Details: []core.Detail{}, Ports: []core.Port{}}
}
func Poll(ctx context.Context, t core.Target, secret core.Secret) core.Reading {
	d := baseDevice(t)
	r := core.Reading{Device: d}
	if err := t.Validate(); err != nil {
		r.Device.Message = "Zielkonfiguration ungültig"
		return r
	}
	if t.Protocol == "snmp" {
		if err := secret.Validate(t); err != nil {
			r.Device.Message = "SNMP-Zugangsdaten fehlen"
			return r
		}
		r = readSNMP(ctx, t, secret)
	} else {
		r.Device = checkService(ctx, t)
	}
	if r.Device.Latency != nil {
		addSensor(&r.Device, core.Sensor{ID: "network/latency", Name: "Antwortzeit", Category: "network", Source: r.Device.Source, Unit: "ms", Value: r.Device.Latency})
	}
	if t.Parent != "" {
		r.Links = append(r.Links, core.Link{From: t.Parent, To: t.ID, Source: "Konfiguration"})
	}
	return r
}
func milliseconds(duration time.Duration) *float64 {
	v := float64(duration) / float64(time.Millisecond)
	return &v
}

func checkService(ctx context.Context, t core.Target) core.Device {
	d := baseDevice(t)
	hostPort := net.JoinHostPort(t.Host, strconv.Itoa(int(t.Port)))
	if t.Port > 0 {
		d.Model = fmt.Sprintf("%s · Port %d", d.Source, t.Port)
	}
	d.Status = "down"
	d.Message = "Keine Antwort innerhalb des Zeitlimits"
	start := time.Now()
	switch t.Protocol {
	case "tcp":
		c, err := (&net.Dialer{}).DialContext(ctx, "tcp", hostPort)
		if err != nil {
			d.Message = "TCP-Verbindung fehlgeschlagen"
			return d
		}
		d.Latency = milliseconds(time.Since(start))
		_ = c.Close()
	case "http", "https":
		// No proxy inheritance, redirects, cookies or ambient credentials. A
		// target never grants access to a second destination.
		uri, _ := url.ParseRequestURI(t.Path)
		uri.Scheme = t.Protocol
		uri.Host = hostPort
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, uri.String(), nil)
		if err != nil {
			d.Status = "unknown"
			d.Message = "HTTP-Ziel ungültig"
			return d
		}
		req.Header.Set("User-Agent", "SteadyNet/0.1")
		transport := &http.Transport{DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 64 << 10, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}}
		client := &http.Client{Transport: transport, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		res, err := client.Do(req)
		if err != nil {
			d.Message = "HTTP-Verbindung fehlgeschlagen"
			var certErr *tls.CertificateVerificationError
			if errors.As(err, &certErr) {
				d.Message = "TLS-Zertifikat konnte nicht geprüft werden"
			}
			return d
		}
		d.Latency = milliseconds(time.Since(start))
		d.LastSeen = time.Now().Unix()
		_ = res.Body.Close()
		d.Details = append(d.Details, core.Detail{Label: "HTTP-Status", Value: strconv.Itoa(res.StatusCode)}, core.Detail{Label: "Pfad", Value: t.Path})
		if res.TLS != nil && len(res.TLS.PeerCertificates) > 0 {
			d.Details = append(d.Details, core.Detail{Label: "Zertifikat gültig bis", Value: res.TLS.PeerCertificates[0].NotAfter.UTC().Format("02.01.2006 15:04 UTC")})
		}
		if res.StatusCode < 200 || res.StatusCode >= 400 {
			d.Message = fmt.Sprintf("HTTP-Status %d", res.StatusCode)
			return d
		}
	case "icmp":
		addresses, err := net.DefaultResolver.LookupIPAddr(ctx, t.Host)
		if err != nil || len(addresses) == 0 {
			d.Message = "Namensauflösung fehlgeschlagen"
			return d
		}
		p := probing.New(t.Host)
		p.SetIPAddr(&addresses[0])
		p.Count = 3
		p.Interval = 200 * time.Millisecond
		p.Timeout = 3 * time.Second
		p.SetLogger(probing.NoopLogger{})
		// Linux uses datagram ping sockets. Windows requires the raw socket API.
		p.SetPrivileged(runtime.GOOS == "windows")
		if err = p.RunWithContext(ctx); err != nil {
			if errors.Is(err, os.ErrPermission) || errors.Is(err, os.ErrInvalid) {
				d.Status = "unknown"
				d.Message = "ICMP ist auf diesem System nicht freigegeben"
			}
			return d
		}
		s := p.Statistics()
		d.Sent = s.PacketsSent
		d.Received = s.PacketsRecv
		d.Details = append(d.Details, core.Detail{Label: "Paketverlust", Value: fmt.Sprintf("%.1f %%", s.PacketLoss)}, core.Detail{Label: "RTT-Streuung", Value: fmt.Sprintf("%.2f ms", *milliseconds(s.StdDevRtt))})
		if s.PacketsSent > 0 {
			addSensor(&d, core.Sensor{ID: "network/loss", Name: "Paketverlust", Category: "network", Source: "ICMP", Unit: "%", Value: value(s.PacketLoss)})
		}
		if len(s.Rtts) > 1 {
			jitter := time.Duration(0)
			for i, rtt := range s.Rtts[1:] {
				jitter += (rtt - s.Rtts[i]).Abs()
			}
			addSensor(&d, core.Sensor{ID: "network/jitter", Name: "RTT-Jitter", Category: "network", Source: "ICMP", Unit: "ms", Value: milliseconds(jitter / time.Duration(len(s.Rtts)-1)), Note: "Mittlere absolute Differenz aufeinanderfolgender RTTs"})
		}
		if s.PacketsRecv == 0 {
			return d
		}
		d.Latency = milliseconds(s.AvgRtt)
	}
	d.Message = ""
	d.Status = "up"
	d.LastSeen = time.Now().Unix()
	return d
}
