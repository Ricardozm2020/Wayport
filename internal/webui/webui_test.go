package webui

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestServesIndexAndFallsBack(t *testing.T) {
	h := Handler()
	for _, path := range []string{"/", "/some/client/route"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "<title>Wayport</title>") {
			t.Fatalf("%s: %d %q", path, rec.Code, rec.Body.String()[:min(80, rec.Body.Len())])
		}
	}
}
