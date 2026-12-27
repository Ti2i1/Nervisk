package application

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Ti2i1/SteadyNet/internal/storage"
)

func TestBackupsAndAdministrativeRequests(t *testing.T) {
	dir := t.TempDir()
	a, err := Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = a.Backup(ctx); err == nil {
		t.Fatal("cancelled backup succeeded")
	}
	path, err := a.Backup(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(path) != filepath.Join(dir, "backups") {
		t.Fatal("backup location")
	}
	second, err := a.Backup(t.Context())
	if err != nil || path == second {
		t.Fatal("second snapshot", err)
	}
	if err = storage.Restore(t.Context(), path, filepath.Join(dir, "recovered")); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(dir, "recovered", "control.json")); !os.IsNotExist(err) {
		t.Fatal("restored a session")
	}
	a.RecordStop(t.Context())
	entries, err := a.store.Audit("live")
	if err != nil || len(entries) < 3 || entries[0].Action != "stop" || entries[1].Action != "backup" {
		t.Fatal("administrative audit", err)
	}
	if a.store.Admin(t.Context(), "unknown") == nil {
		t.Fatal("unapproved audit action")
	}
}
