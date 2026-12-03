package httpserver_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/xjam-byte/erx-platform/backend/internal/auth"
	"github.com/xjam-byte/erx-platform/backend/internal/httpserver"
)

func TestOpenAPIAndSwaggerRoutesPubliclyServed(t *testing.T) {
	router := httpserver.NewRouter(httpserver.RouterDeps{
		AuthMiddleware:       auth.RequireAuth("test-secret-must-not-block-docs"),
		RegisterRootRoutes:   httpserver.RegisterDocsRootRoutes,
		RegisterPublicRoutes: httpserver.RegisterDocsPublicRoutes,
	})
	srv := httptest.NewServer(router)
	defer srv.Close()

	// 1. GET /api/v1/openapi.yaml without Authorization -> 200 YAML with openapi: 3.1.0.
	respSpec, err := http.Get(srv.URL + "/api/v1/openapi.yaml")
	if err != nil {
		t.Fatalf("GET /api/v1/openapi.yaml: %v", err)
	}
	defer respSpec.Body.Close()
	if respSpec.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on openapi.yaml, got %d", respSpec.StatusCode)
	}
	if ct := respSpec.Header.Get("Content-Type"); !strings.Contains(ct, "yaml") {
		t.Fatalf("expected yaml content-type, got %q", ct)
	}
	specBytes, _ := io.ReadAll(respSpec.Body)
	if !strings.Contains(string(specBytes), "openapi: 3.1.0") {
		t.Fatal("expected openapi: 3.1.0 header in served spec")
	}

	// 2. GET /swagger and GET /swagger/index.html without Authorization -> 200 HTML referencing /api/v1/openapi.yaml.
	for _, path := range []string{"/swagger", "/swagger/index.html"} {
		respUI, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		htmlBytes, _ := io.ReadAll(respUI.Body)
		respUI.Body.Close()
		if respUI.StatusCode != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d", path, respUI.StatusCode)
		}
		if ct := respUI.Header.Get("Content-Type"); !strings.Contains(ct, "text/html") {
			t.Fatalf("%s: expected text/html content-type, got %q", path, ct)
		}
		if !strings.Contains(string(htmlBytes), "/api/v1/openapi.yaml") {
			t.Fatalf("%s: expected Swagger UI HTML to reference /api/v1/openapi.yaml", path)
		}
	}
}
