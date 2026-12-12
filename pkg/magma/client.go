package magma

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const BaseURL = "https://vsi.esdm.go.id/data"

var feedPaths = map[string]string{
	"volcanoes":        "/api/v2/volcano/list",
	"earthquakes":      "/api/v2/earthquake-tsunami/latest",
	"ground-movements": "/api/v2/ground-movement/latest",
}

type Client struct {
	base, appID, secret string
	http                *http.Client
	mu                  sync.Mutex
	token               string
	blockedUntil        time.Time
}

func NewClient(base, appID, secret string) *Client {
	return &Client{base: base, appID: appID, secret: secret, http: &http.Client{
		Timeout:       12 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (c *Client) fetch(ctx context.Context, feed string) (json.RawMessage, error) {
	path, ok := feedPaths[feed]
	if !ok {
		return nil, errors.New("unknown MAGMA feed")
	}
	// Serialize the three small polling streams to share login and rate-limit state.
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Now().Before(c.blockedUntil) {
		return nil, errors.New("MAGMA cooldown active")
	}
	if c.token == "" {
		query := url.Values{"app_id": {c.appID}, "secret_key": {c.secret}}
		body, _, err := c.request(ctx, http.MethodPost, "/api/login/stakeholder?"+query.Encode(), "")
		if err != nil {
			c.delay(2 * time.Minute)
			return nil, err
		}
		var login struct {
			Token string `json:"token"`
			Data  struct {
				Token string `json:"token"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &login); err != nil {
			c.delay(2 * time.Minute)
			return nil, errors.New("invalid MAGMA login response")
		}
		c.token = login.Token
		if c.token == "" {
			c.token = login.Data.Token
		}
		if c.token == "" {
			c.delay(2 * time.Minute)
			return nil, errors.New("missing MAGMA access token")
		}
	}
	body, status, err := c.request(ctx, http.MethodGet, path, c.token)
	if status == http.StatusUnauthorized {
		c.token = ""
		c.delay(time.Minute)
	}
	if status == http.StatusForbidden {
		c.delay(5 * time.Minute)
	}
	return body, err
}

func (c *Client) delay(d time.Duration) {
	if until := time.Now().Add(d); until.After(c.blockedUntil) {
		c.blockedUntil = until
	}
}

func (c *Client) request(ctx context.Context, method, path, token string) (json.RawMessage, int, error) {
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.base, "/")+path, nil)
	if err != nil {
		return nil, 0, errors.New("invalid MAGMA request")
	}
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, errors.New("MAGMA transport failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode == 429 {
		retry := resp.Header.Get("Retry-After")
		if seconds, err := strconv.ParseInt(retry, 10, 32); err == nil && seconds > 0 {
			c.delay(time.Duration(seconds) * time.Second)
		} else if at, err := http.ParseTime(retry); err == nil && at.After(time.Now()) {
			c.delay(time.Until(at))
		} else {
			c.delay(2 * time.Minute)
		}
	}
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("MAGMA returned HTTP %d", resp.StatusCode)
	}
	const maxBody = 4 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil || len(body) > maxBody || !json.Valid(body) {
		return nil, resp.StatusCode, errors.New("invalid MAGMA response body")
	}
	return body, resp.StatusCode, nil
}
