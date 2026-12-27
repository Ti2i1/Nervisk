package control

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Client reloads the small descriptor on each request. When the service
// restarts it discards the old connection pool without replaying mutations.
type Client struct {
	address string
	cert    []byte
	Dir     string
	mu      sync.Mutex
	key     string
	client  *http.Client
}

var routeName = regexp.MustCompile("^[a-z][a-z-]*(/[a-z][a-z-]*)?$")

func (c *Client) connect(s Session) (*http.Client, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.client != nil && s.Native == c.key && s.Address == c.address && bytes.Equal(s.Certificate, c.cert) {
		return c.client, nil
	}
	cert, err := x509.ParseCertificate(s.Certificate)
	if err != nil {
		return nil, ErrPrivate
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	if c.client != nil {
		c.client.CloseIdleConnections()
	}
	c.client = &http.Client{
		Transport:     &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13}, TLSHandshakeTimeout: 4 * time.Second, MaxConnsPerHost: 8, MaxIdleConnsPerHost: 4, IdleConnTimeout: 30 * time.Second},
		Timeout:       11 * time.Minute,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	c.key = s.Native
	c.address = s.Address
	c.cert = s.Certificate
	return c.client, nil
}

func (c *Client) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.client != nil {
		c.client.CloseIdleConnections()
	}
	c.client = nil
	c.key = ""
}

func (c *Client) Do(ctx context.Context, method, route string, payload []byte) (json.RawMessage, error) {
	path, params, query := strings.Cut(route, "?")
	if !routeName.MatchString(path) || len(route) > 4096 || strings.ContainsAny(route, "#\r\n") || len(payload) > 8192 ||
		(method != http.MethodGet && method != http.MethodPost) || (method == http.MethodGet && len(payload) != 0) || (method == http.MethodPost && query) {
		return nil, errors.New("invalid management request")
	}
	s, err := Load(c.Dir)
	if err != nil {
		return nil, err
	}
	client, err := c.connect(s)
	if err != nil {
		return nil, err
	}
	endpoint := url.URL{Scheme: "https", Host: s.Address, Path: "/api/v1/" + path, RawQuery: params}
	req, err := http.NewRequestWithContext(ctx, method, endpoint.String(), bytes.NewReader(payload))
	if err != nil {
		return nil, errors.New("invalid management request")
	}
	req.Header.Set("Authorization", "Bearer "+s.Native)
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	if path != "backup" {
		requestCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
		req = req.WithContext(requestCtx)
	}
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrUnavailable
	}
	defer res.Body.Close()
	const maxBody = 64 << 20
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		return nil, errors.New("incomplete or oversized service response")
	}
	if res.StatusCode != http.StatusOK {
		var msg struct{ Error string }
		if json.Unmarshal(body, &msg) == nil && msg.Error != "" {
			return nil, errors.New(msg.Error)
		}
		return nil, fmt.Errorf("service returned HTTP %d", res.StatusCode)
	}
	if !json.Valid(body) {
		return nil, errors.New("invalid service response")
	}
	return json.RawMessage(body), nil
}
