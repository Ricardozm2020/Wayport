package server

import (
	"net/http"
	"strings"
)

// A2A northbound: every capability gets an agent card now; the JSON-RPC task
// endpoint (message/send, message/stream, tasks/get) is planned.

func (s *Server) handleAgentCard(w http.ResponseWriter, r *http.Request) {
	consumer, ok := s.consumerOnly(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	cp, found := s.Catalog.Get(id)
	if !found || !consumer.CanSee(id) {
		writeError(w, http.StatusNotFound, "not_found", "capability not found")
		return
	}
	base := strings.TrimRight(s.PublicURL, "/")
	if base == "" {
		base = "http://" + r.Host
	}
	name := cp.Name
	if name == "" {
		name = cp.ID
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"protocolVersion":    "0.3.0",
		"name":               name,
		"description":        cp.Description,
		"url":                base + "/a2a/" + cp.ID,
		"version":            "0.1.0",
		"capabilities":       map[string]bool{"streaming": false},
		"defaultInputModes":  []string{"text/plain", "application/json"},
		"defaultOutputModes": []string{"text/plain", "application/json"},
		"securitySchemes": map[string]any{
			"bearer": map[string]string{"type": "http", "scheme": "bearer"},
		},
		"security": []map[string][]string{{"bearer": {}}},
		"skills": []map[string]any{{
			"id": cp.ID, "name": name, "description": cp.Description, "tags": cp.Tags,
		}},
	})
}

func (s *Server) handleA2A(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"jsonrpc": "2.0", "id": nil,
		"error": map[string]any{"code": -32601, "message": "A2A task endpoint is not implemented yet; use /v1/capabilities/{id}/invoke"},
	})
}
