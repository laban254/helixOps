package output

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"helixops/internal/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSafeFilename(t *testing.T) {
	assert.Equal(t, "checkout-api", safeFilename("checkout-api"))
	assert.Equal(t, "unknown", safeFilename("../../.."))
	assert.NotContains(t, safeFilename("a/../../etc/passwd"), "/")
	assert.NotContains(t, safeFilename(`a\..\b`), `\`)
	assert.Len(t, safeFilename(string(make([]byte, 500))), len("unknown"))
	assert.LessOrEqual(t, len(safeFilename("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")), 64)
}

func TestReportStaysInsideOutputDir(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "reports")
	rep, err := NewMarkdownReporter(out)
	require.NoError(t, err)

	err = rep.Report(&models.AnalysisResult{
		ID:          "12345678-aaaa",
		ServiceName: "x/../../../escaped",
		AnalyzedAt:  time.Now(),
	})
	require.NoError(t, err)

	entries, err := os.ReadDir(out)
	require.NoError(t, err)
	require.Len(t, entries, 1)

	// nothing was written next to (outside) the reports directory
	outer, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, outer, 1)
}
