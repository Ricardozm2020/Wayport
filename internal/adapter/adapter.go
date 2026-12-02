// Package adapter defines the southbound contract every agent backend implements.
//
// The northbound APIs (OpenAI-compatible, native REST, A2A) all translate the
// caller's request into an adapter.Request, so adding a new kind of agent only
// means writing one Adapter.
package adapter

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"

	"github.com/Ricardozm2020/wayport/internal/catalog"
)

// ErrNotImplemented is returned by adapters that are registered but not built yet.
var ErrNotImplemented = errors.New("adapter: not implemented yet")

// Message is one chat turn.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Request is the normalized invocation every adapter receives.
type Request struct {
	// Messages is the conversation, for chat-style agents.
	Messages []Message `json:"messages,omitempty"`
	// Inputs holds structured inputs, for workflow-style agents.
	Inputs map[string]any `json:"inputs,omitempty"`
	// SessionID is the gateway-level conversation id; adapters map it to the
	// upstream's own session/conversation id.
	SessionID string `json:"session_id,omitempty"`
	// User identifies the end caller, passed through for upstream auditing.
	User string `json:"user,omitempty"`
}

// Usage is what the upstream reported about resource use, when it reports it.
type Usage struct {
	TotalTokens      int `json:"total_tokens"`
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
}

// Total uses the reported total when the upstream omits the token breakdown.
func (u Usage) Total() int {
	if u.TotalTokens != 0 {
		return u.TotalTokens
	}
	return u.PromptTokens + u.CompletionTokens
}

// Response is the normalized, non-streaming result.
type Response struct {
	Text string `json:"text"`
	// Outputs holds structured outputs (e.g. Dify workflow outputs).
	Outputs map[string]any `json:"outputs,omitempty"`
	// UpstreamSessionID is the upstream conversation id, so follow-up calls continue it.
	UpstreamSessionID string `json:"upstream_session_id,omitempty"`
	Usage             Usage  `json:"usage"`
}

// Chunk is one piece of a streamed response.
type Chunk struct {
	Delta     string
	SessionID string
	Outputs   map[string]any
	Done      bool
	Usage     *Usage
	Err       error
}

// Adapter invokes one kind of upstream agent.
type Adapter interface {
	// Name is the value used in capability configs, e.g. "dify".
	Name() string
	// Invoke runs the capability and waits for the full result.
	Invoke(ctx context.Context, cp catalog.Capability, req Request) (*Response, error)
	// Stream runs the capability and streams chunks; the channel is closed when done.
	Stream(ctx context.Context, cp catalog.Capability, req Request) (<-chan Chunk, error)
}

// Registry maps adapter names to implementations.
type Registry struct {
	mu       sync.RWMutex
	adapters map[string]Adapter
}

// NewRegistry returns a registry with the given adapters.
func NewRegistry(as ...Adapter) *Registry {
	r := &Registry{adapters: map[string]Adapter{}}
	for _, a := range as {
		r.Register(a)
	}
	return r
}

// Register adds an adapter, replacing one with the same name.
func (r *Registry) Register(a Adapter) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.adapters[a.Name()] = a
}

// Get looks up an adapter by name.
func (r *Registry) Get(name string) (Adapter, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	a, ok := r.adapters[name]
	if !ok {
		return nil, fmt.Errorf("adapter %q is not registered", name)
	}
	return a, nil
}

// Names lists registered adapter names.
func (r *Registry) Names() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.adapters))
	for n := range r.adapters {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// LastUserMessage returns the content of the last user message, or "".
func LastUserMessage(msgs []Message) string {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == "user" {
			return msgs[i].Content
		}
	}
	return ""
}

// StreamFromInvoke adapts a blocking Invoke into a one-chunk stream, for
// adapters whose upstream cannot stream.
func StreamFromInvoke(ctx context.Context, a Adapter, cp catalog.Capability, req Request) (<-chan Chunk, error) {
	resp, err := a.Invoke(ctx, cp, req)
	if err != nil {
		return nil, err
	}
	ch := make(chan Chunk, 2)
	ch <- Chunk{Delta: resp.Text, SessionID: resp.UpstreamSessionID}
	u := resp.Usage
	ch <- Chunk{Done: true, Usage: &u, Outputs: resp.Outputs}
	close(ch)
	return ch, nil
}

// Send delivers c on ch unless ctx is done first. It returns false when the
// caller has gone away and the producer should stop.
func Send(ctx context.Context, ch chan<- Chunk, c Chunk) bool {
	select {
	case ch <- c:
		return true
	case <-ctx.Done():
		return false
	}
}
