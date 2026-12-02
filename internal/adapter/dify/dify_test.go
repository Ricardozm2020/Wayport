package dify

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

func TestInvokeChat(t *testing.T) {
	t.Setenv("DIFY_KEY", "app-123")
	var got map[string]any
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat-messages" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer app-123" {
			t.Errorf("auth = %q", r.Header.Get("Authorization"))
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		fmt.Fprint(w, `{"answer":"hi there","conversation_id":"conv-9","metadata":{"usage":{"prompt_tokens":3,"completion_tokens":2}}}`)
	}))
	defer up.Close()

	cp := catalog.Capability{ID: "c", Adapter: "dify", Endpoint: up.URL + "/v1", Options: map[string]string{"api_key_env": "DIFY_KEY"}}
	resp, err := New().Invoke(context.Background(), cp, adapter.Request{
		Messages:  []adapter.Message{{Role: "user", Content: "first"}, {Role: "assistant", Content: "x"}, {Role: "user", Content: "hello"}},
		SessionID: "conv-9", User: "team-a",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Text != "hi there" || resp.UpstreamSessionID != "conv-9" || resp.Usage.CompletionTokens != 2 {
		t.Fatalf("resp = %+v", resp)
	}
	if got["query"] != "hello" || got["conversation_id"] != "conv-9" || got["response_mode"] != "blocking" || got["user"] != "team-a" {
		t.Fatalf("request body = %v", got)
	}
}

func TestInvokeWorkflow(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/workflows/run" {
			t.Errorf("path = %s", r.URL.Path)
		}
		fmt.Fprint(w, `{"data":{"status":"succeeded","outputs":{"text":"report ready","score":7}}}`)
	}))
	defer up.Close()
	cp := catalog.Capability{ID: "w", Adapter: "dify", Endpoint: up.URL, Options: map[string]string{"mode": "workflow"}}
	resp, err := New().Invoke(context.Background(), cp, adapter.Request{Inputs: map[string]any{"city": "Beijing"}})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Text != "report ready" || resp.Outputs["score"].(float64) != 7 {
		t.Fatalf("resp = %+v", resp)
	}
}

func TestWorkflowFailure(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":{"status":"failed","error":"boom"}}`)
	}))
	defer up.Close()
	cp := catalog.Capability{ID: "w", Adapter: "dify", Endpoint: up.URL, Options: map[string]string{"mode": "workflow"}}
	if _, err := New().Invoke(context.Background(), cp, adapter.Request{}); err == nil {
		t.Fatal("expected error")
	}
}

func TestStreamChat(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"event\":\"message\",\"answer\":\"Hel\"}\n\n")
		fmt.Fprint(w, "data: {\"event\":\"ping\"}\n\n")
		fmt.Fprint(w, "data: {\"event\":\"agent_message\",\"answer\":\"lo\"}\n\n")
		fmt.Fprint(w, "data: {\"event\":\"message_end\",\"metadata\":{\"usage\":{\"prompt_tokens\":1,\"completion_tokens\":2}}}\n\n")
	}))
	defer up.Close()
	cp := catalog.Capability{ID: "c", Adapter: "dify", Endpoint: up.URL}
	ch, err := New().Stream(context.Background(), cp, adapter.Request{Messages: []adapter.Message{{Role: "user", Content: "hi"}}})
	if err != nil {
		t.Fatal(err)
	}
	text, done := "", false
	for c := range ch {
		if c.Err != nil {
			t.Fatal(c.Err)
		}
		text += c.Delta
		if c.Done {
			done = true
			if c.Usage == nil || c.Usage.CompletionTokens != 2 {
				t.Fatalf("usage = %+v", c.Usage)
			}
		}
	}
	if text != "Hello" || !done {
		t.Fatalf("text = %q done = %v", text, done)
	}
}

func TestUpstreamError(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"code":"invalid_param"}`, http.StatusBadRequest)
	}))
	defer up.Close()
	cp := catalog.Capability{ID: "c", Adapter: "dify", Endpoint: up.URL}
	if _, err := New().Invoke(context.Background(), cp, adapter.Request{}); err == nil {
		t.Fatal("expected error")
	}
}

func TestAgentFinalMessagePreservesNewText(t *testing.T) {
	for _, tc := range []struct{ name, final, want string }{
		{"full answer", "blue", "blue"},
		{"full answer with suffix", "blue\n", "blue\n"},
		{"independent delta", " sky", "blue sky"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				for _, event := range []map[string]string{{"event": "agent_message", "answer": "blue"}, {"event": "message", "answer": tc.final}, {"event": "message_end"}} {
					data, err := json.Marshal(event)
					if err != nil {
						t.Error(err)
						return
					}
					fmt.Fprintf(w, "data: %s\n\n", data)
				}
			}))
			defer up.Close()
			cp := catalog.Capability{ID: "chat", Adapter: "dify", Endpoint: up.URL}
			stream, err := New().Stream(context.Background(), cp, adapter.Request{})
			if err != nil {
				t.Fatal(err)
			}
			var text string
			for c := range stream {
				if c.Err != nil {
					t.Fatal(c.Err)
				}
				text += c.Delta
			}
			if text != tc.want {
				t.Fatalf("got %q, want %q", text, tc.want)
			}
		})
	}
}
