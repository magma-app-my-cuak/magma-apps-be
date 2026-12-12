package server_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/magma-apps/magma-apps-be/internal/infra/env"
	"github.com/magma-apps/magma-apps-be/internal/infra/server"
)

func TestProductRoutesAreVersionedAndProtected(t *testing.T) {
	httpServer := server.NewHTTPServer("http://localhost:3000")
	httpServer.MountMiddlewares()
	httpServer.MountRoutes(nil, &env.Env{AppEnv: "development"})
	app := httpServer.GetApp()
	for _, test := range []struct {
		method string
		path   string
		want   int
	}{
		{http.MethodGet, "/families", http.StatusNotFound},
		{http.MethodGet, "/v1/families", http.StatusNotFound},
		{http.MethodGet, "/me", http.StatusNotFound},
		{http.MethodPost, "/api/v1/auth/login", http.StatusBadRequest},
		{http.MethodGet, "/api/v1/me", http.StatusUnauthorized},
		{http.MethodPatch, "/api/v1/me", http.StatusUnauthorized},
		{http.MethodPost, "/api/v1/me/devices", http.StatusUnauthorized},
		{http.MethodPost, "/api/v1/operator/auth/login", http.StatusForbidden},
		{http.MethodPost, "/api/v1/operator/auth/logout", http.StatusForbidden},
		{http.MethodGet, "/api/v1/operator/me", http.StatusUnauthorized},
		{http.MethodGet, "/api/v1/operator/regions", http.StatusUnauthorized},
		{http.MethodGet, "/api/v1/operator/dashboard", http.StatusUnauthorized},
		{http.MethodGet, "/api/v1/operator/map", http.StatusUnauthorized},
		{http.MethodGet, "/api/v1/operator/families", http.StatusUnauthorized},
		{http.MethodGet, "/api/v1/operator/families/id", http.StatusUnauthorized},
		{http.MethodGet, "/api/v1/operator/hazard-layers", http.StatusUnauthorized},
		{http.MethodPost, "/api/v1/operator/broadcasts/preview", http.StatusUnauthorized},
		{http.MethodPost, "/api/v1/operator/broadcasts", http.StatusUnauthorized},
		{http.MethodGet, "/api/v1/operator/broadcasts/id", http.StatusUnauthorized},
		{http.MethodGet, "/api/v1/hazards/volcanoes", http.StatusUnauthorized},
		{http.MethodGet, "/demo/command-center", http.StatusNotFound},
		{http.MethodPost, "/api/v1/families", http.StatusUnauthorized},
		{http.MethodGet, "/api/v1/families", http.StatusUnauthorized},
		{http.MethodPost, "/api/v1/families/join", http.StatusUnauthorized},
		{http.MethodGet, "/api/v1/families/id", http.StatusUnauthorized},
		{http.MethodPost, "/api/v1/families/id/invite/rotate", http.StatusUnauthorized},
		{http.MethodPatch, "/api/v1/families/id/members/uid", http.StatusUnauthorized},
		{http.MethodDelete, "/api/v1/families/id/members/uid", http.StatusUnauthorized},
		{http.MethodGet, "/api/v1/families/id/places", http.StatusUnauthorized},
		{http.MethodPost, "/api/v1/families/id/places", http.StatusUnauthorized},
		{http.MethodDelete, "/api/v1/families/id/places/pid", http.StatusUnauthorized},
		{http.MethodPost, "/api/v1/families/id/pings", http.StatusUnauthorized},
		{http.MethodGet, "/api/v1/families/id/timeline", http.StatusUnauthorized},
		{http.MethodGet, "/api/v1/families/id/map", http.StatusUnauthorized},
		{http.MethodPost, "/api/v1/locations", http.StatusUnauthorized},
		{http.MethodPost, "/api/v1/families/id/checkins", http.StatusUnauthorized},
		{http.MethodPost, "/api/v1/families/id/sos", http.StatusUnauthorized},
		{http.MethodPost, "/api/v1/sos/id/resolve", http.StatusUnauthorized},
	} {
		t.Run(test.method+" "+test.path, func(t *testing.T) {
			res, err := app.Test(httptest.NewRequest(test.method, test.path, nil))
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != test.want {
				t.Fatalf("got status %d, want %d", res.StatusCode, test.want)
			}
		})
	}
}

func TestOperatorCORSIsLimitedToConfiguredOrigin(t *testing.T) {
	const allowedOrigin = "http://localhost:3000"
	httpServer := server.NewHTTPServer(allowedOrigin + "/")
	httpServer.MountMiddlewares()
	httpServer.MountRoutes(nil, &env.Env{AppEnv: "development"})
	app := httpServer.GetApp()
	for _, test := range []struct {
		name   string
		path   string
		origin string
		allow  bool
	}{
		{"configured origin", "/api/v1/operator/auth/login", allowedOrigin, true},
		{"other origin", "/api/v1/operator/auth/login", "http://localhost:3001", false},
		{"mobile route", "/api/v1/auth/login", allowedOrigin, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodOptions, test.path, nil)
			req.Header.Set("Origin", test.origin)
			req.Header.Set("Access-Control-Request-Method", http.MethodPost)
			req.Header.Set("Access-Control-Request-Headers", "Content-Type, Idempotency-Key")
			res, err := app.Test(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			allowOrigin := res.Header.Get("Access-Control-Allow-Origin")
			if !test.allow {
				if allowOrigin != "" {
					t.Fatalf("unexpected allowed origin %q", allowOrigin)
				}
				return
			}
			if res.StatusCode != http.StatusNoContent || allowOrigin != allowedOrigin || res.Header.Get("Access-Control-Allow-Credentials") != "true" {
				t.Fatalf("unexpected preflight status or headers: %d, %#v", res.StatusCode, res.Header)
			}
			if !strings.Contains(strings.ToLower(res.Header.Get("Access-Control-Allow-Headers")), "idempotency-key") {
				t.Fatal("preflight should accept Idempotency-Key")
			}
		})
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/operator/me", nil)
	req.Header.Set("Origin", allowedOrigin)
	res, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized || res.Header.Get("Access-Control-Allow-Origin") != allowedOrigin || res.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("expected CORS and no-store on unauthorized requests: %d, %#v", res.StatusCode, res.Header)
	}
}

func TestLoginRateLimitStillApplies(t *testing.T) {
	httpServer := server.NewHTTPServer("")
	httpServer.MountMiddlewares()
	httpServer.MountRoutes(nil, &env.Env{AppEnv: "development"})
	app := httpServer.GetApp()
	for attempt := 1; attempt <= 16; attempt++ {
		res, err := app.Test(httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		want := http.StatusBadRequest
		if attempt > 15 {
			want = http.StatusTooManyRequests
		}
		if res.StatusCode != want {
			t.Fatalf("attempt %d returned %d, want %d", attempt, res.StatusCode, want)
		}
	}
}

func TestDemoCommandCenterAssetsAreServedInDevelopment(t *testing.T) {
	s := server.NewHTTPServer("")
	s.MountMiddlewares()
	s.MountRoutes(nil, &env.Env{AppEnv: "development", DemoMode: true})
	for _, path := range []string{"/demo/command-center", "/demo/command-center.js", "/demo/command-center.css"} {
		res, err := s.GetApp().Test(httptest.NewRequest(http.MethodGet, path, nil))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusOK || res.Header.Get("Content-Security-Policy") == "" {
			t.Fatalf("unexpected status or headers for %s: %d %v", path, res.StatusCode, res.Header)
		}
	}
}
