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

// Adapter is the read-only protocol boundary. Implementations must honor
// cancellation, return bounded readings and keep credentials out of results.
type Adapter func(context.Context, core.Target, core.Secret) core.Reading

var adapters = map[string]Adapter{
	"snmp": readSNMP,
	"http": serviceAdapter, "https": serviceAdapter,
	"icmp": serviceAdapter, "tcp": serviceAdapter,
}

func serviceAdapter(ctx context.Context, t core.Target, _ core.Secret) core.Reading {
	return core.Reading{Device: checkService(ctx, t)}
}

func transportFailure(err error) string {
	var timeout net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &timeout) && timeout.Timeout()) {
		return "timeout"
	}
	if errors.Is(err, context.Canceled) {
		return "unknown"
	}
	return "offline"
}

func Poll(ctx context.Context, t core.Target, secret core.Secret) core.Reading {
	adapter, ok := adapters[t.Protocol]
	if err := t.Validate(); err != nil || !ok {
		d := baseDevice(t)
		d.Failure, d.Message = "invalid", "Invalid target configuration"
		return core.Reading{Device: d}
	}
	if err := secret.Validate(t); err != nil {
		d := baseDevice(t)
		d.Failure, d.Message = "auth", "Missing or invalid credentials"
		return core.Reading{Device: d}
	}
	r := adapter(ctx, t, secret)
	if r.Device.Latency != nil {
		addSensor(&r.Device, core.Sensor{ID: "network/latency", Name: "Response time", Category: "network", Source: r.Device.Source, Unit: "ms", Value: r.Device.Latency})
	}
	if t.Parent != "" {
		r.Links = append(r.Links, core.Link{From: t.Parent, To: t.ID, Source: "Configured"})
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
	d.Message = "Request timed out"
	start := time.Now()
	switch t.Protocol {
	case "tcp":
		c, err := (&net.Dialer{}).DialContext(ctx, "tcp", hostPort)
		if err != nil {
			d.Failure = transportFailure(err)
			d.Message = "TCP connection failed"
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
			d.Message = "Invalid HTTP target"
			return d
		}
		req.Header.Set("User-Agent", "SteadyNet/0.1")
		transport := &http.Transport{DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 64 << 10, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}}
		client := &http.Client{Transport: transport, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		res, err := client.Do(req)
		if err != nil {
			d.Failure = transportFailure(err)
			d.Message = "HTTP connection failed"
			var certErr *tls.CertificateVerificationError
			if errors.As(err, &certErr) {
				d.Failure = "tls"
				d.Message = "TLS certificate verification failed"
			}
			return d
		}
		d.Latency = milliseconds(time.Since(start))
		d.LastSeen = time.Now().Unix()
		_ = res.Body.Close()
		d.Details = append(d.Details, core.Detail{Label: "HTTP status", Value: strconv.Itoa(res.StatusCode)}, core.Detail{Label: "Path", Value: t.Path})
		if res.TLS != nil && len(res.TLS.PeerCertificates) > 0 {
			d.Details = append(d.Details, core.Detail{Label: "Certificate expires", Value: res.TLS.PeerCertificates[0].NotAfter.UTC().Format("02 Jan 2006 15:04 UTC")})
		}
		if res.StatusCode < 200 || res.StatusCode >= 400 {
			d.Failure = "service"
			if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
				d.Status = "unknown"
				d.Failure = "auth"
			}
			d.Message = fmt.Sprintf("HTTP status %d", res.StatusCode)
			return d
		}
	case "icmp":
		addresses, err := net.DefaultResolver.LookupIPAddr(ctx, t.Host)
		if err != nil || len(addresses) == 0 {
			d.Failure = transportFailure(err)
			d.Message = "DNS lookup failed"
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
				d.Message = "This system does not allow ICMP echo requests"
			}
			return d
		}
		s := p.Statistics()
		d.Sent = s.PacketsSent
		d.Received = s.PacketsRecv
		d.Details = append(d.Details, core.Detail{Label: "Packet loss", Value: fmt.Sprintf("%.1f %%", s.PacketLoss)}, core.Detail{Label: "RTT standard deviation", Value: fmt.Sprintf("%.2f ms", *milliseconds(s.StdDevRtt))})
		if s.PacketsSent > 0 {
			addSensor(&d, core.Sensor{ID: "network/loss", Name: "Packet loss", Category: "network", Source: "ICMP", Unit: "%", Value: value(s.PacketLoss)})
		}
		if len(s.Rtts) > 1 {
			jitter := time.Duration(0)
			for i, rtt := range s.Rtts[1:] {
				jitter += (rtt - s.Rtts[i]).Abs()
			}
			addSensor(&d, core.Sensor{ID: "network/jitter", Name: "RTT jitter", Category: "network", Source: "ICMP", Unit: "ms", Value: milliseconds(jitter / time.Duration(len(s.Rtts)-1)), Note: "Mean absolute difference between consecutive round-trip times"})
		}
		if s.PacketsRecv == 0 {
			d.Failure = "timeout"
			return d
		}
		d.Latency = milliseconds(s.AvgRtt)
	}
	d.Message = ""
	d.Status = "up"
	d.LastSeen = time.Now().Unix()
	return d
}
