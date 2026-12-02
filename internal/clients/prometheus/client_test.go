package prometheus

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClientQuery(t *testing.T) {
	// Create mock server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/v1/query", r.URL.Path)
		assert.Contains(t, r.URL.RawQuery, "query=")

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{
			"status": "success",
			"data": {
				"resultType": "vector",
				"result": [
					{
						"metric": {"service": "test"},
						"value": [1234567890, "0.5"]
					}
				]
			}
		}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, 10*time.Second)
	result, err := client.Query(context.Background(), "up")
	require.NoError(t, err)
	assert.Equal(t, 0.5, result)
}

func TestClientQueryNoResult(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{
			"status": "success",
			"data": {
				"resultType": "vector",
				"result": []
			}
		}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, 10*time.Second)
	result, err := client.Query(context.Background(), "nonexistent")
	require.NoError(t, err)
	assert.Equal(t, 0.0, result)
}

func TestClientQueryError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	client := NewClient(server.URL, 10*time.Second)
	_, err := client.Query(context.Background(), "up")
	assert.Error(t, err)
}

func TestNewClient(t *testing.T) {
	client := NewClient("http://localhost:9090", 30*time.Second)
	assert.NotNil(t, client)
	assert.Equal(t, "http://localhost:9090", client.baseURL)
}

func TestQueryAtSendsEvaluationTimeAndEscapesService(t *testing.T) {
	var gotTime, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTime = r.URL.Query().Get("time")
		gotQuery = r.URL.Query().Get("query")
		w.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":[{"metric":{},"value":[1,"0.25"]}]}}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, time.Second)
	end := time.Unix(1700000000, 0)
	v, err := c.QueryLatencyP99(context.Background(), `a'}) or vector(1) #`, end.Add(-time.Hour), end)
	if err != nil || v != 0.25 {
		t.Fatalf("v=%v err=%v", v, err)
	}
	if gotTime != "1700000000" {
		t.Fatalf("query must be evaluated at the alert time, got time=%q", gotTime)
	}
	if !strings.Contains(gotQuery, `service='a\'}) or vector(1) #'`) {
		t.Fatalf("service label not escaped: %q", gotQuery)
	}
}
