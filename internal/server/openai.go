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
	Inputs   map[string]any    `json:"inputs,omitempty"`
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
	decoder := json.NewDecoder(r.Body)
	decoder.UseNumber()
	if err := decoder.Decode(&body); err != nil {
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
	req := adapter.Request{Messages: body.Messages, Inputs: body.Inputs, SessionID: r.Header.Get(SessionHeader), User: user}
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
				"total_tokens": resp.Usage.Total(),
			},
		})
		return
	}

	f, ok := sseHeaders(w)
	if !ok {
		writeError(w, http.StatusInternalServerError, "internal", "streaming unsupported")
		return
	}
	chunk := func(delta map[string]string, finish any, session string) error {
		frame := map[string]any{
			"id": id, "object": "chat.completion.chunk", "created": created, "model": cp.ID,
			"choices": []map[string]any{{"index": 0, "delta": delta, "finish_reason": finish}},
		}
		if session != "" {
			frame["wayport_session"] = session
		}
		b, _ := json.Marshal(frame)
		if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
			return err
		}
		f.Flush()
		return nil
	}
	started := false
	lastSession := ""
	_, err := s.stream(r.Context(), c, req, func(part adapter.Chunk) error {
		session := ""
		if part.SessionID != "" && part.SessionID != lastSession {
			session = part.SessionID
			lastSession = session
		}
		if !started {
			if session != "" {
				w.Header().Set(SessionHeader, session)
			}
			if err := chunk(map[string]string{"role": "assistant"}, nil, session); err != nil {
				return err
			}
			started = true
			session = ""
		}
		if part.Delta != "" || session != "" {
			return chunk(map[string]string{"content": part.Delta}, nil, session)
		}
		return nil
	})
	if err != nil {
		if !started {
			st, code := upstreamStatus(err)
			writeError(w, st, code, err.Error())
			return
		}
		b, _ := json.Marshal(map[string]any{"error": map[string]string{"type": "upstream_error", "message": err.Error()}})
		fmt.Fprintf(w, "data: %s\n\n", b)
	} else {
		_ = chunk(map[string]string{}, "stop", "")
	}
	fmt.Fprint(w, "data: [DONE]\n\n")
	f.Flush()
}
