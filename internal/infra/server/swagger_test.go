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
	"go.yaml.in/yaml/v3"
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

func TestOpenAPISpecValidatesR2ContractAndPrivacy(t *testing.T) {
	raw, err := docs.Files.ReadFile("openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}

	var spec struct {
		OpenAPI string `yaml:"openapi"`
		Info    struct {
			Version string `yaml:"version"`
		} `yaml:"info"`
		Paths      map[string]map[string]any `yaml:"paths"`
		Components struct {
			Schemas map[string]struct {
				Properties map[string]map[string]any `yaml:"properties"`
				Required   []string                  `yaml:"required"`
			} `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(raw, &spec); err != nil {
		t.Fatalf("invalid openapi.yaml: %v", err)
	}
	if spec.OpenAPI != "3.0.3" {
		t.Fatalf("openapi version = %q, want 3.0.3", spec.OpenAPI)
	}
	if spec.Info.Version != "0.5.0" {
		t.Fatalf("info.version = %q, want 0.5.0", spec.Info.Version)
	}

	requiredEndpoints := map[string][]string{
		"/api/v1/me":                              {"get", "patch"},
		"/api/v1/me/devices":                      {"post"},
		"/api/v1/families":                        {"get", "post"},
		"/api/v1/families/join":                   {"post"},
		"/api/v1/families/{id}":                   {"get"},
		"/api/v1/families/{id}/invite/rotate":     {"post"},
		"/api/v1/families/{id}/members/{user_id}": {"patch", "delete"},
		"/api/v1/families/{id}/places":            {"get", "post"},
		"/api/v1/families/{id}/places/{place_id}": {"delete"},
		"/api/v1/families/{id}/pings":             {"post"},
		"/api/v1/families/{id}/timeline":          {"get"},
	}
	for path, methods := range requiredEndpoints {
		pathItem, ok := spec.Paths[path]
		if !ok {
			t.Fatalf("missing OpenAPI path %q", path)
		}
		for _, method := range methods {
			if _, ok := pathItem[method]; !ok {
				t.Fatalf("missing method %s on OpenAPI path %q", strings.ToUpper(method), path)
			}
		}
	}

	// Verify 429 rate-limit response is documented on POST /api/v1/families/join.
	joinOp, ok := spec.Paths["/api/v1/families/join"]["post"].(map[string]any)
	if !ok {
		t.Fatal("POST /api/v1/families/join operation is not a map")
	}
	joinResponses, ok := joinOp["responses"].(map[string]any)
	if !ok || joinResponses["429"] == nil {
		t.Fatal("POST /api/v1/families/join must document 429 response")
	}

	// UU PDP privacy invariants: family schemas must not expose phone_e164, fcm_token, or emergency_contact.
	forbiddenFamilyFields := []string{"phone_e164", "fcm_token", "emergency_contact"}
	for _, schemaName := range []string{"Family", "FamilyCreated", "FamilyDetail", "FamilyMember", "FamilyMemberSummary"} {
		schema, ok := spec.Components.Schemas[schemaName]
		if !ok {
			t.Fatalf("missing component schema %q", schemaName)
		}
		for _, field := range forbiddenFamilyFields {
			if _, exists := schema.Properties[field]; exists {
				t.Fatalf("UU PDP violation: schema %q must not contain %q", schemaName, field)
			}
		}
	}

	// DeviceRegistration must not expose token or fcm_token.
	deviceSchema, ok := spec.Components.Schemas["DeviceRegistration"]
	if !ok {
		t.Fatal("missing component schema DeviceRegistration")
	}
	for _, field := range []string{"token", "fcm_token"} {
		if _, exists := deviceSchema.Properties[field]; exists {
			t.Fatalf("security violation: DeviceRegistration must not contain %q", field)
		}
	}

	// Reconciled schema parity checks (FamilyPing.sender_id & FamilyPlace.category).
	pingSchema, ok := spec.Components.Schemas["FamilyPing"]
	if !ok {
		t.Fatal("missing component schema FamilyPing")
	}
	if _, exists := pingSchema.Properties["sender_id"]; !exists {
		t.Fatal("FamilyPing must contain sender_id matching family_pings.sender_id")
	}
	placeSchema, ok := spec.Components.Schemas["FamilyPlace"]
	if !ok {
		t.Fatal("missing component schema FamilyPlace")
	}
	if _, exists := placeSchema.Properties["category"]; !exists {
		t.Fatal("FamilyPlace must contain category")
	}
}
