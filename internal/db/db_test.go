package db

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestDB(t *testing.T) *DB {
	t.Helper()
	d, err := New(SQLite, "", 0, "", "", "", "", filepath.Join(t.TempDir(), "helix.db"))
	require.NoError(t, err)
	require.NoError(t, d.Migrate())
	t.Cleanup(func() { d.Close() })
	return d
}

func TestIncidentLifecycleOnSQLite(t *testing.T) {
	d := newTestDB(t)
	started := time.Now().UTC().Add(-10 * time.Minute).Truncate(time.Second)

	require.NoError(t, d.CreateIncident(&Incident{
		ID: "inc-1", ServiceName: "checkout", AlertName: "HighLatency",
		Severity: "critical", StartedAt: started, RequestID: "req-1",
	}))

	open, err := d.FindOpenIncident("checkout", "HighLatency")
	require.NoError(t, err)
	require.NotNil(t, open)
	assert.Equal(t, "inc-1", open.ID)
	assert.WithinDuration(t, started, open.StartedAt, time.Second, "SQLite TEXT timestamps must round-trip")
	assert.Nil(t, open.ResolvedAt)

	none, err := d.FindOpenIncident("checkout", "OtherAlert")
	require.NoError(t, err)
	assert.Nil(t, none)

	require.NoError(t, d.ResolveIncident("inc-1", "pool exhausted", "# postmortem"))

	got, err := d.GetIncident("inc-1")
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "resolved", got.Status)
	require.NotNil(t, got.ResolvedAt)
	require.NotNil(t, got.RootCause)
	assert.Equal(t, "pool exhausted", *got.RootCause)

	resolved, err := d.ListIncidents("resolved")
	require.NoError(t, err)
	require.Len(t, resolved, 1)

	stillOpen, err := d.FindOpenIncident("checkout", "HighLatency")
	require.NoError(t, err)
	assert.Nil(t, stillOpen, "a resolved incident is no longer open")

	missing, err := d.GetIncident("nope")
	require.NoError(t, err)
	assert.Nil(t, missing)
}

func TestParseTimeString(t *testing.T) {
	for _, in := range []string{
		"2026-01-02T03:04:05Z",
		"2026-01-02 03:04:05",
		"2026-01-02 03:04:05.123456789 +0000 UTC",
		"2026-01-02 03:04:05.123456789 +0000 UTC m=+0.001",
	} {
		assert.False(t, parseTimeString(in).IsZero(), in)
	}
	assert.True(t, parseTimeString("garbage").IsZero())
}
