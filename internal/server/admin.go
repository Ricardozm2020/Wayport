package server

import (
	"net/http"
	"strconv"
	"time"

	"github.com/Ricardozm2020/wayport/internal/adapter/dify"
	"github.com/Ricardozm2020/wayport/internal/catalog"
	"github.com/Ricardozm2020/wayport/internal/keys"
	"github.com/Ricardozm2020/wayport/internal/usage"
)

// Admin API, used by the web UI. All routes need the admin key.

func (s *Server) window(r *http.Request) (time.Duration, bool) {
	q := r.URL.Query().Get("since")
	if q == "" {
		return 24 * time.Hour, true
	}
	d, err := time.ParseDuration(q)
	if err != nil || d <= 0 {
		return 0, false
	}
	return d, true
}

func (s *Server) handleInfo(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"version":      s.Version,
		"started_at":   s.started,
		"adapters":     s.Adapters.Names(),
		"capabilities": len(s.Catalog.List()),
		"consumers":    len(s.Keys.Consumers()),
		"public_url":   s.PublicURL,
	})
}

type adminCapability struct {
	catalog.Capability
	DifyMode   string     `json:"dify_mode,omitempty"`
	Endpoint   string     `json:"endpoint"`
	OptionKeys []string   `json:"option_keys"`
	Stats      usage.Stat `json:"stats"`
}

func (s *Server) handleAdminCapabilities(w http.ResponseWriter, r *http.Request) {
	d, ok := s.window(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "since must be a duration like 24h")
		return
	}
	stats := map[string]usage.Stat{}
	for _, st := range s.Usage.Summary(s.Now().Add(-d)).ByCapability {
		stats[st.Key] = st
	}
	out := []adminCapability{}
	for _, cp := range s.Catalog.List() {
		keys := make([]string, 0, len(cp.Options))
		for k := range cp.Options {
			keys = append(keys, k)
		}
		st := stats[cp.ID]
		st.Key = cp.ID
		row := adminCapability{Capability: cp, Endpoint: cp.Endpoint, OptionKeys: sortStrings(keys), Stats: st}
		registered, _ := s.Adapters.Get(cp.Adapter)
		if _, ok := registered.(*dify.Adapter); ok {
			row.DifyMode = dify.Mode(cp)
		}
		out = append(out, row)
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

type adminConsumer struct {
	keys.ConsumerInfo
	Stats usage.Stat `json:"stats"`
}

func (s *Server) handleAdminConsumers(w http.ResponseWriter, r *http.Request) {
	d, ok := s.window(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "since must be a duration like 24h")
		return
	}
	stats := map[string]usage.Stat{}
	for _, st := range s.Usage.Summary(s.Now().Add(-d)).ByConsumer {
		stats[st.Key] = st
	}
	out := []adminConsumer{}
	for _, c := range s.Keys.Consumers() {
		st := stats[c.ID]
		st.Key = c.ID
		out = append(out, adminConsumer{ConsumerInfo: c, Stats: st})
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

func (s *Server) handleTimeseries(w http.ResponseWriter, r *http.Request) {
	d, ok := s.window(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "since must be a duration like 24h")
		return
	}
	bucket := time.Hour
	if d <= 2*time.Hour {
		bucket = 5 * time.Minute
	} else if d > 72*time.Hour {
		bucket = 6 * time.Hour
	}
	if q := r.URL.Query().Get("bucket"); q != "" {
		b, err := time.ParseDuration(q)
		if err != nil || b < time.Minute {
			writeError(w, http.StatusBadRequest, "invalid_request", "bucket must be a duration of at least 1m")
			return
		}
		bucket = b
	}
	now := s.Now()
	writeJSON(w, http.StatusOK, map[string]any{
		"bucket_seconds": int(bucket.Seconds()),
		"data":           s.Usage.Timeseries(now.Add(-d), now, bucket),
	})
}

func (s *Server) handleRecentCalls(w http.ResponseWriter, r *http.Request) {
	n := 50
	if q := r.URL.Query().Get("limit"); q != "" {
		v, err := strconv.Atoi(q)
		if err != nil || v < 1 || v > 1000 {
			writeError(w, http.StatusBadRequest, "invalid_request", "limit must be 1..1000")
			return
		}
		n = v
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": s.Usage.Recent(n)})
}
