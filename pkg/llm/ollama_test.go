package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOllamaSendsStreamFalse(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&body)
		w.Write([]byte(`{"response":"ok","done":true}`))
	}))
	defer srv.Close()

	p, _ := NewOllamaProvider(srv.URL, "m", 0.2)
	if _, err := p.Analyze(context.Background(), "hi"); err != nil {
		t.Fatal(err)
	}
	if v, ok := body["stream"]; !ok || v != false {
		t.Fatalf("stream:false must be sent explicitly, got %v", body["stream"])
	}
	opts, _ := body["options"].(map[string]any)
	if opts["temperature"] != 0.2 {
		t.Fatalf("temperature must be under options, got %v", body)
	}
}
