package control

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"
)

func TestDesktopFlags(t *testing.T) {
	dir := t.TempDir()
	launch, err := ParseLaunch([]string{"-port", "9731", "-data", dir, "-api", "127.0.0.1:0", "-no-web", "-profile", "small"})
	if err != nil {
		t.Fatal(err)
	}
	cmd, err := launch.command()
	if err != nil || !filepath.IsAbs(cmd.Path) || !slices.Equal(cmd.Args[1:], []string{"-data", dir, "-port", "0", "-api=127.0.0.1:0", "-no-web=true", "-port=9731", "-profile=small"}) {
		t.Fatal("unexpected service arguments", err)
	}
	for _, args := range [][]string{{"-unknown"}, {"-data"}, {"-attach-only", "-profile", "large"}, {"-attach-only", "-import", "x"}, {"-generate-key"}, {"userarg"}} {
		if _, err = ParseLaunch(args); err == nil {
			t.Fatal("accepted invalid arguments")
		}
	}
	only, err := ParseLaunch([]string{"-attach-only", "-data", dir})
	if err != nil || !errors.Is(only.Ensure(t.Context(), &Client{Dir: dir}), ErrUnavailable) {
		t.Fatal("attach started a service", err)
	}
}
