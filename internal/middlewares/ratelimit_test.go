package middlewares_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/magma-apps/magma-apps-be/internal/middlewares"
	"github.com/magma-apps/magma-apps-be/pkg/helpers/http/response"
)

func TestRateLimitJoinAllowsTwelveAndRejectsThirteenth(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: response.Error})
	mw := middlewares.NewMiddleware(nil, "")
	app.Post("/api/v1/families/join", mw.RateLimitJoin(), func(c fiber.Ctx) error {
		return response.SendResponse(c, http.StatusOK, fiber.Map{"status": "ok"})
	})

	for attempt := 1; attempt <= 13; attempt++ {
		res, err := app.Test(httptest.NewRequest(http.MethodPost, "/api/v1/families/join", nil))
		if err != nil {
			t.Fatal(err)
		}
		if attempt <= 12 {
			res.Body.Close()
			if res.StatusCode != http.StatusOK {
				t.Fatalf("attempt %d returned %d, want %d", attempt, res.StatusCode, http.StatusOK)
			}
			continue
		}

		var body struct {
			Payload struct {
				Error struct {
					Code int `json:"code"`
				} `json:"error"`
			} `json:"payload"`
		}
		err = json.NewDecoder(res.Body).Decode(&body)
		res.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != http.StatusTooManyRequests || body.Payload.Error.Code != http.StatusTooManyRequests {
			t.Fatalf("attempt %d returned HTTP %d (error.code=%d), want 429", attempt, res.StatusCode, body.Payload.Error.Code)
		}
	}

	// Ensure another Middleware instance gets its own isolated join limiter.
	isolatedApp := fiber.New(fiber.Config{ErrorHandler: response.Error})
	isolatedMW := middlewares.NewMiddleware(nil, "")
	isolatedApp.Post("/api/v1/families/join", isolatedMW.RateLimitJoin(), func(c fiber.Ctx) error {
		return response.SendResponse(c, http.StatusOK, fiber.Map{"status": "ok"})
	})
	res, err := isolatedApp.Test(httptest.NewRequest(http.MethodPost, "/api/v1/families/join", nil))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("isolated middleware first attempt returned %d, want 200", res.StatusCode)
	}
}
