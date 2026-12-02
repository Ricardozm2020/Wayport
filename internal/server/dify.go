package server

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/Ricardozm2020/wayport/internal/adapter"
	"github.com/Ricardozm2020/wayport/internal/adapter/dify"
)

// These are app-scoped Dify Service API operations. Other paths stay inside Dify.
func (s *Server) difyRoutes(mux *http.ServeMux) {
	for _, route := range []struct{ method, path string }{
		{"GET", "info"}, {"GET", "parameters"}, {"GET", "messages"},
		{"GET", "messages/{resource}/suggested"}, {"POST", "chat-messages/{resource}/stop"},
		{"POST", "chat-messages"}, {"POST", "workflows/run"},
	} {
		mux.HandleFunc(route.method+" /dify/{id}/v1/"+route.path, func(w http.ResponseWriter, r *http.Request) {
			path := route.path
			if id := r.PathValue("resource"); id != "" {
				if id == "." || id == ".." || strings.Contains(id, "/") {
					http.NotFound(w, r)
					return
				}
				path = strings.Replace(path, "{resource}", url.PathEscape(id), 1)
			}
			s.forwardDify(w, r, path)
		})
	}
}

func (s *Server) forwardDify(w http.ResponseWriter, r *http.Request, route string) {
	consumer, cp, ok := s.authorize(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	registered, err := s.Adapters.Get(cp.Adapter)
	upstream, ok := registered.(*dify.Adapter)
	if err != nil || !ok {
		writeError(w, http.StatusNotFound, "not_found", "Dify entry point unavailable for this capability")
		return
	}
	c := call{consumer: consumer, cap: cp, api: "dify", start: s.Now()}
	invocation := route == "chat-messages" || route == "workflows/run"
	var usage adapter.Usage
	if invocation {
		defer func() { s.record(c, usage, err) }()
	}
	resp, err := upstream.Forward(r.Context(), cp, route, r)
	if err != nil {
		// A transport error may embed a query containing end-user identifiers.
		err = fmt.Errorf("Dify upstream unavailable")
		writeError(w, http.StatusBadGateway, "upstream_error", err.Error())
		return
	}
	defer resp.Body.Close()
	for _, key := range []string{"Content-Type", "Content-Encoding", "Content-Length", "Cache-Control", "Retry-After", "Content-Disposition", "X-Request-Id"} {
		if v := resp.Header.Get(key); v != "" {
			w.Header().Set(key, v)
		}
	}
	stream := strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream")
	if stream {
		w.Header().Set("X-Accel-Buffering", "no")
	}
	w.WriteHeader(resp.StatusCode)
	var dst io.Writer = w
	if stream {
		controller := http.NewResponseController(w)
		if err = controller.Flush(); err != nil {
			return
		}
		dst = flushedWriter{w, controller}
	}
	if resp.StatusCode >= 300 {
		err = fmt.Errorf("Dify upstream HTTP %d", resp.StatusCode)
	} else if invocation {
		usage, err = dify.ObserveInvocation(io.TeeReader(resp.Body, dst), stream, route == "workflows/run")
	}
	// Metadata decoding may finish before EOF. Forward every remaining byte.
	if _, copyErr := io.Copy(dst, resp.Body); copyErr != nil {
		err = fmt.Errorf("Dify response transfer interrupted")
		panic(http.ErrAbortHandler)
	}
}

type flushedWriter struct {
	io.Writer
	controller *http.ResponseController
}

func (w flushedWriter) Write(p []byte) (int, error) {
	n, err := w.Writer.Write(p)
	if err == nil {
		err = w.controller.Flush()
	}
	return n, err
}
