package firebase

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/magma-apps/magma-apps-be/domain/errx"
)

const googleCertificates = "https://www.googleapis.com/robot/v1/metadata/x509/securetoken@system.gserviceaccount.com"

type Verifier struct {
	projectID string
	endpoint  string
	client    *http.Client
	mu        sync.Mutex
	keys      map[string]*rsa.PublicKey
	expiresAt time.Time
}

func NewVerifier(projectID string) *Verifier {
	return &Verifier{projectID: projectID, endpoint: googleCertificates, client: &http.Client{Timeout: 4 * time.Second}}
}

type idClaims struct {
	jwt.RegisteredClaims
	AuthTime *jwt.NumericDate `json:"auth_time"`
}

func (v *Verifier) Verify(ctx context.Context, raw string) (string, error) {
	now := time.Now()
	claims := &idClaims{}
	_, err := jwt.ParseWithClaims(raw, claims, func(token *jwt.Token) (any, error) {
		kid, ok := token.Header["kid"].(string)
		if !ok || kid == "" || len(kid) > 128 {
			return nil, errx.Unauthorized
		}
		return v.key(ctx, kid)
	}, jwt.WithValidMethods([]string{"RS256"}), jwt.WithIssuer("https://securetoken.google.com/"+v.projectID),
		jwt.WithAudience(v.projectID), jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithTimeFunc(func() time.Time { return now }))
	if errors.Is(err, errx.Unavailable) {
		return "", errx.Unavailable
	}
	if err != nil || claims.Subject == "" || len(claims.Subject) > 128 || len(claims.Audience) != 1 ||
		claims.IssuedAt == nil || claims.AuthTime == nil || claims.AuthTime.Time.After(now) {
		return "", errx.Unauthorized
	}
	return claims.Subject, nil
}

func (v *Verifier) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !time.Now().Before(v.expiresAt) {
		if err := v.refreshKeys(ctx); err != nil {
			return nil, err
		}
	}
	key, ok := v.keys[kid]
	if !ok {
		return nil, errx.Unauthorized
	}
	return key, nil
}

func (v *Verifier) refreshKeys(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.endpoint, nil)
	if err != nil {
		return errx.Unavailable
	}
	res, err := v.client.Do(req)
	if err != nil {
		return errx.Unavailable
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errx.Unavailable
	}
	var certificates map[string]string
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&certificates); err != nil {
		return errx.Unavailable
	}
	keys := make(map[string]*rsa.PublicKey, len(certificates))
	for kid, encoded := range certificates {
		block, _ := pem.Decode([]byte(encoded))
		if block == nil {
			continue
		}
		certificate, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			continue
		}
		if publicKey, ok := certificate.PublicKey.(*rsa.PublicKey); ok {
			keys[kid] = publicKey
		}
	}
	if len(keys) == 0 {
		return errx.Unavailable
	}
	v.keys = keys
	v.expiresAt = time.Now().Add(cacheTTL(res.Header.Get("Cache-Control"), res.Header.Get("Age")))
	return nil
}

func cacheTTL(control, ageHeader string) time.Duration {
	age, _ := strconv.ParseInt(ageHeader, 10, 32)
	for _, directive := range strings.Split(control, ",") {
		if raw, ok := strings.CutPrefix(strings.TrimSpace(directive), "max-age="); ok {
			if seconds, err := strconv.ParseInt(raw, 10, 32); err == nil {
				return time.Duration(max(0, seconds-max(0, age))) * time.Second
			}
		}
	}
	return 0
}
