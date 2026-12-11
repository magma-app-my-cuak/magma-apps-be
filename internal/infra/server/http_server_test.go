package server_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/magma-apps/magma-apps-be/internal/infra/server"
	"github.com/magma-apps/magma-apps-be/internal/middlewares"
)

type databaseUnavailable struct{}

func (databaseUnavailable) PingContext(context.Context) error {
	return errors.New("private database connection details")
}

func TestMountMiddlewaresAddsRequestIDAndDeadlineToContext(t *testing.T) {
	httpServer := server.NewHTTPServer("")
	httpServer.MountMiddlewares()
	app := httpServer.GetApp()
	app.Get("/test", func(ctx fiber.Ctx) error {
		if _, ok := ctx.Context().Deadline(); !ok {
			return fiber.ErrInternalServerError
		}
		return ctx.SendString(middlewares.RequestIDFromContext(ctx.Context()))
	})
	const requestID = "test-id"
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("X-Request-ID", requestID)
	res, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body strings.Builder
	if _, err := io.Copy(&body, res.Body); err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK || body.String() != requestID || res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("unexpected middleware result: %d, %q", res.StatusCode, body.String())
	}
}

func TestHealthAndReadinessDuringDatabaseOutage(t *testing.T) {
	httpServer := server.NewHTTPServer("")
	httpServer.MountMiddlewares()
	httpServer.MountOperationalRoutes(databaseUnavailable{})
	app := httpServer.GetApp()
	for _, tc := range []struct {
		path   string
		code   int
		status string
	}{
		{"/healthz", http.StatusOK, "ok"},
		{"/readyz", http.StatusServiceUnavailable, "unavailable"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			res, err := app.Test(httptest.NewRequest(http.MethodGet, tc.path, nil))
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			var body struct {
				RequestID string            `json:"request_id"`
				Payload   map[string]string `json:"payload"`
			}
			if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if res.StatusCode != tc.code || body.RequestID == "" || body.Payload["status"] != tc.status || len(body.Payload) != 1 {
				t.Fatalf("unexpected status, request ID or payload: %d %#v", res.StatusCode, body)
			}
			if strings.TrimSpace(res.Header.Get("X-Request-ID")) != body.RequestID {
				t.Fatal("request ID differs between header and body")
			}
		})
	}
}
