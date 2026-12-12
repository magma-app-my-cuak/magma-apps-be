package server_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/magma-apps/magma-apps-be/domain/errx"
	"github.com/magma-apps/magma-apps-be/internal/infra/server"
)

func TestBroadcastConflictAndInternalErrorsHaveSafeMessages(t *testing.T) {
	for _, test := range []struct {
		name    string
		err     error
		status  int
		message string
	}{
		{"expired preview", fmt.Errorf("internal context: %w", errx.BroadcastPreviewChanged), 409, errx.BroadcastPreviewChanged.Error()},
		{"idempotency conflict", errx.Conflict, 409, errx.Conflict.Error()},
		{"database error", &pgconn.PgError{Code: "42P01", Message: "private query context"}, 500, http.StatusText(500)},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := server.NewHTTPServer("")
			s.MountMiddlewares()
			app := s.GetApp()
			app.Get("/probe", func(fiber.Ctx) error { return test.err })
			res, err := app.Test(httptest.NewRequest(http.MethodGet, "/probe", nil))
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			var body struct {
				RequestID string `json:"request_id"`
				Payload   struct {
					Error struct {
						Code    int
						Message string
					}
				} `json:"payload"`
			}
			if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if res.StatusCode != test.status || body.RequestID == "" ||
				body.Payload.Error.Code != test.status || body.Payload.Error.Message != test.message {
				t.Fatalf("unexpected error envelope: HTTP %d %+v", res.StatusCode, body)
			}
		})
	}
}
