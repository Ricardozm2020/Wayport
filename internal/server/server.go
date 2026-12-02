// Package server exposes the northbound APIs: OpenAI-compatible, native REST,
// A2A (agent cards now, task endpoints planned) and the admin API.
package server

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/Ricardozm2020/wayport/internal/adapter"
	"github.com/Ricardozm2020/wayport/internal/catalog"
	"github.com/Ricardozm2020/wayport/internal/keys"
	"github.com/Ricardozm2020/wayport/internal/usage"
)

// SessionHeader carries the conversation id in and out of the OpenAI-compatible API.
const SessionHeader = "X-Wayport-Session"

// Server wires the catalog, adapters, keys and usage store to HTTP.
type Server struct {
	Catalog   *catalog.Catalog
	Adapters  *adapter.Registry
	Keys      *keys.Store
	Usage     usage.Store
	AdminKey  string
	PublicURL string
	Log       *slog.Logger
	Now       func() time.Time
	Version   string
	// UI serves the embedded admin web UI under /ui/ when set.
	UI http.Handler

	started time.Time
}

// Handler returns the HTTP handler with all routes.
func (s *Server) Handler() http.Handler {
	if s.Log == nil {
		s.Log = slog.Default()
	}
	if s.Now == nil {
		s.Now = time.Now
	}
	s.started = s.Now()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	// OpenAI-compatible
	mux.HandleFunc("GET /v1/models", s.handleModels)
	mux.HandleFunc("POST /v1/chat/completions", s.handleChatCompletions)
	// Native REST
	mux.HandleFunc("GET /v1/capabilities", s.handleListCapabilities)
	mux.HandleFunc("GET /v1/capabilities/{id}", s.handleGetCapability)
	mux.HandleFunc("POST /v1/capabilities/{id}/invoke", s.handleInvoke)
	s.difyRoutes(mux)
	// A2A
	mux.HandleFunc("GET /a2a/{id}/.well-known/agent-card.json", s.handleAgentCard)
	mux.HandleFunc("POST /a2a/{id}", s.handleA2A)
	// Admin
	mux.HandleFunc("GET /admin/info", s.admin(s.handleInfo))
	mux.HandleFunc("GET /admin/usage", s.admin(s.handleUsage))
	mux.HandleFunc("GET /admin/usage/timeseries", s.admin(s.handleTimeseries))
	mux.HandleFunc("GET /admin/calls", s.admin(s.handleRecentCalls))
	mux.HandleFunc("GET /admin/capabilities", s.admin(s.handleAdminCapabilities))
	mux.HandleFunc("GET /admin/consumers", s.admin(s.handleAdminConsumers))
	// Web UI
	if s.UI != nil {
		mux.Handle("GET /ui/", http.StripPrefix("/ui", s.UI))
		mux.Handle("GET /{$}", http.RedirectHandler("/ui/", http.StatusFound))
	}
	return mux
}

// ---- helpers ----

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError uses the OpenAI error shape so OpenAI SDKs surface it cleanly.
func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"type": code, "message": msg}})
}

func bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if k, ok := strings.CutPrefix(h, "Bearer "); ok {
		return strings.TrimSpace(k)
	}
	return r.Header.Get("X-API-Key")
}

func (s *Server) admin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.AdminKey == "" {
			writeError(w, http.StatusNotFound, "not_found", "admin API is disabled (set admin_key_env)")
			return
		}
		if subtle.ConstantTimeCompare([]byte(bearer(r)), []byte(s.AdminKey)) != 1 {
			writeError(w, http.StatusUnauthorized, "unauthorized", "invalid admin key")
			return
		}
		next(w, r)
	}
}

// authorize resolves the consumer and capability, writing an error on failure.
func (s *Server) authorize(w http.ResponseWriter, r *http.Request, capID string) (keys.Consumer, catalog.Capability, bool) {
	c, err := s.Keys.Authorize(bearer(r), capID)
	switch {
	case errors.Is(err, keys.ErrUnauthorized):
		writeError(w, http.StatusUnauthorized, "unauthorized", err.Error())
		return c, catalog.Capability{}, false
	case errors.Is(err, keys.ErrForbidden):
		// Hide capabilities the consumer may not see.
		writeError(w, http.StatusNotFound, "not_found", fmt.Sprintf("capability %q not found", capID))
		return c, catalog.Capability{}, false
	case errors.Is(err, keys.ErrRateLimited):
		writeError(w, http.StatusTooManyRequests, "rate_limited", err.Error())
		return c, catalog.Capability{}, false
	}
	cp, ok := s.Catalog.Get(capID)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", fmt.Sprintf("capability %q not found", capID))
		return c, cp, false
	}
	return c, cp, true
}

func (s *Server) consumerOnly(w http.ResponseWriter, r *http.Request) (keys.Consumer, bool) {
	c, err := s.Keys.Authenticate(bearer(r))
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized", err.Error())
		return c, false
	}
	return c, true
}

func upstreamStatus(err error) (int, string) {
	if errors.Is(err, adapter.ErrNotImplemented) {
		return http.StatusNotImplemented, "not_implemented"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return http.StatusGatewayTimeout, "upstream_timeout"
	}
	return http.StatusBadGateway, "upstream_error"
}

type call struct {
	consumer keys.Consumer
	cap      catalog.Capability
	api      string
	start    time.Time
}

func (s *Server) record(c call, u adapter.Usage, err error) {
	rec := usage.Record{
		Time: c.start, Consumer: c.consumer.ID, Capability: c.cap.ID, Adapter: c.cap.Adapter,
		API: c.api, Duration: s.Now().Sub(c.start), OK: err == nil, Usage: u,
	}
	if err != nil {
		rec.Error = err.Error()
		s.Log.Warn("call failed", "capability", c.cap.ID, "consumer", c.consumer.ID, "err", err)
	}
	s.Usage.Add(rec)
}

// run invokes the capability without streaming and records usage.
func (s *Server) run(ctx context.Context, c call, req adapter.Request) (*adapter.Response, error) {
	a, err := s.Adapters.Get(c.cap.Adapter)
	if err != nil {
		s.record(c, adapter.Usage{}, err)
		return nil, err
	}
	resp, err := a.Invoke(ctx, c.cap, req)
	var u adapter.Usage
	if resp != nil {
		resp.Usage.TotalTokens = resp.Usage.Total()
		u = resp.Usage
	}
	s.record(c, u, err)
	return resp, err
}

// stream invokes the capability in streaming mode. emit is called per delta;
// usage is recorded when the stream ends.
func (s *Server) stream(ctx context.Context, c call, req adapter.Request, emit func(adapter.Chunk) error) (adapter.Response, error) {
	a, err := s.Adapters.Get(c.cap.Adapter)
	if err != nil {
		s.record(c, adapter.Usage{}, err)
		return adapter.Response{}, err
	}
	ch, err := a.Stream(ctx, c.cap, req)
	if err != nil {
		s.record(c, adapter.Usage{}, err)
		return adapter.Response{}, err
	}
	var result adapter.Response
	for chunk := range ch {
		if chunk.Usage != nil {
			result.Usage = *chunk.Usage
			result.Usage.TotalTokens = result.Usage.Total()
		}
		if chunk.SessionID != "" {
			result.UpstreamSessionID = chunk.SessionID
		}
		if chunk.Outputs != nil {
			result.Outputs = chunk.Outputs
		}
		if err = chunk.Err; err != nil {
			break
		}
		if err = emit(chunk); err != nil {
			break
		}
	}
	if err == nil {
		err = ctx.Err()
	}
	s.record(c, result.Usage, err)
	return result, err
}

func sseHeaders(w http.ResponseWriter) (http.Flusher, bool) {
	f, ok := w.(http.Flusher)
	if !ok {
		return nil, false
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	return f, true
}

// ---- native REST ----

type capabilityView struct {
	catalog.Capability
	Endpoints map[string]string `json:"endpoints"`
}

func (s *Server) view(cp catalog.Capability) capabilityView {
	return capabilityView{Capability: cp, Endpoints: map[string]string{
		"invoke":     "/v1/capabilities/" + cp.ID + "/invoke",
		"openai":     "/v1/chat/completions (model=" + cp.ID + ")",
		"agent_card": "/a2a/" + cp.ID + "/.well-known/agent-card.json",
	}}
}

func (s *Server) handleListCapabilities(w http.ResponseWriter, r *http.Request) {
	c, ok := s.consumerOnly(w, r)
	if !ok {
		return
	}
	out := []capabilityView{}
	for _, cp := range s.Catalog.List() {
		if c.CanSee(cp.ID) {
			out = append(out, s.view(cp))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

func (s *Server) handleGetCapability(w http.ResponseWriter, r *http.Request) {
	c, ok := s.consumerOnly(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	cp, found := s.Catalog.Get(id)
	if !found || !c.CanSee(id) {
		writeError(w, http.StatusNotFound, "not_found", fmt.Sprintf("capability %q not found", id))
		return
	}
	writeJSON(w, http.StatusOK, s.view(cp))
}

type invokeRequest struct {
	adapter.Request
	Stream bool `json:"stream"`
}

func (s *Server) handleInvoke(w http.ResponseWriter, r *http.Request) {
	var body invokeRequest
	decoder := json.NewDecoder(r.Body)
	decoder.UseNumber()
	if err := decoder.Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "body must be JSON: "+err.Error())
		return
	}
	consumer, cp, ok := s.authorize(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if body.User == "" {
		body.User = consumer.ID
	}
	c := call{consumer: consumer, cap: cp, api: "rest", start: s.Now()}
	if !body.Stream {
		resp, err := s.run(r.Context(), c, body.Request)
		if err != nil {
			st, code := upstreamStatus(err)
			writeError(w, st, code, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"capability": cp.ID, "result": resp})
		return
	}
	f, ok := sseHeaders(w)
	if !ok {
		writeError(w, http.StatusInternalServerError, "internal", "streaming unsupported")
		return
	}
	send := func(event string, v any) error {
		b, _ := json.Marshal(v)
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b); err != nil {
			return err
		}
		f.Flush()
		return nil
	}
	started := false
	result, err := s.stream(r.Context(), c, body.Request, func(part adapter.Chunk) error {
		if part.Delta == "" {
			return nil
		}
		started = true
		return send("delta", map[string]string{"text": part.Delta})
	})
	if err != nil {
		if !started {
			st, code := upstreamStatus(err)
			writeError(w, st, code, err.Error())
			return
		}
		_ = send("error", map[string]string{"message": err.Error()})
		return
	}
	final := map[string]any{"usage": result.Usage}
	if result.UpstreamSessionID != "" {
		final["upstream_session_id"] = result.UpstreamSessionID
	}
	if result.Outputs != nil {
		final["outputs"] = result.Outputs
	}
	_ = send("done", final)
}

// ---- admin ----

func (s *Server) handleUsage(w http.ResponseWriter, r *http.Request) {
	d, ok := s.window(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "since must be a duration like 24h")
		return
	}
	writeJSON(w, http.StatusOK, s.Usage.Summary(s.Now().Add(-d)))
}

func sortStrings(v []string) []string {
	sort.Strings(v)
	return v
}
