package usercenter

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	auth "server-greate/internal/service/auth"
	"strings"
	"time"
)

var ErrUnauthorized = auth.ErrUnauthorized
var ErrUnavailable = auth.ErrUnavailable

type User = auth.User
type Session = auth.Session

type Client struct {
	base string
	http *http.Client
}

// New creates a client for the existing central user service.
func New(base string, client ...*http.Client) *Client {
	httpClient := &http.Client{Timeout: 12 * time.Second}
	if len(client) > 0 && client[0] != nil {
		httpClient = client[0]
	}
	return &Client{base: strings.TrimRight(base, "/"), http: httpClient}
}

// Login exchanges an email and password for a central access token.
func (c *Client) Login(ctx context.Context, email, password string) (Session, error) {
	var session Session
	err := c.call(ctx, http.MethodPost, "/api/v1/users/login", "", map[string]string{"email": email, "password": password}, &session)
	return session, err
}

// ExchangeCode redeems the user center's one-time CAS code for a token.
func (c *Client) ExchangeCode(ctx context.Context, code string) (Session, error) {
	var session Session
	err := c.call(ctx, http.MethodPost, "/api/v1/users/cas/token", "", map[string]string{"code": code}, &session)
	return session, err
}

// User verifies a central access token and returns its trusted user identity.
func (c *Client) User(ctx context.Context, token string) (User, error) {
	var user User
	err := c.call(ctx, http.MethodGet, "/api/v1/users", token, nil, &user)
	if err == nil && strings.TrimSpace(user.UserID) == "" {
		return User{}, ErrUnavailable
	}
	return user, err
}

// Logout revokes a central access token.
func (c *Client) Logout(ctx context.Context, token string) error {
	return c.call(ctx, http.MethodPost, "/api/v1/users/logout", token, nil, nil)
}

// Call sends one bounded user-service request and validates its response envelope.
func (c *Client) call(ctx context.Context, method, path, token string, input, output any) error {
	var body io.Reader
	if input != nil {
		encoded, err := json.Marshal(input)
		if err != nil {
			return ErrUnavailable
		}
		body = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return ErrUnavailable
	}
	req.Header.Set("Accept", "application/json")
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return ErrUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 {
		return ErrUnauthorized
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ErrUnavailable
	}
	var envelope struct {
		Code int             `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&envelope); err != nil || envelope.Code != 0 {
		return ErrUnavailable
	}
	if output != nil && (len(envelope.Data) == 0 || json.Unmarshal(envelope.Data, output) != nil) {
		return ErrUnavailable
	}
	return nil
}
