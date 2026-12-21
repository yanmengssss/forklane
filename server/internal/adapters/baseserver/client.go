package baseserver

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"server-greate/internal/service/media"
	"strings"
	"time"
)

var ErrUnavailable = media.ErrUnavailable

type UploadToken = media.UploadCredential
type FilePath = media.FilePath

type Client struct {
	sign  func(context.Context, string) (string, error)
	base  string
	appID string
	http  *http.Client
}

// New creates the BaseServer client used for OSS uploads.
func New(base, appID string) *Client {
	return &Client{base: strings.TrimRight(base, "/"), appID: appID, http: &http.Client{Timeout: 8 * time.Second}}
}

// UploadToken requests a short lived direct upload credential.
func (c *Client) UploadToken(ctx context.Context, bucket string) (UploadToken, error) {
	var result UploadToken
	err := c.call(ctx, http.MethodGet, "/api/v1/files/get-token?bucket="+url.QueryEscape(bucket), nil, &result)
	return result, err
}

// RegisterPath registers an uploaded object with its user owner.
func (c *Client) RegisterPath(ctx context.Context, key, owner string) (FilePath, error) {
	var result FilePath
	err := c.call(ctx, http.MethodPost, "/api/v1/files/upload-path", map[string]string{"key": key, "path": key, "userid": owner}, &result)
	return result, err
}

// GetPath resolves a registered object's public URL.
func (c *Client) GetPath(ctx context.Context, key string) (FilePath, error) {
	var result FilePath
	err := c.call(ctx, http.MethodGet, "/api/v1/files/"+key+"/path", nil, &result)
	if err == nil && (result.Key != key || result.Path == "") {
		return FilePath{}, ErrUnavailable
	}
	if err == nil && c.sign != nil {
		result.Path, err = c.sign(ctx, key)
	}
	return result, err
}

// Call checks the BaseServer response before returning upload data.
func (c *Client) call(ctx context.Context, method, path string, input, output any) error {
	if c.base == "" || c.appID == "" {
		return ErrUnavailable
	}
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
	req.Header.Set("X-App-ID", c.appID)
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return ErrUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound && strings.HasSuffix(path, "/path") {
		return media.ErrObjectMissing
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ErrUnavailable
	}
	var raw json.RawMessage
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&raw); err != nil {
		return ErrUnavailable
	}
	var envelope struct {
		Code *int            `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &envelope) != nil {
		return ErrUnavailable
	}
	if envelope.Code != nil {
		if *envelope.Code == 404 && strings.HasSuffix(path, "/path") {
			return media.ErrObjectMissing
		}
		if *envelope.Code != 0 && *envelope.Code != 200 {
			return ErrUnavailable
		}
		raw = envelope.Data
	}
	if len(raw) == 0 || json.Unmarshal(raw, output) != nil {
		return ErrUnavailable
	}
	return nil
}
