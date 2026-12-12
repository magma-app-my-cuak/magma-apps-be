package firebase

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
)

func generateServiceAccountJSON(t *testing.T, key *rsa.PrivateKey, pkcs1 bool, projectID, clientEmail, tokenURI string) string {
	t.Helper()
	var block *pem.Block
	if pkcs1 {
		block = &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}
	} else {
		der, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			t.Fatal(err)
		}
		block = &pem.Block{Type: "PRIVATE KEY", Bytes: der}
	}
	payload := map[string]string{
		"type":         "service_account",
		"project_id":   projectID,
		"client_email": clientEmail,
		"private_key":  string(pem.EncodeToMemory(block)),
		"token_uri":    tokenURI,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestFCMClientDisabledNoOp(t *testing.T) {
	client, err := NewFCMClient("   ", " \t\n ")
	if err != nil {
		t.Fatalf("expected nil error for empty FCM config, got %v", err)
	}
	if client.Enabled() {
		t.Fatal("expected Enabled() == false when credentials are empty")
	}
	if err := client.Send(context.Background(), dto.PushMessage{
		Token:     "secret-device-token",
		Title:     "Test",
		Body:      "Body",
		ChannelID: "cuak_family_sos",
	}); err != nil {
		t.Fatalf("expected no-op Send to succeed, got %v", err)
	}
}

func TestFCMClientConfigPrecedenceAndKeyFormats(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpDir := t.TempDir()
	pathFile := filepath.Join(tmpDir, "sa.json")
	pathJSON := generateServiceAccountJSON(t, key, true, "path-project", "path@example.iam.gserviceaccount.com", "https://oauth2.googleapis.com/token")
	if err := os.WriteFile(pathFile, []byte(pathJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	inlineJSON := generateServiceAccountJSON(t, key, false, "inline-project", "inline@example.iam.gserviceaccount.com", "")
	client, err := NewFCMClient("  "+inlineJSON+"  ", pathFile)
	if err != nil {
		t.Fatalf("unexpected error with JSON + path: %v", err)
	}
	if !client.Enabled() || client.projectID != "inline-project" || client.tokenURI != defaultGoogleTokenURI {
		t.Fatalf("expected inline JSON precedence + default token_uri, got project=%q tokenURI=%q", client.projectID, client.tokenURI)
	}

	fromPath, err := NewFCMClient("", pathFile)
	if err != nil {
		t.Fatalf("expected PKCS#1 path load to succeed, got %v", err)
	}
	if !fromPath.Enabled() || fromPath.projectID != "path-project" {
		t.Fatalf("unexpected path client state: %+v", fromPath)
	}

	if _, err := NewFCMClient("", filepath.Join(tmpDir, "missing.json")); err == nil {
		t.Fatal("expected error for missing service account path")
	}
}

func TestFCMClientOAuthCachingAndRetryOn401(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}

	var tokenCalls atomic.Int32
	var sendCalls atomic.Int32
	var forceUnauthorized atomic.Bool
	var lastAuthHeader atomic.Value
	var lastEnvelope fcmEnvelope

	oauthServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Fatalf("parse oauth form: %v", err)
		}
		if r.PostForm.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" {
			t.Fatalf("unexpected grant_type: %q", r.PostForm.Get("grant_type"))
		}
		assertion := r.PostForm.Get("assertion")
		claims := &oauthAssertionClaims{}
		parsed, err := jwt.ParseWithClaims(assertion, claims, func(*jwt.Token) (any, error) {
			return &key.PublicKey, nil
		}, jwt.WithValidMethods([]string{"RS256"}))
		if err != nil || !parsed.Valid {
			t.Fatalf("invalid RS256 oauth assertion: %v", err)
		}
		if claims.Issuer != "fcm@cuak.iam.gserviceaccount.com" || claims.Scope != fcmMessagingScope {
			t.Fatalf("unexpected assertion claims: %+v", claims)
		}

		n := tokenCalls.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "oauth-token-" + string(rune('0'+n)),
			"expires_in":   120,
		})
	}))
	defer oauthServer.Close()

	fcmServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastAuthHeader.Store(r.Header.Get("Authorization"))
		call := sendCalls.Add(1)
		if err := json.NewDecoder(r.Body).Decode(&lastEnvelope); err != nil {
			t.Fatalf("decode fcm body: %v", err)
		}
		if forceUnauthorized.Load() && call == 3 {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":401,"status":"UNAUTHENTICATED"}}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"name":"projects/find-my-cuak/messages/1"}`))
	}))
	defer fcmServer.Close()

	saJSON := generateServiceAccountJSON(t, key, false, "find-my-cuak", "fcm@cuak.iam.gserviceaccount.com", oauthServer.URL)
	client, err := NewFCMClient(saJSON, "")
	if err != nil {
		t.Fatal(err)
	}
	client.sendURL = fcmServer.URL

	msg := dto.PushMessage{
		Token:     "device-token-abc",
		Title:     "DARURAT SOS KELUARGA",
		Body:      "Andi mengaktifkan SOS",
		Data:      map[string]string{"event_type": "sos_started", "sos_id": "sos-1"},
		ChannelID: "cuak_family_sos",
	}
	if err := client.Send(context.Background(), msg); err != nil {
		t.Fatalf("first send failed: %v", err)
	}
	if err := client.Send(context.Background(), msg); err != nil {
		t.Fatalf("second cached send failed: %v", err)
	}
	if tokenCalls.Load() != 1 {
		t.Fatalf("expected OAuth token to be cached across sends, got %d token requests", tokenCalls.Load())
	}
	if lastEnvelope.Message.Token != "device-token-abc" ||
		lastEnvelope.Message.Notification == nil ||
		lastEnvelope.Message.Notification.Title != "DARURAT SOS KELUARGA" ||
		lastEnvelope.Message.Android == nil ||
		lastEnvelope.Message.Android.Notification == nil ||
		lastEnvelope.Message.Android.Notification.ChannelID != "cuak_family_sos" {
		t.Fatalf("unexpected FCM payload: %+v", lastEnvelope)
	}

	// Simulate 401 triggering refresh + single retry.
	forceUnauthorized.Store(true)
	if err := client.Send(context.Background(), msg); err != nil {
		t.Fatalf("expected 401 retry to succeed, got %v", err)
	}
	if tokenCalls.Load() != 2 || sendCalls.Load() != 4 {
		t.Fatalf("expected 2 token fetches and 4 send calls after 401 retry, got token=%d send=%d", tokenCalls.Load(), sendCalls.Load())
	}
	if lastAuthHeader.Load() != "Bearer oauth-token-2" {
		t.Fatalf("expected refreshed bearer token, got %v", lastAuthHeader.Load())
	}

	// Simulate expired cache triggering refresh.
	client.mu.Lock()
	client.tokenExpiry = time.Now().Add(-time.Second)
	client.mu.Unlock()
	forceUnauthorized.Store(false)
	if err := client.Send(context.Background(), msg); err != nil {
		t.Fatalf("expected expired-token refresh send to succeed, got %v", err)
	}
	if tokenCalls.Load() != 3 {
		t.Fatalf("expected 3rd token fetch after expiry, got %d", tokenCalls.Load())
	}
}

func TestFCMClientErrorClassificationAndNoTokenLeak(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	oauthServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "tok", "expires_in": 3600})
	}))
	defer oauthServer.Close()

	var statusCode atomic.Int32
	var respBody atomic.Value
	fcmServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(int(statusCode.Load()))
		_, _ = w.Write([]byte(respBody.Load().(string)))
	}))
	defer fcmServer.Close()

	client, err := NewFCMClient(generateServiceAccountJSON(t, key, false, "find-my-cuak", "fcm@cuak.iam.gserviceaccount.com", oauthServer.URL), "")
	if err != nil {
		t.Fatal(err)
	}
	client.sendURL = fcmServer.URL

	const secretToken = "super-secret-fcm-device-token-12345"

	cases := []struct {
		name             string
		code             int
		body             string
		wantUnregistered bool
		wantRetryable    bool
	}{
		{
			name:             "404 UNREGISTERED",
			code:             http.StatusNotFound,
			body:             `{"error":{"code":404,"status":"NOT_FOUND","details":[{"errorCode":"UNREGISTERED"}]}}`,
			wantUnregistered: true,
			wantRetryable:    false,
		},
		{
			name:             "404 plain NOT_FOUND",
			code:             http.StatusNotFound,
			body:             `{"error":{"code":404,"status":"NOT_FOUND"}}`,
			wantUnregistered: true,
			wantRetryable:    false,
		},
		{
			name:             "429 rate limited",
			code:             http.StatusTooManyRequests,
			body:             `{"error":{"code":429,"status":"RESOURCE_EXHAUSTED","details":[{"errorCode":"QUOTA_EXCEEDED"}]}}`,
			wantUnregistered: false,
			wantRetryable:    true,
		},
		{
			name:             "503 unavailable",
			code:             http.StatusServiceUnavailable,
			body:             `{"error":{"code":503,"status":"UNAVAILABLE"}}`,
			wantUnregistered: false,
			wantRetryable:    true,
		},
		{
			name:             "400 invalid argument",
			code:             http.StatusBadRequest,
			body:             `{"error":{"code":400,"status":"INVALID_ARGUMENT","details":[{"errorCode":"INVALID_ARGUMENT"}]}}`,
			wantUnregistered: false,
			wantRetryable:    false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			statusCode.Store(int32(tc.code))
			respBody.Store(tc.body)
			err := client.Send(context.Background(), dto.PushMessage{Token: secretToken, Title: "t", Body: "b"})
			if err == nil {
				t.Fatal("expected error")
			}
			if strings.Contains(err.Error(), secretToken) {
				t.Fatalf("error string leaked FCM token: %q", err.Error())
			}
			if got := errors.Is(err, errx.FCMTokenUnregistered); got != tc.wantUnregistered {
				t.Fatalf("errors.Is(errx.FCMTokenUnregistered) = %v, want %v (err=%v)", got, tc.wantUnregistered, err)
			}
			if got := errors.Is(err, ErrTokenUnregistered); got != tc.wantUnregistered {
				t.Fatalf("errors.Is(ErrTokenUnregistered) = %v, want %v", got, tc.wantUnregistered)
			}
			var fcmErr *FCMError
			if !errors.As(err, &fcmErr) {
				t.Fatalf("expected *FCMError, got %T", err)
			}
			if fcmErr.Retryable != tc.wantRetryable {
				t.Fatalf("Retryable = %v, want %v", fcmErr.Retryable, tc.wantRetryable)
			}
		})
	}
}
