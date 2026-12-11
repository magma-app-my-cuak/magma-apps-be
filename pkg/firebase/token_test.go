package firebase

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/magma-apps/magma-apps-be/domain/errx"
)

func TestVerifyFirebaseIDToken(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	certificate := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, certificate, certificate, &privateKey.PublicKey, privateKey)
	if err != nil {
		t.Fatal(err)
	}
	encoded := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	certificateServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=300")
		_ = json.NewEncoder(w).Encode(map[string]string{"test-kid": string(encoded)})
	}))
	t.Cleanup(certificateServer.Close)
	verifier := NewVerifier("cuak-test")
	verifier.endpoint = certificateServer.URL
	for _, test := range []struct {
		name     string
		audience string
		keyID    string
		authTime time.Time
		wantErr  bool
	}{
		{"valid", "cuak-test", "test-kid", now.Add(-time.Minute), false},
		{"different project", "other-project", "test-kid", now.Add(-time.Minute), true},
		{"unknown key", "cuak-test", "unknown", now.Add(-time.Minute), true},
		{"future auth time", "cuak-test", "test-kid", now.Add(time.Hour), true},
	} {
		t.Run(test.name, func(t *testing.T) {
			token := jwt.NewWithClaims(jwt.SigningMethodRS256, idClaims{
				RegisteredClaims: jwt.RegisteredClaims{Issuer: "https://securetoken.google.com/cuak-test",
					Subject: "fixture-user", Audience: jwt.ClaimStrings{test.audience},
					IssuedAt: jwt.NewNumericDate(now.Add(-time.Minute)), ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour))},
				AuthTime: jwt.NewNumericDate(test.authTime),
			})
			token.Header["kid"] = test.keyID
			raw, err := token.SignedString(privateKey)
			if err != nil {
				t.Fatal(err)
			}
			uid, err := verifier.Verify(context.Background(), raw)
			if test.wantErr {
				if !errors.Is(err, errx.Unauthorized) {
					t.Fatalf("expected unauthorized, got %v", err)
				}
				return
			}
			if err != nil || uid != "fixture-user" {
				t.Fatalf("unexpected verification result: %q, %v", uid, err)
			}
		})
	}
}
