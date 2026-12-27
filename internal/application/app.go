// Package application owns the lifecycle common to the native and service binaries.
package application

import (
	"context"
	"flag"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/integration"
	"github.com/Ti2i1/SteadyNet/internal/monitor"
	"github.com/Ti2i1/SteadyNet/internal/storage"
)

type App struct {
	ctx          context.Context
	Engine       *monitor.Engine
	Integrations *integration.Hub
	Registry     *monitor.Registry
	store        *storage.Store
	cancel       context.CancelFunc
	wg           sync.WaitGroup
}

func Open(parent context.Context, dir string) (*App, error) {
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return nil, err
		}
		dir = filepath.Join(base, "SteadyNet")
	}
	store, err := storage.Open(filepath.Join(dir, "metrics.db"))
	if err != nil {
		return nil, err
	}
	engine, err := monitor.New(store)
	if err == nil {
		err = engine.Bootstrap(parent, time.Now())
	}
	if err != nil {
		store.Close()
		return nil, err
	}
	ctx, cancel := context.WithCancel(parent)
	a := &App{ctx: ctx, Engine: engine, store: store, cancel: cancel}
	a.Registry, err = monitor.StartRegistry(ctx, engine)
	if err != nil {
		cancel()
		store.Close()
		return nil, err
	}
	a.wg.Go(func() { engine.Run(ctx, func(err error) { log.Printf("Measurement failed: %v", err) }) })
	a.wg.Go(func() { engine.Watch.Run(ctx) })
	return a, nil
}
func IntegrationFlags(fs *flag.FlagSet) *integration.Config {
	c := new(integration.Config)
	fs.StringVar(&c.Listen, "api", "", "Device API listen IP:port (disabled by default)")
	fs.StringVar(&c.Devices, "api-devices", "", "Comma-separated telemetry sender IDs")
	fs.StringVar(&c.Cert, "api-cert", "", "Device API TLS certificate chain (PEM)")
	fs.StringVar(&c.KeyFile, "api-key-file", "", "Device API TLS private key file (PEM)")
	return c
}

func (a *App) StartIntegrations(c *integration.Config) error {
	hub, err := integration.New(a.Engine)
	if err != nil {
		return err
	}
	if err := hub.Start(a.ctx, &a.wg, *c); err != nil {
		return err
	}
	a.Integrations = hub
	return nil
}

func (a *App) Close() error {
	a.cancel()
	a.Registry.Close()
	a.wg.Wait()
	return a.store.Close()
}
