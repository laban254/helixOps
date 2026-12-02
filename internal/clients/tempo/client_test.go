package tempo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildQueries(t *testing.T) {
	assert.Equal(t, "{ resource.service.name = \"cart\" }", BuildServiceQuery("cart"))
	assert.Equal(t, "{ resource.service.name = \"login\" && duration > 500ms }", BuildSlowSpansQuery("login", 500))
	assert.Equal(t, "{ resource.service.name = \"checkout\" && status = \"error\" }", BuildErrorSpansQuery("checkout"))
}

func TestGetTracesByService(t *testing.T) {
	// Mock Tempo server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/search", r.URL.Path)
		assert.Contains(t, r.URL.RawQuery, "q=%7B+resource.service.name+%3D+%22test-service%22+%7D")

		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{
			"traces": [
				{"traceID": "trace-123"},
				{"traceID": "trace-456"}
			]
		}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, 5*time.Second, nil)
	traces, err := client.GetTracesByService(context.Background(), "test-service", time.Now().Add(-1*time.Hour), time.Now())

	require.NoError(t, err)
	assert.Len(t, traces, 2)
	assert.Equal(t, "trace-123", traces[0].TraceID)
	assert.Equal(t, "trace-456", traces[1].TraceID)
}

func TestGetTraceByID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/traces/abc-123", r.URL.Path)
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"traceID": "abc-123"}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, 5*time.Second, nil)
	trace, err := client.GetTraceByID(context.Background(), "abc-123")

	require.NoError(t, err)
	assert.NotNil(t, trace)
}

func TestSearchSlowSpansParsesTempoSearchResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"traces":[
			{"traceID":"t1","rootServiceName":"login","rootTraceName":"GET /login","startTimeUnixNano":"1700000000000000000","durationMs":900},
			{"traceID":"t2","rootServiceName":"login","rootTraceName":"GET /x","startTimeUnixNano":"1700000001000000000","durationMs":700,
			 "spanSets":[{"spans":[{"spanID":"s1","name":"db.query","startTimeUnixNano":"1700000001000000000","durationNanos":"650000000"}]}]}]}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, time.Second, nil)
	spans, err := c.SearchSlowSpans(context.Background(), "login", 500)
	if err != nil {
		t.Fatal(err)
	}
	if len(spans) != 2 || spans[0].DurationMs != 900 || spans[0].OperationName != "GET /login" ||
		spans[1].SpanID != "s1" || spans[1].DurationMs != 650 || spans[1].OperationName != "db.query" {
		t.Fatalf("unexpected spans: %+v", spans)
	}
}
