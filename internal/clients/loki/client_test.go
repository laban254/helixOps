package loki

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQueryParsesEpochNanosecondTimestamps(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/loki/api/v1/query_range", r.URL.Path)
		w.Write([]byte(`{"status":"success","data":{"resultType":"streams","result":[
			{"stream":{"service":"checkout","level":"error"},
			 "values":[["1700000000123456789","error: pool exhausted"],["not-a-time","skipped"]]}]}}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, 5*time.Second)
	logs, err := c.QueryErrorLogs(context.Background(), "checkout", time.Now().Add(-time.Hour), time.Now(), 10)
	require.NoError(t, err)
	require.Len(t, logs, 1)
	assert.Equal(t, "error: pool exhausted", logs[0].Message)
	assert.Equal(t, int64(1700000000123456789), logs[0].Timestamp.UnixNano())
}

func TestEscapeLabelValue(t *testing.T) {
	assert.Equal(t, `a\"b`, escapeLabelValue(`a"b`))
	assert.Equal(t, `a\\b`, escapeLabelValue(`a\b`))
	assert.NotContains(t, escapeLabelValue("a\nb"), "\n")
}
