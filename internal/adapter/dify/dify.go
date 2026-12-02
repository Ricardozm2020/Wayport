// Package dify adapts self-hosted or cloud Dify apps (chat, agent, chatflow,
// workflow, completion) to the gateway.
//
// Capability options:
//
//	mode:        chat (default; also agent and chatflow apps) | workflow | completion
//	api_key_env: name of the environment variable holding the Dify app API key
package dify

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

// Adapter calls the Dify app API.
type Adapter struct {
	Client *http.Client
}

// New returns a Dify adapter using http.DefaultClient.
func New() *Adapter { return &Adapter{Client: http.DefaultClient} }

// Name implements adapter.Adapter.
func (a *Adapter) Name() string { return "dify" }

type usageMeta struct {
	Usage adapter.Usage `json:"usage"`
}

type chatResponse struct {
	Answer         string    `json:"answer"`
	ConversationID string    `json:"conversation_id"`
	Metadata       usageMeta `json:"metadata"`
}

type workflowResponse struct {
	Data workflowResult `json:"data"`
}

type workflowResult struct {
	TotalTokens int            `json:"total_tokens"`
	Status      string         `json:"status"`
	Outputs     map[string]any `json:"outputs"`
	Error       string         `json:"error"`
}

// Mode returns the configured Dify app mode, including its chat default.
func Mode(cp catalog.Capability) string {
	if m := cp.Options["mode"]; m != "" {
		return m
	}
	return "chat"
}

func (a *Adapter) build(ctx context.Context, cp catalog.Capability, req adapter.Request, responseMode string) (*http.Request, error) {
	inputs := req.Inputs
	if inputs == nil {
		inputs = map[string]any{}
	}
	user := req.User
	if user == "" {
		user = "wayport"
	}
	body := map[string]any{"inputs": inputs, "response_mode": responseMode, "user": user}
	var path string
	switch Mode(cp) {
	case "chat":
		path = "/chat-messages"
		body["query"] = adapter.LastUserMessage(req.Messages)
		if req.SessionID != "" {
			body["conversation_id"] = req.SessionID
		}
	case "completion":
		path = "/completion-messages"
		if q := adapter.LastUserMessage(req.Messages); q != "" {
			if _, ok := inputs["query"]; !ok {
				inputs["query"] = q
			}
		}
	case "workflow":
		path = "/workflows/run"
	default:
		return nil, fmt.Errorf("dify: unknown mode %q", Mode(cp))
	}
	buf, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(cp.Endpoint, "/")+path, bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	hr.Header.Set("Content-Type", "application/json")
	if env := cp.Options["api_key_env"]; env != "" {
		hr.Header.Set("Authorization", "Bearer "+os.Getenv(env))
	}
	return hr, nil
}

func (a *Adapter) do(hr *http.Request) (*http.Response, error) {
	resp, err := a.Client.Do(hr)
	if err != nil {
		return nil, fmt.Errorf("dify: %w", err)
	}
	if resp.StatusCode >= 300 {
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("dify: upstream status %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return resp, nil
}

// Invoke implements adapter.Adapter.
func (a *Adapter) Invoke(ctx context.Context, cp catalog.Capability, req adapter.Request) (*adapter.Response, error) {
	hr, err := a.build(ctx, cp, req, "blocking")
	if err != nil {
		return nil, err
	}
	resp, err := a.do(hr)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if Mode(cp) == "workflow" {
		var wr workflowResponse
		if err := json.NewDecoder(resp.Body).Decode(&wr); err != nil {
			return nil, fmt.Errorf("dify: decode workflow response: %w", err)
		}
		return wr.Data.response()
	}
	var cr chatResponse
	if err := json.NewDecoder(resp.Body).Decode(&cr); err != nil {
		return nil, fmt.Errorf("dify: decode response: %w", err)
	}
	return &adapter.Response{Text: cr.Answer, UpstreamSessionID: cr.ConversationID, Usage: cr.Metadata.Usage}, nil
}

func (w workflowResult) response() (*adapter.Response, error) {
	if w.Status != "succeeded" {
		return nil, fmt.Errorf("dify: workflow %s: %s", w.Status, w.Error)
	}
	text, ok := w.Outputs["text"].(string)
	if !ok && len(w.Outputs) > 0 {
		b, err := json.Marshal(w.Outputs)
		if err != nil {
			return nil, err
		}
		text = string(b)
	}
	return &adapter.Response{Text: text, Outputs: w.Outputs, Usage: adapter.Usage{TotalTokens: w.TotalTokens}}, nil
}

type streamEvent struct {
	Event          string    `json:"event"`
	Answer         string    `json:"answer"`
	Message        string    `json:"message"`
	ConversationID string    `json:"conversation_id"`
	Metadata       usageMeta `json:"metadata"`
	Data           struct {
		workflowResult
		Text string `json:"text"`
	} `json:"data"`
}

// Stream converts Dify events into the gateway's text, session and result fields.
func (a *Adapter) Stream(ctx context.Context, cp catalog.Capability, req adapter.Request) (<-chan adapter.Chunk, error) {
	hr, err := a.build(ctx, cp, req, "streaming")
	if err != nil {
		return nil, err
	}
	resp, err := a.do(hr)
	if err != nil {
		return nil, err
	}
	workflow := Mode(cp) == "workflow"
	ch := make(chan adapter.Chunk)
	go func() {
		defer close(ch)
		defer resp.Body.Close()
		var done, workflowText bool
		var agentText strings.Builder
		err := adapter.ReadSSE(resp.Body, func(ev adapter.SSEEvent) bool {
			if ev.Data == "" || ev.Data == "ping" {
				return true
			}
			var e streamEvent
			if err := json.Unmarshal([]byte(ev.Data), &e); err != nil {
				adapter.Send(ctx, ch, adapter.Chunk{Err: fmt.Errorf("dify: invalid stream event: %w", err)})
				done = true
				return false
			}
			c := adapter.Chunk{SessionID: e.ConversationID}
			switch e.Event {
			case "agent_message":
				c.Delta = e.Answer
				agentText.WriteString(c.Delta)
			case "message":
				// Agent apps finish with the whole answer after sending deltas.
				c.Delta = strings.TrimPrefix(e.Answer, agentText.String())
				agentText.Reset()
			case "text_chunk":
				if workflow {
					c.Delta = e.Data.Text
					workflowText = workflowText || c.Delta != ""
				}
			case "message_end":
				if !workflow {
					c.Done = true
					c.Usage = &e.Metadata.Usage
				}
			case "workflow_finished":
				if workflow {
					result, err := e.Data.response()
					if err != nil {
						c.Err = err
					} else {
						c.Done = true
						c.Outputs = result.Outputs
						c.Usage = &result.Usage
						if !workflowText {
							c.Delta = result.Text
						}
					}
				}
			case "error":
				c.Err = fmt.Errorf("dify: %s", e.Message)
			}
			done = c.Done || c.Err != nil
			if c.Delta != "" || c.SessionID != "" || done {
				if !adapter.Send(ctx, ch, c) {
					return false
				}
			}
			return !done
		})
		if !done && ctx.Err() == nil {
			if err == nil {
				err = io.ErrUnexpectedEOF
			}
			adapter.Send(ctx, ch, adapter.Chunk{Err: err})
		}
	}()
	return ch, nil
}
