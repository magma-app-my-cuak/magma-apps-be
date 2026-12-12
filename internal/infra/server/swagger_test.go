package server_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/magma-apps/magma-apps-be/docs"
	"github.com/magma-apps/magma-apps-be/internal/infra/server"
)

func TestDocumentationRoutesServeEmbeddedSwaggerUI(t *testing.T) {
	s := server.NewHTTPServer("")
	s.MountMiddlewares()
	s.MountDocumentationRoutes()
	app := s.GetApp()
	spec, err := docs.Files.ReadFile("openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		path, contentType, marker string
	}{
		{"/docs", "text/html", `id="swagger-ui"`},
		{"/docs/swagger-ui.css", "text/css", ".swagger-ui"},
		{"/docs/swagger-ui-bundle.js", "text/javascript", "SwaggerUIBundle"},
		{"/docs/initialize.js", "text/javascript", `url: "/openapi.yaml"`},
		{"/openapi.yaml", "application/yaml", "openapi: 3.0.3"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			res, err := app.Test(httptest.NewRequest(http.MethodGet, tc.path, nil))
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			body, err := io.ReadAll(res.Body)
			if err != nil {
				t.Fatal(err)
			}
			if res.StatusCode != http.StatusOK || !strings.HasPrefix(res.Header.Get("Content-Type"), tc.contentType) ||
				!bytes.Contains(body, []byte(tc.marker)) {
				t.Fatalf("unexpected response: HTTP %d, content type %q", res.StatusCode, res.Header.Get("Content-Type"))
			}
			if tc.path == "/openapi.yaml" && !bytes.Equal(body, spec) {
				t.Fatal("served specification differs from the repository specification")
			}
		})
	}

	res, err := app.Test(httptest.NewRequest(http.MethodGet, "/swagger", nil))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusTemporaryRedirect || res.Header.Get("Location") != "/docs" {
		t.Fatalf("unexpected redirect: HTTP %d, location %q", res.StatusCode, res.Header.Get("Location"))
	}
}
