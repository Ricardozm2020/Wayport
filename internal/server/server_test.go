package server

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Ricardozm2020/wayport/internal/adapter"
	"github.com/Ricardozm2020/wayport/internal/catalog"
	"github.com/Ricardozm2020/wayport/internal/keys"
	"github.com/Ricardozm2020/wayport/internal/usage"
)

// echo is a fake adapter that replies with the last user message.
type echo struct{}

func (echo) Name() string { return "echo" }
func (echo) Invoke(_ context.Context, _ catalog.Capability, r adapter.Request) (*adapter.Response, error) {
	return &adapter.Response{Text: "echo: " + adapter.LastUserMessage(r.Messages), UpstreamSessionID: "up-1", Usage: adapter.Usage{PromptTokens: 1, CompletionTokens: 2}}, nil
}
func (echo) Stream(ctx context.Context, cp catalog.Capability, r adapter.Request) (<-chan adapter.Chunk, error) {
	ch := make(chan adapter.Chunk, 3)
	ch <- adapter.Chunk{Delta: "ec"}
	ch <- adapter.Chunk{Delta: "ho"}
	ch <- adapter.Chunk{Done: true, Usage: &adapter.Usage{CompletionTokens: 2}}
	close(ch)
	return ch, nil
}

func newTestServer(t *testing.T) (*httptest.Server, *usage.MemoryStore) {
	t.Helper()
	cat := catalog.New()
	_ = cat.Register(catalog.Capability{ID: "summarize", Name: "Summarizer", Description: "Summarizes text", Adapter: "echo"})
	_ = cat.Register(catalog.Capability{ID: "secret", Adapter: "echo"})
	_ = cat.Register(catalog.Capability{ID: "later", Adapter: "a2a-stub"})
	ks, err := keys.NewStore([]keys.Consumer{
		{ID: "app", KeySHA256: keys.Hash("k-app"), Capabilities: []string{"summarize", "later"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	store := usage.NewMemoryStore(0)
	s := &Server{Catalog: cat, Adapters: adapter.NewRegistry(echo{}, stub{}), Keys: ks, Usage: store, AdminKey: "admin"}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts, store
}

type stub struct{}

func (stub) Name() string { return "a2a-stub" }
func (stub) Invoke(context.Context, catalog.Capability, adapter.Request) (*adapter.Response, error) {
	return nil, adapter.ErrNotImplemented
}
func (stub) Stream(context.Context, catalog.Capability, adapter.Request) (<-chan adapter.Chunk, error) {
	return nil, adapter.ErrNotImplemented
}

func do(t *testing.T, method, url, key, body string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func decode(t *testing.T, r *http.Response) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestOpenAIChatCompletion(t *testing.T) {
	ts, store := newTestServer(t)
	resp := do(t, "POST", ts.URL+"/v1/chat/completions", "k-app", `{"model":"summarize","messages":[{"role":"user","content":"hi"}]}`)
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if resp.Header.Get(SessionHeader) != "up-1" {
		t.Fatalf("session header = %q", resp.Header.Get(SessionHeader))
	}
	m := decode(t, resp)
	msg := m["choices"].([]any)[0].(map[string]any)["message"].(map[string]any)
	if msg["content"] != "echo: hi" {
		t.Fatalf("content = %v", msg["content"])
	}
	sum := store.Summary(time.Time{})
	if sum.TotalCalls != 1 || sum.ByConsumer[0].Key != "app" {
		t.Fatalf("usage = %+v", sum)
	}
}

func TestOpenAIStream(t *testing.T) {
	ts, _ := newTestServer(t)
	resp := do(t, "POST", ts.URL+"/v1/chat/completions", "k-app", `{"model":"summarize","stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	var text strings.Builder
	sawDone := false
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		line, ok := strings.CutPrefix(sc.Text(), "data: ")
		if !ok {
			continue
		}
		if line == "[DONE]" {
			sawDone = true
			break
		}
		var c struct {
			Choices []struct {
				Delta struct{ Content string } `json:"delta"`
			} `json:"choices"`
		}
		_ = json.Unmarshal([]byte(line), &c)
		if len(c.Choices) > 0 {
			text.WriteString(c.Choices[0].Delta.Content)
		}
	}
	if text.String() != "echo" || !sawDone {
		t.Fatalf("text=%q done=%v", text.String(), sawDone)
	}
}

func TestAccessControl(t *testing.T) {
	ts, _ := newTestServer(t)
	if r := do(t, "POST", ts.URL+"/v1/chat/completions", "", `{"model":"summarize"}`); r.StatusCode != 401 {
		t.Fatalf("no key: %d", r.StatusCode)
	}
	if r := do(t, "POST", ts.URL+"/v1/chat/completions", "k-app", `{"model":"secret"}`); r.StatusCode != 404 {
		t.Fatalf("hidden capability: %d", r.StatusCode)
	}
	m := decode(t, do(t, "GET", ts.URL+"/v1/capabilities", "k-app", ""))
	if n := len(m["data"].([]any)); n != 2 {
		t.Fatalf("visible capabilities = %d", n)
	}
	m = decode(t, do(t, "GET", ts.URL+"/v1/models", "k-app", ""))
	if n := len(m["data"].([]any)); n != 2 {
		t.Fatalf("models = %d", n)
	}
}

func TestRESTInvokeAndNotImplemented(t *testing.T) {
	ts, _ := newTestServer(t)
	m := decode(t, do(t, "POST", ts.URL+"/v1/capabilities/summarize/invoke", "k-app", `{"messages":[{"role":"user","content":"x"}]}`))
	if m["result"].(map[string]any)["text"] != "echo: x" {
		t.Fatalf("result = %v", m)
	}
	if r := do(t, "POST", ts.URL+"/v1/capabilities/later/invoke", "k-app", `{}`); r.StatusCode != 501 {
		t.Fatalf("stub status = %d", r.StatusCode)
	}
}

func TestRESTStream(t *testing.T) {
	ts, _ := newTestServer(t)
	resp := do(t, "POST", ts.URL+"/v1/capabilities/summarize/invoke", "k-app", `{"stream":true}`)
	b := new(strings.Builder)
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		b.WriteString(sc.Text() + "\n")
	}
	out := b.String()
	if !strings.Contains(out, `event: delta`) || !strings.Contains(out, `"text":"ho"`) || !strings.Contains(out, "event: done") {
		t.Fatalf("stream = %s", out)
	}
}

func TestAgentCard(t *testing.T) {
	ts, _ := newTestServer(t)
	m := decode(t, do(t, "GET", ts.URL+"/a2a/summarize/.well-known/agent-card.json", "k-app", ""))
	if m["name"] != "Summarizer" || !strings.HasSuffix(m["url"].(string), "/a2a/summarize") {
		t.Fatalf("card = %v", m)
	}
}

func TestAdminUsage(t *testing.T) {
	ts, _ := newTestServer(t)
	do(t, "POST", ts.URL+"/v1/capabilities/summarize/invoke", "k-app", `{}`)
	if r := do(t, "GET", ts.URL+"/admin/usage", "k-app", ""); r.StatusCode != 401 {
		t.Fatalf("consumer key on admin: %d", r.StatusCode)
	}
	m := decode(t, do(t, "GET", ts.URL+"/admin/usage?since=1h", "admin", ""))
	if m["total_calls"].(float64) != 1 {
		t.Fatalf("usage = %v", m)
	}
}
