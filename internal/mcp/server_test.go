package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"helixops/internal/clients/loki"
	"helixops/internal/config"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func req(args map[string]interface{}) mcp.CallToolRequest {
	r := mcp.CallToolRequest{}
	r.Params.Arguments = args
	return r
}

func text(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	require.NotEmpty(t, res.Content)
	tc, ok := res.Content[0].(mcp.TextContent)
	require.True(t, ok)
	return tc.Text
}

func TestSearchLogsReturnsLokiLines(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"status":"success","data":{"result":[{"stream":{"service":"checkout"},"values":[["1700000000000000000","error: pool exhausted"]]}]}}`))
	}))
	defer srv.Close()

	s := New(&config.Config{}, nil, nil, loki.NewClient(srv.URL, 5*time.Second))
	res, err := s.HandleSearchLogs(context.Background(), req(map[string]interface{}{"service_name": "checkout"}))
	require.NoError(t, err)
	assert.False(t, res.IsError)
	assert.Contains(t, text(t, res), "pool exhausted")
}

func TestToolsRejectMissingArgumentsWithoutPanicking(t *testing.T) {
	s := New(&config.Config{}, nil, nil, nil)
	for _, call := range []func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error){
		s.HandleAnalyzeAlert, s.HandleGetServiceMetrics, s.HandleSearchLogs, s.HandleGetRecentCommits,
	} {
		require.NotPanics(t, func() {
			res, err := call(context.Background(), req(map[string]interface{}{}))
			require.NoError(t, err)
			assert.True(t, res.IsError)
		})
	}
}

func TestSearchLogsWithoutLokiIsAnError(t *testing.T) {
	s := New(&config.Config{}, nil, nil, nil)
	res, err := s.HandleSearchLogs(context.Background(), req(map[string]interface{}{"service_name": "x"}))
	require.NoError(t, err)
	assert.True(t, res.IsError)
}
