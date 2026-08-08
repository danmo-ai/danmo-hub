package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerServesIndex(t *testing.T) {
	h := Handler()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status=%d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Danmo") || !strings.Contains(body, "/assets/") {
		t.Fatalf("unexpected body: %s", body)
	}
}

func TestHandlerServesAssets(t *testing.T) {
	h := Handler()
	index := httptest.NewRecorder()
	h.ServeHTTP(index, httptest.NewRequest(http.MethodGet, "/", nil))
	body := index.Body.String()
	// Discover hashed asset paths from the built index.
	var jsPath, cssPath string
	for _, part := range strings.Split(body, `"`) {
		if strings.HasPrefix(part, "/assets/") && strings.HasSuffix(part, ".js") {
			jsPath = part
		}
		if strings.HasPrefix(part, "/assets/") && strings.HasSuffix(part, ".css") {
			cssPath = part
		}
	}
	if jsPath == "" || cssPath == "" {
		t.Fatalf("no assets in index: %s", body)
	}
	for _, path := range []string{jsPath, cssPath} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != 200 {
			t.Fatalf("%s status=%d", path, rec.Code)
		}
	}
}

func TestHandlerDoesNotShadowAPI(t *testing.T) {
	h := Handler()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/sessions", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != 404 {
		t.Fatalf("want 404, got %d", rec.Code)
	}
}
