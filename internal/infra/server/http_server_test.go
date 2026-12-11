package server_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/magma-apps/magma-apps-be/internal/infra/server"
)

type databaseUnavailable struct{}

func (databaseUnavailable) PingContext(context.Context) error {
	return errors.New("private database connection details")
}

func TestHealthAndReadinessDuringDatabaseOutage(t *testing.T) {
	app := server.NewHTTPServer(databaseUnavailable{})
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
