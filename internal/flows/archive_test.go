package flows

import (
	"context"
	"errors"
	"net/netip"
	"path/filepath"
	"testing"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/storage"
)

func TestArchiveRestartWithinMinute(t *testing.T) {
	file := filepath.Join(t.TempDir(), "flows.db")
	db, err := storage.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	c := new(Collector)
	now := time.Unix(700000, 0)
	minute := now.Unix() / 60
	c.receive(peer, v5Message(), now)
	c.receive(netip.AddrPortFrom(a4, 41), v5Message(), now.Add(-time.Minute))
	for range 2 {
		if err = c.Flush(t.Context(), db); err != nil {
			t.Fatal(err)
		}
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = storage.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	next := new(Collector)
	if err = next.Restore(t.Context(), db, now); err != nil {
		t.Fatal(err)
	}
	report, ok := next.Snapshot(now, 5, peer.Addr().String())
	if !ok || report.Total.Records != 1 || len(report.Sources) != 1 || report.Ports[0].Name != "TCP / 443" {
		t.Fatal("missing restored ranking", report)
	}
	next.receive(peer, v5Message(), now)
	if err = next.Flush(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	points, err := History(t.Context(), db, minute-1, minute, "")
	if err != nil || len(points) != 2 || points[0].Records != 1 || points[1].Records != 2 {
		t.Fatal(points, err)
	}
	if err = db.PruneFlows(t.Context(), minute+60); err != nil {
		t.Fatal(err)
	}
	hot := new(Collector)
	if err = hot.Restore(t.Context(), db, now); err != nil {
		t.Fatal(err)
	}
	report, _ = hot.Snapshot(now, 5, "")
	if report.Total.Records != 0 {
		t.Fatal("detail not expired")
	}
	points, err = History(t.Context(), db, minute-1, minute, peer.Addr().String())
	if err != nil || len(points) != 1 || points[0].Records != 2 {
		t.Fatal(points, err)
	}
	if err = db.PruneFlows(t.Context(), minute+24*60); err != nil {
		t.Fatal(err)
	}
	points, err = History(t.Context(), db, minute-1, minute, "")
	if err != nil || len(points) != 0 {
		t.Fatal("archive retention", points, err)
	}
}

type intercept struct {
	Archive
	save func()
	fail bool
}

func (i intercept) SaveFlowMinute(ctx context.Context, minute int64, summary, detail []byte) error {
	if i.fail {
		return errors.New("write blocked")
	}
	i.save()
	return i.Archive.SaveFlowMinute(ctx, minute, summary, detail)
}

func TestFlushRetryAndConcurrentArrival(t *testing.T) {
	db, err := storage.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	c := new(Collector)
	now := time.Unix(700000, 0)
	c.receive(peer, v5Message(), now)
	if c.Flush(t.Context(), intercept{Archive: db, fail: true}) == nil {
		t.Fatal("silent write rejection")
	}
	if err = c.Flush(t.Context(), intercept{Archive: db, save: func() { c.receive(peer, v5Message(), now) }}); err != nil {
		t.Fatal(err)
	}
	if err = c.Flush(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	points, err := History(t.Context(), db, now.Unix()/60, now.Unix()/60, "")
	if err != nil || len(points) != 1 || points[0].Records != 2 {
		t.Fatal("lost concurrent arrival", points, err)
	}
	if failures, unsaved := c.ArchiveStats(); failures != 1 || unsaved != 0 {
		t.Fatal("incorrect write counters")
	}
	if _, err = History(t.Context(), db, 0, 1440, ""); err == nil {
		t.Fatal("unbounded range")
	}
	if err = db.SaveFlowMinute(t.Context(), now.Unix()/60, []byte("{}"), []byte("[]")); err != nil {
		t.Fatal(err)
	}
	if err = c.Restore(t.Context(), db, now); err == nil {
		t.Fatal("accepted corrupt archive")
	}
}
