// The native entry point preserves Dify's wire format for existing clients.
package dify

import (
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

// Forward sends a single request to the registered Dify app. The route is
// selected by the router. The upstream credential comes from the capability.
func (a *Adapter) Forward(ctx context.Context, cp catalog.Capability, route string, r *http.Request) (*http.Response, error) {
	env := cp.Options["api_key_env"]
	key := os.Getenv(env)
	if key == "" {
		return nil, fmt.Errorf("dify: upstream app key is not configured for %q", cp.ID)
	}
	url := strings.TrimRight(cp.Endpoint, "/") + "/" + route
	up, err := http.NewRequestWithContext(ctx, r.Method, url, r.Body)
	if err != nil {
		return nil, err
	}
	up.URL.RawQuery = r.URL.RawQuery
	up.ContentLength = r.ContentLength
	up.Header.Set("Authorization", "Bearer "+key)
	for _, h := range []string{"Accept", "Content-Type", "Content-Encoding", "X-Trace-Id", "X-Trace-Session-Id", "Traceparent", "Tracestate"} {
		for _, value := range r.Header.Values(h) {
			up.Header.Add(h, value)
		}
	}
	transport := a.Client.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	// A single hop keeps the configured app as the authority for this credential.
	return transport.RoundTrip(up)
}

type nativeResult struct {
	Event    string    `json:"event"`
	Metadata usageMeta `json:"metadata"`
	Data     struct {
		Status      string `json:"status"`
		TotalTokens int    `json:"total_tokens"`
	} `json:"data"`
}

// ObserveInvocation reads transport-independent outcome and usage metadata.
// Its reader tees the original bytes to the client, including unknown fields.
func ObserveInvocation(body io.Reader, stream, workflow bool) (adapter.Usage, error) {
	var usage adapter.Usage
	var terminal bool
	var outcome error
	observe := func(result nativeResult) {
		if workflow {
			if stream && result.Event != "workflow_finished" && result.Event != "error" && result.Event != "workflow_paused" {
				return
			}
			usage.TotalTokens = result.Data.TotalTokens
			if result.Event != "workflow_paused" && result.Data.Status != "succeeded" {
				outcome = fmt.Errorf("dify workflow status %q", result.Data.Status)
			}
		} else {
			if stream && result.Event != "message_end" && result.Event != "error" {
				return
			}
			usage = result.Metadata.Usage
		}
		terminal = true
		if result.Event == "error" {
			outcome = fmt.Errorf("dify reported a stream error")
		}
	}
	if !stream {
		var result nativeResult
		if err := json.NewDecoder(body).Decode(&result); err != nil {
			return usage, err
		}
		observe(result)
		return usage, outcome
	}
	err := adapter.ReadSSE(body, func(event adapter.SSEEvent) bool {
		if event.Data == "" || event.Data == "ping" {
			return true
		}
		var result nativeResult
		if err := json.Unmarshal([]byte(event.Data), &result); err != nil {
			outcome = fmt.Errorf("dify: invalid event data")
			return false
		}
		observe(result)
		return true
	})
	if err != nil {
		return usage, err
	}
	if !terminal && outcome == nil {
		outcome = io.ErrUnexpectedEOF
	}
	return usage, outcome
}
