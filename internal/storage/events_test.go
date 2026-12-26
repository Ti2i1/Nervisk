package storage

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/Ti2i1/SteadyNet/internal/core"
)

func TestEventJournal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	e := core.Event{Time: 1234, Source: "192.0.2.3", Kind: "syslog", Severity: 3, Topic: "local7", Message: "Port Gi1 offline"}
	other := e
	other.Time += 62
	other.Kind = "trap"
	other.Severity = 5
	if err := db.AppendEvents([]core.Event{e, e, other}); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Events(t.Context(), "", 7, "")
	if err != nil || len(rows) != 2 || rows[0].Count != 1 || rows[1].Count != 2 {
		t.Fatal(err, rows)
	}
	rows, err = db.Events(t.Context(), "syslog", 4, "gi1")
	if err != nil || len(rows) != 1 || rows[0].Count != 2 {
		t.Fatal(err, rows)
	}
	if err := db.Prune(1250, 0); err != nil {
		t.Fatal(err)
	}
	rows, err = db.Events(t.Context(), "", 7, "")
	if err != nil || len(rows) != 1 || rows[0].Kind != "trap" {
		t.Fatal(err, rows)
	}
	if err := db.AppendEvents([]core.Event{other, {Time: 1300, Severity: 9}}); err == nil {
		t.Error("severity constraint")
	}
	rows, _ = db.Events(t.Context(), "", 7, "%")
	if len(rows) != 0 {
		t.Error("wildcard interpreted")
	}
	rows, _ = db.Events(t.Context(), "", 7, "")
	if rows[0].Count != 1 {
		t.Error("partial batch")
	}
}
func TestJournalLimit(t *testing.T) {
	db, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	batch := make([]core.Event, 205)
	for i := range batch {
		batch[i] = core.Event{Time: int64(800 + i), Kind: "syslog", Severity: 4, Message: fmt.Sprint(i)}
	}
	if err := db.AppendEvents(batch); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Events(t.Context(), "", 7, "")
	if err != nil || len(rows) != 201 || rows[0].Message != "204" {
		t.Fatal("limit/order", err, len(rows))
	}
}

func TestHistoricalTrapSearch(t *testing.T) {
	db, err := Open(":memory:")
	must(t, err)
	defer db.Close()
	trap := core.Event{Time: 300, Kind: "trap", Message: "Verbindung getrennt · ifIndex 7 · .1.3.6.1.6.3.1.1.5.3"}
	syslog := trap
	syslog.Kind = "syslog"
	must(t, db.AppendEvents([]core.Event{trap, syslog}))
	rows, err := db.Events(t.Context(), "", 7, "link down")
	must(t, err)
	if len(rows) != 1 || rows[0].Kind != "trap" || rows[0].Message != "Link down · ifIndex 7 · .1.3.6.1.6.3.1.1.5.3" {
		t.Fatal(rows)
	}
	rows, err = db.Events(t.Context(), "syslog", 7, "getrennt")
	must(t, err)
	if len(rows) != 1 || rows[0].Message != syslog.Message {
		t.Fatal(rows)
	}
}
