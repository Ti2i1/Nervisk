package control

import (
	"errors"
	"testing"
)

func TestWebviewSurface(t *testing.T) {
	client := &Client{Dir: t.TempDir()}
	for _, route := range []string{"stop", "backup", "ticket", "session", "../stop", "state", "watch/check?x=1", "targets/../stop"} {
		if _, err := client.Console(t.Context(), "POST", route, "{}"); err == nil || errors.Is(err, ErrUnavailable) {
			t.Fatalf("passed %s to transport", route)
		}
	}
	if _, err := client.Console(t.Context(), "GET", "state?mode=demo", ""); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	if _, err := client.Console(t.Context(), "POST", "watch/check", "{}"); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}
