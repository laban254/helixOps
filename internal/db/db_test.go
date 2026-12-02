package db

import (
	"path/filepath"
	"testing"
	"time"
)

func newSQLite(t *testing.T) *DB {
	t.Helper()
	d, err := New(SQLite, "", 0, "", "", "", "", filepath.Join(t.TempDir(), "h.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Migrate(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func TestSQLiteIncidentRoundTripAndResolve(t *testing.T) {
	d := newSQLite(t)
	started := time.Date(2026, 1, 2, 3, 4, 5, 123456789, time.UTC)
	if err := d.CreateIncident(&Incident{ID: "inc-1", ServiceName: "checkout", AlertName: "HighLatency", Severity: "critical", StartedAt: started, RequestID: "r1"}); err != nil {
		t.Fatal(err)
	}

	got, err := d.GetIncident("inc-1")
	if err != nil || got == nil {
		t.Fatalf("GetIncident: %v %v", got, err)
	}
	if !got.StartedAt.Equal(started) || got.Status != "open" || got.ResolvedAt != nil {
		t.Fatalf("bad round trip: %+v", got)
	}

	id, err := d.FindOpenIncident("checkout", "HighLatency")
	if err != nil || id != "inc-1" {
		t.Fatalf("FindOpenIncident = %q, %v", id, err)
	}
	if err := d.ResolveIncident(id, "pool exhausted", "summary"); err != nil {
		t.Fatal(err)
	}
	got, _ = d.GetIncident("inc-1")
	if got.Status != "resolved" || got.ResolvedAt == nil || got.RootCause == nil || *got.RootCause != "pool exhausted" {
		t.Fatalf("not resolved: %+v", got)
	}
	if id, _ := d.FindOpenIncident("checkout", "HighLatency"); id != "" {
		t.Fatalf("resolved incident still found open: %q", id)
	}

	list, err := d.ListIncidents("resolved")
	if err != nil || len(list) != 1 {
		t.Fatalf("ListIncidents: %v %v", list, err)
	}
}

func TestParseDBTimeAcceptsDriverFormats(t *testing.T) {
	for _, s := range []string{"2026-01-02T03:04:05Z", "2026-01-02 03:04:05", "2026-01-02 03:04:05.5 +0000 UTC", "2026-01-02T03:04:05.123456789Z"} {
		if _, err := parseDBTime(s); err != nil {
			t.Errorf("%q: %v", s, err)
		}
	}
	if _, err := parseDBTime("garbage"); err == nil {
		t.Error("expected error")
	}
}
