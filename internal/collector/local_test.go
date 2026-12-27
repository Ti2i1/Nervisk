package collector

import (
	"testing"
	"time"
)

func BenchmarkLocal(b *testing.B) {
	ctx := b.Context()
	for b.Loop() {
		_ = Local(ctx, time.Now())
	}
}
