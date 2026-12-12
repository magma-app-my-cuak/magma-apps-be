package identity_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
	"github.com/magma-apps/magma-apps-be/internal/app/identity/controller"
	"github.com/magma-apps/magma-apps-be/internal/app/identity/service"
	"github.com/magma-apps/magma-apps-be/internal/infra/server"
	"github.com/magma-apps/magma-apps-be/internal/middlewares"
)

func setupIdentityApp(t *testing.T, repo *identityRepoStub) (*fiber.App, string) {
	t.Helper()
	const mobileKey = "test-mobile-jwt-secret-key-at-least-32-bytes"
	const demoKey = "test-demo-mobile-token-at-least-32-bytes"
	repo.userExists = true
	svc := service.NewIdentityServiceWithTransactor(repo, &spyTransactor{}, nil, mobileKey, demoKey, true)
	session, err := svc.LoginMobile(t.Context(), dto.MobileLoginRequest{DemoToken: demoKey})
	if err != nil {
		t.Fatalf("failed to mint mobile session: %v", err)
	}
	httpServer := server.NewHTTPServer("")
	httpServer.MountMiddlewares()
	mw := middlewares.NewMiddleware(svc, "")
	app := httpServer.GetApp()
	controller.InitIdentityController(app.Group("/api/v1"), svc, mw, false)
	return app, session.AccessToken
}

func doIdentityReq(t *testing.T, app *fiber.App, method, path, token, body string) (int, []byte) {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = bytes.NewBufferString(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, raw
}

func TestIdentityProfileAndDeviceRoutesRequireAuth(t *testing.T) {
	repo := &identityRepoStub{}
	httpServer, _ := setupIdentityApp(t, repo)

	for _, tc := range []struct {
		method string
		path   string
		token  string
	}{
		{http.MethodGet, "/api/v1/me", ""},
		{http.MethodPatch, "/api/v1/me", ""},
		{http.MethodPost, "/api/v1/me/devices", ""},
		{http.MethodGet, "/api/v1/me", "invalid.jwt.token"},
		{http.MethodPatch, "/api/v1/me", "invalid.jwt.token"},
		{http.MethodPost, "/api/v1/me/devices", "invalid.jwt.token"},
	} {
		status, _ := doIdentityReq(t, httpServer, tc.method, tc.path, tc.token, `{}`)
		if status != http.StatusUnauthorized {
			t.Fatalf("%s %s (token=%q) returned %d, want 401", tc.method, tc.path, tc.token, status)
		}
	}
}

func TestGetProfileEndpoint(t *testing.T) {
	demoID := uuid.MustParse("00000000-0000-4000-8000-000000000001")
	phone := "+6281234567890"
	contact := "Ibu (+628111111111)"
	repo := &identityRepoStub{
		profile: dto.UserProfile{
			ID:               demoID,
			DisplayName:      "Pengguna CUAK",
			PhoneE164:        &phone,
			EmergencyContact: &contact,
			SharingMode:      "always",
		},
	}
	httpServer, token := setupIdentityApp(t, repo)

	status, raw := doIdentityReq(t, httpServer, http.MethodGet, "/api/v1/me", token, "")
	if status != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", status, string(raw))
	}
	var env struct {
		RequestID string          `json:"request_id"`
		Payload   dto.UserProfile `json:"payload"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	if env.RequestID == "" || env.Payload.ID != demoID || env.Payload.DisplayName != "Pengguna CUAK" ||
		env.Payload.EmergencyContact == nil || *env.Payload.EmergencyContact != contact {
		t.Fatalf("unexpected response envelope: %+v", env)
	}

	repo.getErr = errx.NotFound
	status, _ = doIdentityReq(t, httpServer, http.MethodGet, "/api/v1/me", token, "")
	if status != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", status)
	}
}

func TestPatchProfileEndpoint(t *testing.T) {
	demoID := uuid.MustParse("00000000-0000-4000-8000-000000000001")
	repo := &identityRepoStub{
		profile: dto.UserProfile{
			ID:          demoID,
			DisplayName: "Budi",
			SharingMode: "emergency_only",
		},
	}
	httpServer, token := setupIdentityApp(t, repo)

	status, _ := doIdentityReq(t, httpServer, http.MethodPatch, "/api/v1/me", token, `{bad`)
	if status != http.StatusBadRequest {
		t.Fatalf("expected 400 on malformed JSON, got %d", status)
	}

	for _, body := range []string{`{}`, `{"sharing_mode":"off"}`, `{"display_name":null}`, `{"display_name":"Bad\u0000Name"}`, `{"emergency_contact":"Ibu\u0000"}`} {
		status, _ := doIdentityReq(t, httpServer, http.MethodPatch, "/api/v1/me", token, body)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("body %s returned %d, want 422", body, status)
		}
	}
	if repo.updateProfileCalls != 0 {
		t.Fatalf("expected 0 repo update calls on 422 payloads, got %d", repo.updateProfileCalls)
	}

	status, raw := doIdentityReq(t, httpServer, http.MethodPatch, "/api/v1/me", token, `{"display_name":"Budi","sharing_mode":"emergency_only"}`)
	if status != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", status, string(raw))
	}
	if repo.lastUpdateInput.SetEmergencyContact {
		t.Fatalf("expected omitted emergency_contact to stay unset")
	}

	status, _ = doIdentityReq(t, httpServer, http.MethodPatch, "/api/v1/me", token, `{"emergency_contact":null}`)
	if status != http.StatusOK {
		t.Fatalf("expected 200 on clear, got %d", status)
	}
	if !repo.lastUpdateInput.SetEmergencyContact || repo.lastUpdateInput.EmergencyContact != nil {
		t.Fatalf("expected emergency_contact cleared to nil, got %+v", repo.lastUpdateInput)
	}
}

func TestRegisterDeviceEndpointNeverExposesToken(t *testing.T) {
	const rawSecretToken = "fcm-secret-device-token-xyz"
	deviceID := uuid.New()
	now := time.Date(2026, 12, 12, 8, 0, 0, 0, time.UTC)
	repo := &identityRepoStub{
		upsertReg: dto.DeviceRegistration{
			ID:        deviceID,
			Platform:  "android",
			UpdatedAt: now,
		},
	}
	httpServer, token := setupIdentityApp(t, repo)

	status, _ := doIdentityReq(t, httpServer, http.MethodPost, "/api/v1/me/devices", token, `{bad`)
	if status != http.StatusBadRequest {
		t.Fatalf("expected 400 on malformed JSON, got %d", status)
	}

	for _, body := range []string{`{}`, `{"token":"","platform":"android"}`, `{"token":"abc","platform":"windows"}`, `{"token":"fcm\u0000tok","platform":"android"}`} {
		status, _ := doIdentityReq(t, httpServer, http.MethodPost, "/api/v1/me/devices", token, body)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("body %s returned %d, want 422", body, status)
		}
	}
	if repo.upsertDeviceCalls != 0 {
		t.Fatalf("expected 0 repo upsert calls on 422 payloads, got %d", repo.upsertDeviceCalls)
	}

	status, raw := doIdentityReq(t, httpServer, http.MethodPost, "/api/v1/me/devices", token, `{"token":"`+rawSecretToken+`","platform":"android"}`)
	if status != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", status, string(raw))
	}
	bodyStr := string(raw)
	if strings.Contains(bodyStr, `"token"`) || strings.Contains(bodyStr, `"fcm_token"`) || strings.Contains(bodyStr, rawSecretToken) {
		t.Fatalf("device registration response leaked token material: %s", bodyStr)
	}
	var env struct {
		RequestID string                   `json:"request_id"`
		Payload   dto.DeviceRegistration `json:"payload"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	if env.RequestID == "" || env.Payload.ID != deviceID || env.Payload.Platform != "android" || !env.Payload.UpdatedAt.Equal(now) {
		t.Fatalf("unexpected device registration payload: %+v", env)
	}
}
