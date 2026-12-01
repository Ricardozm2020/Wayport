package httpsse

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Ricardozm2020/wayport/internal/adapter"
	"github.com/Ricardozm2020/wayport/internal/catalog"
)

func TestInvokeWithMapping(t *testing.T) {
	t.Setenv("AGENT_KEY", "k1")
	var got map[string]any
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/run" || r.Header.Get("X-Key") != "k1" {
			t.Errorf("path=%s key=%q", r.URL.Path, r.Header.Get("X-Key"))
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		fmt.Fprint(w, `{"result":{"text":"done"},"sid":"s-1"}`)
	}))
	defer up.Close()
	cp := catalog.Capability{ID: "x", Adapter: "http-sse", Endpoint: up.URL, Options: map[string]string{
		"path": "/run", "query_field": "prompt", "inputs_field": "params",
		"response_field": "result.text", "session_response_field": "sid",
		"api_key_env": "AGENT_KEY", "auth_header": "X-Key", "auth_prefix": "",
	}}
	resp, err := New().Invoke(context.Background(), cp, adapter.Request{
		Messages: []adapter.Message{{Role: "user", Content: "go"}}, Inputs: map[string]any{"n": 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Text != "done" || resp.UpstreamSessionID != "s-1" {
		t.Fatalf("resp = %+v", resp)
	}
	if got["prompt"] != "go" || got["params"].(map[string]any)["n"].(float64) != 1 {
		t.Fatalf("body = %v", got)
	}
}

func TestStream(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["stream"] != true {
			t.Errorf("stream flag missing: %v", body)
		}
		fmt.Fprint(w, "data: {\"delta\":\"a\"}\n\ndata: {\"delta\":\"b\"}\n\ndata: [DONE]\n\ndata: {\"delta\":\"ignored\"}\n\n")
	}))
	defer up.Close()
	cp := catalog.Capability{ID: "x", Adapter: "http-sse", Endpoint: up.URL, Options: map[string]string{"stream": "true"}}
	ch, err := New().Stream(context.Background(), cp, adapter.Request{})
	if err != nil {
		t.Fatal(err)
	}
	text, done := "", false
	for c := range ch {
		text += c.Delta
		done = done || c.Done
	}
	if text != "ab" || !done {
		t.Fatalf("text=%q done=%v", text, done)
	}
}

func TestLookup(t *testing.T) {
	var v any
	_ = json.Unmarshal([]byte(`{"a":{"b":{"c":"x"}}}`), &v)
	if got, ok := Lookup(v, "a.b.c"); !ok || got != "x" {
		t.Fatalf("got %v %v", got, ok)
	}
	if _, ok := Lookup(v, "a.z"); ok {
		t.Fatal("expected miss")
	}
}
