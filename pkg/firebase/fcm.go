package firebase

import (
	"bytes"
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
)

const (
	defaultGoogleTokenURI = "https://oauth2.googleapis.com/token"
	fcmMessagingScope     = "https://www.googleapis.com/auth/firebase.messaging"
)

var ErrTokenUnregistered = errx.FCMTokenUnregistered

type FCMError struct {
	StatusCode   int
	Status       string
	ErrorCode    string
	Retryable    bool
	Unregistered bool
	cause        error
}

func (e *FCMError) Error() string {
	if e == nil {
		return ""
	}
	parts := make([]string, 0, 3)
	if e.StatusCode > 0 {
		parts = append(parts, fmt.Sprintf("status=%d", e.StatusCode))
	}
	if e.Status != "" {
		parts = append(parts, "grpc_status="+e.Status)
	}
	if e.ErrorCode != "" {
		parts = append(parts, "error_code="+e.ErrorCode)
	}
	if len(parts) == 0 && e.cause != nil {
		return "fcm request failed: network error"
	}
	if len(parts) == 0 {
		return "fcm request failed"
	}
	return "fcm request failed (" + strings.Join(parts, ", ") + ")"
}

func (e *FCMError) Unwrap() error {
	if e == nil {
		return nil
	}
	if e.Unregistered {
		return ErrTokenUnregistered
	}
	return e.cause
}

func (e *FCMError) Is(target error) bool {
	if e == nil {
		return false
	}
	return e.Unregistered && (target == ErrTokenUnregistered || target == errx.FCMTokenUnregistered)
}

func (e *FCMError) IsRetryable() bool {
	return e != nil && e.Retryable
}

type FCMClient struct {
	enabled     bool
	projectID   string
	clientEmail string
	privateKey  *rsa.PrivateKey
	tokenURI    string
	sendURL     string
	httpClient  *http.Client

	mu          sync.Mutex
	accessToken string
	tokenExpiry time.Time
	refreshSkew time.Duration
}

var _ contracts.FCMSender = (*FCMClient)(nil)

type serviceAccountConfig struct {
	Type        string `json:"type"`
	ProjectID   string `json:"project_id"`
	PrivateKey  string `json:"private_key"`
	ClientEmail string `json:"client_email"`
	TokenURI    string `json:"token_uri"`
}

func NewFCMClient(serviceAccountJSON, serviceAccountPath string) (*FCMClient, error) {
	trimmedJSON := strings.TrimSpace(serviceAccountJSON)
	trimmedPath := strings.TrimSpace(serviceAccountPath)
	if trimmedJSON == "" && trimmedPath == "" {
		return &FCMClient{enabled: false}, nil
	}

	var raw []byte
	if trimmedJSON != "" {
		raw = []byte(trimmedJSON)
	} else {
		var err error
		raw, err = os.ReadFile(trimmedPath)
		if err != nil {
			return nil, fmt.Errorf("read fcm service account file: %w", err)
		}
	}

	var cfg serviceAccountConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("parse fcm service account json: %w", err)
	}
	if cfg.Type != "" && cfg.Type != "service_account" {
		return nil, fmt.Errorf("unsupported fcm service account type %q", cfg.Type)
	}
	if strings.TrimSpace(cfg.ProjectID) == "" || strings.TrimSpace(cfg.ClientEmail) == "" || strings.TrimSpace(cfg.PrivateKey) == "" {
		return nil, errors.New("fcm service account must define project_id, client_email, and private_key")
	}

	tokenURI := strings.TrimSpace(cfg.TokenURI)
	if tokenURI == "" {
		tokenURI = defaultGoogleTokenURI
	}
	parsedTokenURI, err := url.Parse(tokenURI)
	if err != nil || (parsedTokenURI.Scheme != "http" && parsedTokenURI.Scheme != "https") || parsedTokenURI.Host == "" {
		return nil, errors.New("fcm service account token_uri must be a valid http or https URL")
	}

	privateKey, err := parseRSAPrivateKey(cfg.PrivateKey)
	if err != nil {
		return nil, fmt.Errorf("parse fcm private key: %w", err)
	}

	projectID := strings.TrimSpace(cfg.ProjectID)
	return &FCMClient{
		enabled:     true,
		projectID:   projectID,
		clientEmail: strings.TrimSpace(cfg.ClientEmail),
		privateKey:  privateKey,
		tokenURI:    tokenURI,
		sendURL:     fmt.Sprintf("https://fcm.googleapis.com/v1/projects/%s/messages:send", url.PathEscape(projectID)),
		httpClient:  &http.Client{Timeout: 8 * time.Second},
	}, nil
}

func parseRSAPrivateKey(raw string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(raw))
	if block == nil && strings.Contains(raw, `\n`) {
		normalized := strings.ReplaceAll(raw, `\n`, "\n")
		block, _ = pem.Decode([]byte(normalized))
	}
	if block == nil {
		return nil, errors.New("invalid PEM block")
	}
	if parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		rsaKey, ok := parsed.(*rsa.PrivateKey)
		if !ok {
			return nil, errors.New("pkcs8 private key is not RSA")
		}
		return rsaKey, nil
	}
	if rsaKey, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return rsaKey, nil
	}
	return nil, errors.New("unsupported RSA private key format")
}

func (c *FCMClient) Enabled() bool {
	return c != nil && c.enabled
}

type fcmEnvelope struct {
	Message fcmMessage `json:"message"`
}

type fcmMessage struct {
	Token        string            `json:"token"`
	Notification *fcmNotification  `json:"notification,omitempty"`
	Data         map[string]string `json:"data,omitempty"`
	Android      *fcmAndroid       `json:"android,omitempty"`
}

type fcmNotification struct {
	Title string `json:"title,omitempty"`
	Body  string `json:"body,omitempty"`
}

type fcmAndroid struct {
	Priority     string                  `json:"priority,omitempty"`
	Notification *fcmAndroidNotification `json:"notification,omitempty"`
}

type fcmAndroidNotification struct {
	ChannelID string `json:"channel_id,omitempty"`
}

func (c *FCMClient) Send(ctx context.Context, msg dto.PushMessage) error {
	if !c.Enabled() {
		return nil
	}
	token := strings.TrimSpace(msg.Token)
	if token == "" {
		return &FCMError{
			StatusCode: http.StatusBadRequest,
			Status:     "INVALID_ARGUMENT",
			ErrorCode:  "EMPTY_TOKEN",
			Retryable:  false,
		}
	}

	payload := fcmEnvelope{
		Message: fcmMessage{
			Token: token,
			Data:  msg.Data,
		},
	}
	if msg.Title != "" || msg.Body != "" {
		payload.Message.Notification = &fcmNotification{
			Title: msg.Title,
			Body:  msg.Body,
		}
	}
	if msg.ChannelID != "" {
		payload.Message.Android = &fcmAndroid{
			Priority:     "HIGH",
			Notification: &fcmAndroidNotification{ChannelID: msg.ChannelID},
		}
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	accessToken, err := c.getAccessToken(ctx)
	if err != nil {
		return err
	}

	err = c.postMessage(ctx, accessToken, bodyBytes)
	if err == nil {
		return nil
	}
	var fcmErr *FCMError
	if errors.As(err, &fcmErr) && fcmErr.StatusCode == http.StatusUnauthorized {
		c.invalidateAccessToken(accessToken)
		refreshed, refreshErr := c.getAccessToken(ctx)
		if refreshErr != nil {
			return refreshErr
		}
		return c.postMessage(ctx, refreshed, bodyBytes)
	}
	return err
}

func (c *FCMClient) postMessage(ctx context.Context, accessToken string, bodyBytes []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.sendURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return &FCMError{Status: "NETWORK_ERROR", Retryable: true, cause: err}
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil
	}
	return parseFCMErrorResponse(resp.StatusCode, resp.Body)
}

type fcmErrorEnvelope struct {
	Error struct {
		Code    int    `json:"code"`
		Status  string `json:"status"`
		Details []struct {
			ErrorCode string `json:"errorCode"`
		} `json:"details"`
	} `json:"error"`
}

func parseFCMErrorResponse(statusCode int, body io.Reader) error {
	raw, _ := io.ReadAll(io.LimitReader(body, 64<<10))
	var parsed fcmErrorEnvelope
	_ = json.Unmarshal(raw, &parsed)

	status := strings.TrimSpace(parsed.Error.Status)
	var errorCode string
	unregistered := status == "UNREGISTERED"
	for _, detail := range parsed.Error.Details {
		code := strings.TrimSpace(detail.ErrorCode)
		if code != "" && errorCode == "" {
			errorCode = code
		}
		if code == "UNREGISTERED" {
			errorCode = code
			unregistered = true
		}
	}
	if statusCode == http.StatusNotFound && (status == "NOT_FOUND" || status == "") {
		unregistered = true
	}

	retryable := false
	if !unregistered {
		retryable = statusCode == http.StatusTooManyRequests ||
			statusCode >= 500 ||
			status == "UNAVAILABLE" ||
			status == "INTERNAL" ||
			errorCode == "QUOTA_EXCEEDED" ||
			errorCode == "UNAVAILABLE" ||
			errorCode == "INTERNAL"
	}

	return &FCMError{
		StatusCode:   statusCode,
		Status:       status,
		ErrorCode:    errorCode,
		Retryable:    retryable,
		Unregistered: unregistered,
	}
}

type oauthAssertionClaims struct {
	jwt.RegisteredClaims
	Scope string `json:"scope"`
}

type oauthTokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int64  `json:"expires_in"`
}

func (c *FCMClient) getAccessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.accessToken != "" && time.Now().Add(c.refreshSkew).Before(c.tokenExpiry) {
		return c.accessToken, nil
	}

	now := time.Now().UTC()
	assertion := jwt.NewWithClaims(jwt.SigningMethodRS256, oauthAssertionClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    c.clientEmail,
			Subject:   c.clientEmail,
			Audience:  jwt.ClaimStrings{c.tokenURI},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(55 * time.Minute)),
		},
		Scope: fcmMessagingScope,
	})
	signedAssertion, err := assertion.SignedString(c.privateKey)
	if err != nil {
		return "", fmt.Errorf("sign fcm oauth assertion: %w", err)
	}

	form := url.Values{}
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:jwt-bearer")
	form.Set("assertion", signedAssertion)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.tokenURI, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", &FCMError{Status: "OAUTH_NETWORK_ERROR", Retryable: true, cause: err}
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return "", &FCMError{
			StatusCode: resp.StatusCode,
			Status:     "OAUTH_TOKEN_ERROR",
			Retryable:  resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500,
		}
	}

	var tokenResp oauthTokenResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&tokenResp); err != nil {
		return "", fmt.Errorf("decode fcm oauth token response: %w", err)
	}
	if strings.TrimSpace(tokenResp.AccessToken) == "" {
		return "", errors.New("fcm oauth response missing access_token")
	}

	expiresIn := tokenResp.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 3600
	}
	ttl := time.Duration(expiresIn) * time.Second
	skew := min(60*time.Second, ttl/4)

	c.accessToken = tokenResp.AccessToken
	c.tokenExpiry = time.Now().Add(ttl)
	c.refreshSkew = skew
	return c.accessToken, nil
}

func (c *FCMClient) invalidateAccessToken(token string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.accessToken == token {
		c.accessToken = ""
		c.tokenExpiry = time.Time{}
	}
}
