// Package application owns the lifecycle common to the native and service binaries.
package application

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/monitor"
	"github.com/Ti2i1/SteadyNet/internal/storage"
)

type App struct {
	ctx      context.Context
	Engine   *monitor.Engine
	Registry *monitor.Registry
	store    *storage.Store
	cancel   context.CancelFunc
	wg       sync.WaitGroup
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
func (a *App) Close() error {
	a.cancel()
	a.Registry.Close()
	a.wg.Wait()
	return a.store.Close()
}
