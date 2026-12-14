package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSwagger(t *testing.T) {
	mux := http.NewServeMux()
	MountSwagger(mux)

	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/openapi.yaml", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("spec status %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "/api/transactions") || !strings.Contains(rr.Body.String(), "bearerAuth") {
		t.Fatalf("spec missing paths: %s", rr.Body.String()[:200])
	}

	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/swagger/", nil))
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "SwaggerUIBundle") {
		t.Fatalf("ui status %d body %s", rr.Code, rr.Body.String())
	}

	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/swagger/swagger-ui.css", nil))
	if rr.Code != http.StatusOK || !strings.Contains(rr.Header().Get("Content-Type"), "text/css") {
		t.Fatalf("css status %d type %q", rr.Code, rr.Header().Get("Content-Type"))
	}
}
