package main

import (
	"bytes"
	"errors"
	"testing"

	"github.com/Ti2i1/SteadyNet/internal/control"
)

func TestStrictArguments(t *testing.T) {
	var out bytes.Buffer
	for _, args := range [][]string{{}, {"unknown"}, {"stop", "x"}, {"open", "--other"}, {"backup", "path"}, {"restore", "file"}, {"status", "-data", "abc"}, {"start", "--invalid"}} {
		if run(t.Context(), args, &out) == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	if err := run(t.Context(), []string{"-data", t.TempDir(), "status"}, &out); !errors.Is(err, control.ErrUnavailable) {
		t.Fatal(err)
	}
	if err := run(t.Context(), []string{"--help"}, &out); err != nil || out.Len() == 0 {
		t.Fatal(err)
	}
}
