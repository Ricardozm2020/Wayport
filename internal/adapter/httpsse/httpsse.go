// Package httpsse adapts any in-house agent that speaks plain HTTP JSON, with
// optional server-sent-event streaming, using field mappings from config
// instead of code.
//
// Capability options (all optional):
//
//	path:           appended to the endpoint (default "")
//	query_field:    request field for the user's message (default "query")
//	session_field:  request field for the session id (default "session_id")
//	inputs_field:   request field for structured inputs; "" merges them into the body (default "")
//	response_field: dot path to the answer in the JSON response (default "answer")
//	session_response_field: dot path to the upstream session id (default "session_id")
//	stream:         "true" to call the upstream in SSE mode
//	stream_flag:    request field set to true when streaming (default "stream")
//	delta_field:    dot path to the text delta in each SSE data JSON (default "delta")
//	done_marker:    SSE data value that ends the stream (default "[DONE]")
//	api_key_env:    env var holding the upstream key
//	auth_header:    header for the key (default "Authorization")
//	auth_prefix:    prefix before the key (default "Bearer ")
package httpsse

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/Ricardozm2020/wayport/internal/adapter"
	"github.com/Ricardozm2020/wayport/internal/catalog"
)

// Adapter is the generic HTTP / SSE adapter.
type Adapter struct {
	Client *http.Client
}

// New returns an adapter using http.DefaultClient.
func New() *Adapter { return &Adapter{Client: http.DefaultClient} }

// Name implements adapter.Adapter.
func (a *Adapter) Name() string { return "http-sse" }

func opt(cp catalog.Capability, key, def string) string {
	if v, ok := cp.Options[key]; ok {
		return v
	}
	return def
}

// Lookup returns the value at a dot-separated path inside decoded JSON.
func Lookup(v any, path string) (any, bool) {
	if path == "" {
		return v, true
	}
	for _, part := range strings.Split(path, ".") {
		m, ok := v.(map[string]any)
		if !ok {
			return nil, false
		}
		if v, ok = m[part]; !ok {
			return nil, false
		}
	}
	return v, true
}

func lookupString(v any, path string) string {
	x, ok := Lookup(v, path)
	if !ok || x == nil {
		return ""
	}
	if s, ok := x.(string); ok {
		return s
	}
	b, _ := json.Marshal(x)
	return string(b)
}

func (a *Adapter) build(ctx context.Context, cp catalog.Capability, req adapter.Request, stream bool) (*http.Request, error) {
	body := map[string]any{}
	if f := opt(cp, "inputs_field", ""); f != "" {
		body[f] = req.Inputs
	} else {
		for k, v := range req.Inputs {
			body[k] = v
		}
	}
	if q := adapter.LastUserMessage(req.Messages); q != "" {
		body[opt(cp, "query_field", "query")] = q
	}
	if req.SessionID != "" {
		body[opt(cp, "session_field", "session_id")] = req.SessionID
	}
	if req.User != "" {
		body["user"] = req.User
	}
	if stream {
		body[opt(cp, "stream_flag", "stream")] = true
	}
	buf, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	url := strings.TrimRight(cp.Endpoint, "/") + opt(cp, "path", "")
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	hr.Header.Set("Content-Type", "application/json")
	if stream {
		hr.Header.Set("Accept", "text/event-stream")
	}
	if env := opt(cp, "api_key_env", ""); env != "" {
		hr.Header.Set(opt(cp, "auth_header", "Authorization"), opt(cp, "auth_prefix", "Bearer ")+os.Getenv(env))
	}
	return hr, nil
}

func (a *Adapter) do(hr *http.Request) (*http.Response, error) {
	resp, err := a.Client.Do(hr)
	if err != nil {
		return nil, fmt.Errorf("http-sse: %w", err)
	}
	if resp.StatusCode >= 300 {
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("http-sse: upstream status %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return resp, nil
}

// Invoke implements adapter.Adapter.
func (a *Adapter) Invoke(ctx context.Context, cp catalog.Capability, req adapter.Request) (*adapter.Response, error) {
	hr, err := a.build(ctx, cp, req, false)
	if err != nil {
		return nil, err
	}
	resp, err := a.do(hr)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var decoded any
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		return nil, fmt.Errorf("http-sse: decode response: %w", err)
	}
	out := &adapter.Response{
		Text:              lookupString(decoded, opt(cp, "response_field", "answer")),
		UpstreamSessionID: lookupString(decoded, opt(cp, "session_response_field", "session_id")),
	}
	if m, ok := decoded.(map[string]any); ok {
		out.Outputs = m
	}
	return out, nil
}

// Stream implements adapter.Adapter.
func (a *Adapter) Stream(ctx context.Context, cp catalog.Capability, req adapter.Request) (<-chan adapter.Chunk, error) {
	if opt(cp, "stream", "") != "true" {
		return adapter.StreamFromInvoke(ctx, a, cp, req)
	}
	hr, err := a.build(ctx, cp, req, true)
	if err != nil {
		return nil, err
	}
	resp, err := a.do(hr)
	if err != nil {
		return nil, err
	}
	deltaPath := opt(cp, "delta_field", "delta")
	doneMarker := opt(cp, "done_marker", "[DONE]")
	ch := make(chan adapter.Chunk)
	go func() {
		defer close(ch)
		defer resp.Body.Close()
		stopped := false
		err := adapter.ReadSSE(resp.Body, func(ev adapter.SSEEvent) bool {
			if ev.Data == doneMarker {
				return false
			}
			var decoded any
			delta := ev.Data
			if json.Unmarshal([]byte(ev.Data), &decoded) == nil {
				delta = lookupString(decoded, deltaPath)
			}
			if delta != "" && !adapter.Send(ctx, ch, adapter.Chunk{Delta: delta}) {
				stopped = true
				return false
			}
			return true
		})
		if stopped {
			return
		}
		if err != nil {
			adapter.Send(ctx, ch, adapter.Chunk{Err: err})
			return
		}
		adapter.Send(ctx, ch, adapter.Chunk{Done: true})
	}()
	return ch, nil
}
