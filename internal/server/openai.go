package server

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/Ricardozm2020/wayport/internal/adapter"
)

// The OpenAI-compatible surface: model = capability id. This is the lowest
// barrier entry point for developers who only know the OpenAI SDK.

type chatRequest struct {
	Model    string            `json:"model"`
	Messages []adapter.Message `json:"messages"`
	Stream   bool              `json:"stream"`
	User     string            `json:"user"`
}

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	c, ok := s.consumerOnly(w, r)
	if !ok {
		return
	}
	data := []map[string]any{}
	for _, cp := range s.Catalog.List() {
		if c.CanSee(cp.ID) {
			data = append(data, map[string]any{"id": cp.ID, "object": "model", "owned_by": "wayport"})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"object": "list", "data": data})
}

func (s *Server) handleChatCompletions(w http.ResponseWriter, r *http.Request) {
	var body chatRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request_error", "body must be JSON: "+err.Error())
		return
	}
	if body.Model == "" {
		writeError(w, http.StatusBadRequest, "invalid_request_error", "model (capability id) is required")
		return
	}
	consumer, cp, ok := s.authorize(w, r, body.Model)
	if !ok {
		return
	}
	user := body.User
	if user == "" {
		user = consumer.ID
	}
	req := adapter.Request{Messages: body.Messages, SessionID: r.Header.Get(SessionHeader), User: user}
	c := call{consumer: consumer, cap: cp, api: "openai", start: s.Now()}
	id := fmt.Sprintf("chatcmpl-%d", c.start.UnixNano())
	created := c.start.Unix()

	if !body.Stream {
		resp, err := s.run(r.Context(), c, req)
		if err != nil {
			st, code := upstreamStatus(err)
			writeError(w, st, code, err.Error())
			return
		}
		if resp.UpstreamSessionID != "" {
			w.Header().Set(SessionHeader, resp.UpstreamSessionID)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id": id, "object": "chat.completion", "created": created, "model": cp.ID,
			"choices": []map[string]any{{
				"index": 0, "finish_reason": "stop",
				"message": map[string]string{"role": "assistant", "content": resp.Text},
			}},
			"usage": map[string]int{
				"prompt_tokens": resp.Usage.PromptTokens, "completion_tokens": resp.Usage.CompletionTokens,
				"total_tokens": resp.Usage.PromptTokens + resp.Usage.CompletionTokens,
			},
		})
		return
	}

	f, ok := sseHeaders(w)
	if !ok {
		writeError(w, http.StatusInternalServerError, "internal", "streaming unsupported")
		return
	}
	chunk := func(delta map[string]string, finish any) error {
		b, _ := json.Marshal(map[string]any{
			"id": id, "object": "chat.completion.chunk", "created": created, "model": cp.ID,
			"choices": []map[string]any{{"index": 0, "delta": delta, "finish_reason": finish}},
		})
		if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
			return err
		}
		f.Flush()
		return nil
	}
	_ = chunk(map[string]string{"role": "assistant"}, nil)
	_, err := s.stream(r.Context(), c, req, func(d string) error {
		return chunk(map[string]string{"content": d}, nil)
	})
	if err != nil {
		b, _ := json.Marshal(map[string]any{"error": map[string]string{"type": "upstream_error", "message": err.Error()}})
		fmt.Fprintf(w, "data: %s\n\n", b)
	} else {
		_ = chunk(map[string]string{}, "stop")
	}
	fmt.Fprint(w, "data: [DONE]\n\n")
	f.Flush()
}
