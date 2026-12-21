package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"path"
	"strings"
	"time"

	storage "server-greate/internal/service/media"
)

type objects struct {
	files  storage.Files
	bucket string
	client *http.Client
}

// newObjects refuses to substitute filesystem storage when OSS configuration is missing.
func newObjects(files storage.Files, bucket string) (*objects, error) {
	if files == nil || strings.TrimSpace(bucket) == "" {
		return nil, storage.ErrUnavailable
	}
	return &objects{files: files, bucket: bucket, client: &http.Client{
		Timeout:       10 * time.Minute,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

// objectRequest accepts only complete HTTP endpoints supplied by the configured file service.
func objectRequest(ctx context.Context, method, endpoint string, body io.Reader) (*http.Request, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, storage.ErrUnavailable
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, storage.ErrUnavailable
	}
	return req, nil
}

// uploadBody streams a multipart form without duplicating large media or creating a temporary file.
func uploadBody(ticket storage.UploadCredential, key, mime string, data []byte) (io.Reader, string, int64, error) {
	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	if err := writer.WriteField("token", ticket.Token); err != nil {
		return nil, "", 0, err
	}
	if err := writer.WriteField("key", key); err != nil {
		return nil, "", 0, err
	}
	header := textproto.MIMEHeader{}
	header.Set("Content-Disposition", `form-data; name="file"; filename="`+path.Base(key)+`"`)
	header.Set("Content-Type", mime)
	if _, err := writer.CreatePart(header); err != nil {
		return nil, "", 0, err
	}
	split := form.Len()
	if err := writer.Close(); err != nil {
		return nil, "", 0, err
	}
	body := io.MultiReader(bytes.NewReader(form.Bytes()[:split]), bytes.NewReader(data), bytes.NewReader(form.Bytes()[split:]))
	return body, writer.FormDataContentType(), int64(form.Len() + len(data)), nil
}

// upload sends a scoped form and rejects provider errors without exposing the upload credential.
func (s *objects) upload(ctx context.Context, key, mime string, data []byte) (bool, error) {
	ticket, err := s.files.UploadToken(ctx, s.bucket)
	if err != nil || ticket.Token == "" {
		return false, fmt.Errorf("OSS ticket: %w", storage.ErrUnavailable)
	}
	body, contentType, size, err := uploadBody(ticket, key, mime, data)
	if err != nil {
		return false, err
	}
	req, err := objectRequest(ctx, http.MethodPost, ticket.UploadURL, body)
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", contentType)
	req.ContentLength = size
	resp, err := s.client.Do(req)
	if err != nil {
		return false, fmt.Errorf("OSS upload transport: %w", storage.ErrUnavailable)
	}
	defer resp.Body.Close()
	// Duplicate objects are acceptable only once the existing registered bytes match.
	if resp.StatusCode == http.StatusConflict || resp.StatusCode == 614 {
		return true, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false, fmt.Errorf("OSS upload HTTP %d: %w", resp.StatusCode, storage.ErrUnavailable)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 65537))
	if err != nil || len(raw) > 65536 {
		return false, storage.ErrUnavailable
	}
	var result struct {
		Key   string `json:"key"`
		Error string `json:"error"`
	}
	if len(bytes.TrimSpace(raw)) > 0 && (json.Unmarshal(raw, &result) != nil || result.Error != "" || (result.Key != "" && result.Key != key)) {
		return false, storage.ErrUnavailable
	}
	return false, nil
}

// put registers the object and verifies its size and digest through the normal download path.
func (s *objects) put(ctx context.Context, owner, key, mime string, data []byte, digest [sha256.Size]byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(data) == 0 {
		return errors.New("empty OSS object")
	}
	duplicate, err := s.upload(ctx, key, mime, data)
	if err != nil {
		return err
	}
	if duplicate {
		err = s.verify(ctx, key, len(data), digest)
		if !errors.Is(err, storage.ErrObjectMissing) {
			return err
		}
	}
	registered, err := s.files.RegisterPath(ctx, key, owner)
	if err != nil || registered.Key != "" && registered.Key != key {
		return fmt.Errorf("OSS registration: %w", storage.ErrUnavailable)
	}
	return s.verify(ctx, key, len(data), digest)
}

// verify checks a bounded read-back before the caller may commit database metadata.
func (s *objects) verify(ctx context.Context, key string, size int, digest [sha256.Size]byte) error {
	file, err := s.open(ctx, key)
	if err != nil {
		return fmt.Errorf("OSS read-back: %w", err)
	}
	defer file.Close()
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(file, int64(size)+1))
	if err != nil || n != int64(size) || !bytes.Equal(hash.Sum(nil), digest[:]) {
		return storage.ErrIntegrity
	}
	return ctx.Err()
}
