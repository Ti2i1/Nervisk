package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/Ti2i1/SteadyNet/frontend"
	"github.com/Ti2i1/SteadyNet/internal/application"
	"github.com/Ti2i1/SteadyNet/internal/control"
	"github.com/Ti2i1/SteadyNet/internal/httpui"
	"golang.org/x/net/netutil"
)

type endpoint struct {
	server   *http.Server
	listener net.Listener
}

func localEndpoint(l net.Listener, handler http.Handler) endpoint {
	return endpoint{
		server:   &http.Server{Handler: handler, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 45 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384},
		listener: l,
	}
}

func serve(ctx context.Context, stop context.CancelFunc, a *application.App, dir string, port int, noWeb, rotate bool, opts application.Options) error {
	native, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer native.Close()
	var web net.Listener
	var site string
	if !noWeb {
		web, err = net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
		if err != nil {
			return err
		}
		defer web.Close()
		site = web.Addr().String()
	}
	session, cert, err := control.CreateSession(dir, native.Addr().String(), site, rotate)
	if err != nil {
		return err
	}
	var tickets control.Tickets
	access := httpui.Access{
		Host: session.Address, Token: session.Native, Native: true, Web: site, Tickets: &tickets,
		Backup: a.Backup, Shutdown: func(request context.Context) error {
			a.RecordStop(request)
			stop()
			return nil
		},
	}
	// Bound raw sockets below TLS so net/http sees the authenticated connection.
	tlsListener := tls.NewListener(netutil.LimitListener(native, 64), &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13})
	endpoints := []endpoint{localEndpoint(tlsListener, httpui.NewWithAccess(a.Engine, a.Registry, a.Integrations, nil, access))}
	if web != nil {
		browser := httpui.Access{Host: site, Token: session.Operator, Reader: session.Reader, Tickets: &tickets}
		endpoints = append(endpoints, localEndpoint(netutil.LimitListener(web, 64), httpui.NewWithAccess(a.Engine, a.Registry, a.Integrations, frontend.Assets(), browser)))
	}
	if err = session.Save(dir); err != nil {
		return err
	}
	done := make(chan error, len(endpoints))
	for _, ep := range endpoints {
		go func() { done <- ep.server.Serve(ep.listener) }()
	}
	slog.Info("monitor started", "profile", opts.Profile, "workers", opts.Poll.Workers, "target_limit", opts.Poll.MaxTargets, "web_enabled", web != nil)
	fmt.Println("SteadyNet service ready. Use steadyctl status or steadyctl open.")
	var result error
	select {
	case <-ctx.Done():
	case err = <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			result = err
		}
	}
	// Disable both listeners and drain outstanding requests before the caller
	// stops polling, flushes the last flow minutes and releases the database.
	shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	failures := make(chan error, len(endpoints))
	for _, ep := range endpoints {
		wg.Go(func() {
			if err := ep.server.Shutdown(shutdown); err != nil {
				failures <- errors.Join(err, ep.server.Close())
			}
		})
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		result = errors.Join(result, err)
	}
	return result
}
