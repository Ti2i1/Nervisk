package storage

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestSingleOwner(t *testing.T) {
	if path := os.Getenv("SN_TEST_OWNER_CHILD"); path != "" {
		if _, err := Open(path); !errors.Is(err, ErrInUse) {
			t.Fatalf("expected owner conflict, got %v", err)
		}
		return
	}
	path := filepath.Join(t.TempDir(), "site #1.db")
	s, err := Open(path)
	must(t, err)
	defer s.Close()
	must(t, s.SetLimit("live", "port", 83, 1))
	if _, err = Open(path); !errors.Is(err, ErrInUse) {
		t.Fatalf("duplicate writer: %v", err)
	}
	child := exec.Command(os.Args[0], "-test.run=^TestSingleOwner$")
	child.Env = append(os.Environ(), "SN_TEST_OWNER_CHILD="+path)
	if out, err := child.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	must(t, s.Close())
	next, err := Open(path)
	must(t, err)
	defer next.Close()
	must(t, s.Close())
	if _, err = Open(path); !errors.Is(err, ErrInUse) {
		t.Fatalf("old close released new ownership: %v", err)
	}
	limits, err := next.Limits("live")
	must(t, err)
	if limits["port"] != 83 {
		t.Fatal("writer conflict affected configuration")
	}
}
