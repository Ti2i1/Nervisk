package watch

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/core"
)

const (
	echoTimeout = 700 * time.Millisecond
	testPeriod  = 30 * time.Second
	probeHost   = "www.google.com"
)

var errNoReply = errors.New("no echo reply")

type echoFunc func(context.Context, netip.Addr, netip.Addr) (time.Duration, error)
type lookupFunc func(context.Context, string) ([]string, error)

func result(status, detail string, elapsed time.Duration) core.ProbeResult {
	return core.ProbeResult{Status: status, Detail: detail, Time: time.Now().Unix(), Latency: float64(elapsed) / float64(time.Millisecond)}
}

func checkGateway(ctx context.Context, lan segment, echo echoFunc) core.ProbeResult {
	if lan.ID == "" {
		return core.ProbeResult{Status: "disabled", Detail: "No LAN selected"}
	}
	gateway, err := netip.ParseAddr(lan.Gateway)
	if err != nil {
		return result("unknown", "No gateway on this interface", 0)
	}
	d, err := echo(ctx, lan.source, gateway)
	switch {
	case err == nil:
		return result("up", lan.Gateway, d)
	case errors.Is(err, errNoReply):
		return result("warning", "No reply from "+lan.Gateway, 0)
	default:
		return result("unknown", "ICMP unavailable", 0)
	}
}

func checkInternet(ctx context.Context) (core.ProbeResult, core.ProbeResult) {
	transport := &http.Transport{
		DisableKeepAlives:      true,
		DisableCompression:     true,
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12},
		MaxResponseHeaderBytes: 16 << 10,
	}
	return probe(ctx, net.DefaultResolver.LookupHost, transport)
}

// A login redirect or a captive portal response is not a successful check.
// No cookies, proxy credentials, or device data are sent with the request.
func probe(ctx context.Context, lookup lookupFunc, transport http.RoundTripper) (core.ProbeResult, core.ProbeResult) {
	dnsCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	start := time.Now()
	ips, err := lookup(dnsCtx, probeHost)
	cancel()
	if err != nil || len(ips) == 0 {
		return result("down", "DNS lookup failed", 0), result("unknown", "Waiting for DNS", 0)
	}
	dns := result("up", probeHost, time.Since(start))
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+probeHost+"/generate_204", nil)
	if err != nil {
		return dns, result("unknown", "Cannot start HTTPS check", 0)
	}
	request.Header.Set("User-Agent", "SteadyNet/0.1")
	client := http.Client{
		Timeout: 5 * time.Second, Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	start = time.Now()
	response, err := client.Do(request)
	if err != nil {
		var cert *tls.CertificateVerificationError
		if errors.As(err, &cert) {
			return dns, result("warning", "Certificate verification failed", 0)
		}
		return dns, result("down", "HTTPS check failed", 0)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		return dns, result("warning", fmt.Sprintf("Unexpected HTTP %d", response.StatusCode), time.Since(start))
	}
	return dns, result("up", "HTTPS 204", time.Since(start))
}
