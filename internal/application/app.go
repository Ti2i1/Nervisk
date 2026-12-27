// Package application owns the service lifecycle and the sole writable database.
package application

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/integration"
	"github.com/Ti2i1/SteadyNet/internal/monitor"
	"github.com/Ti2i1/SteadyNet/internal/storage"
)

type App struct {
	dir          string
	ctx          context.Context
	Engine       *monitor.Engine
	Integrations *integration.Hub
	Registry     *monitor.Registry
	store        *storage.Store
	cancel       context.CancelFunc
	wg           sync.WaitGroup
}

func Open(parent context.Context, dir string) (*App, error) {
	opts, _ := Profile("standard")
	return OpenWithOptions(parent, dir, opts)
}

func OpenWithOptions(parent context.Context, dir string, opts Options) (*App, error) {
	if err := opts.Poll.Validate(); err != nil {
		return nil, err
	}
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return nil, err
		}
		dir = filepath.Join(base, "SteadyNet")
	}
	store, err := storage.OpenWithBudget(filepath.Join(dir, "metrics.db"), opts.Storage)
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
	a := &App{dir: dir, ctx: ctx, Engine: engine, store: store, cancel: cancel}
	a.Registry, err = monitor.StartRegistryWithConfig(ctx, engine, opts.Poll)
	if err != nil {
		cancel()
		store.Close()
		return nil, err
	}
	a.wg.Go(func() {
		var failures uint64
		engine.Run(ctx, func(err error) {
			failures++
			if failures == 1 || failures%60 == 0 {
				slog.Error("monitor maintenance or sampling failure", "low_space", errors.Is(err, storage.ErrLowSpace), "failures", failures)
			}
		})
	})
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
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	err := a.Engine.FlushFlows(ctx)
	return errors.Join(err, a.store.Close())
}
