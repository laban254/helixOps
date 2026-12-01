package loki

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestQueryParsesNanosecondTimestamps(t *testing.T) {
	var gotStart, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotStart = r.URL.Query().Get("start")
		gotQuery = r.URL.Query().Get("query")
		w.Write([]byte(`{"status":"success","data":{"resultType":"streams","result":[{"stream":{"service":"api","level":"error"},"values":[["1700000000123456789","boom"]]}]}}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, time.Second)
	now := time.Unix(1700000100, 0)
	logs, err := c.QueryErrorLogs(context.Background(), `a"b`, now.Add(-time.Minute), now, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) != 1 || logs[0].Message != "boom" {
		t.Fatalf("want 1 log 'boom', got %+v", logs)
	}
	if logs[0].Timestamp.UnixNano() != 1700000000123456789 {
		t.Fatalf("bad timestamp %v", logs[0].Timestamp)
	}
	if strings.Contains(gotStart, "T") {
		t.Fatalf("start should be epoch ns, got %q", gotStart)
	}
	if !strings.Contains(gotQuery, `a\"b`) {
		t.Fatalf("service label not escaped: %q", gotQuery)
	}
}
