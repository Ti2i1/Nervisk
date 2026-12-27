package application

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

// Backup publishes a checked standalone snapshot. The caller cannot choose
// a path on the service host. A launch key, TLS key or credential is never
// included in the backup.
func (a *App) Backup(ctx context.Context) (string, error) {
	dir := filepath.Join(a.dir, "backups")
	if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return "", err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("invalid backup directory")
	}
	if err = a.store.CheckSpace(); err != nil {
		return "", err
	}
	if err = a.Engine.FlushFlows(ctx); err != nil {
		return "", err
	}
	if err = a.store.Admin(ctx, "backup"); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "metrics-"+time.Now().UTC().Format("20060102T150405Z")+"-"+rand.Text()[:10]+".db")
	if err = a.store.Backup(ctx, path); err != nil {
		return "", err
	}
	return path, nil
}

func (a *App) RecordStop(ctx context.Context) {
	if a.store.Admin(ctx, "stop") != nil {
		// A full disk must not prevent a graceful shutdown.
		slog.Warn("could not record the local shutdown request")
	}
}
