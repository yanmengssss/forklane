package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type omniaTask struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Assets []struct {
		Kind     string `json:"kind"`
		MimeType string `json:"mime_type"`
		URL      string `json:"url"`
	} `json:"assets"`
	Error json.RawMessage `json:"error"`
}

// generateOmniaKey creates an idempotent media task and waits for its PNG asset.
func (g *ImageGenerator) generateOmniaKey(ctx context.Context, prompt, requestID string) ([]byte, error) {
	return g.generateOmniaKeyWithReferences(ctx, prompt, requestID, nil)
}

// generateOmniaKeyWithReferences submits text generation or an edit with compact inline references.
func (g *ImageGenerator) generateOmniaKeyWithReferences(ctx context.Context, prompt, requestID string, references [][]byte) ([]byte, error) {
	if strings.TrimSpace(requestID) == "" {
		return nil, errors.New("image request ID is required")
	}
	endpoint := g.config.URL()
	input := map[string]any{"prompt": prompt}
	operation := "generate"
	if len(references) > 0 {
		operation = "edit"
		images := make([]map[string]string, 0, len(references))
		for _, data := range references {
			images = append(images, map[string]string{"data": base64.StdEncoding.EncodeToString(data), "mime_type": "image/jpeg"})
		}
		input["images"] = images
	}
	body, err := json.Marshal(map[string]any{
		"model": g.config.Model, "type": "image", "operation": operation,
		"input":      input,
		"parameters": map[string]string{"size": "1536x1024", "quality": "high"},
	})
	if err != nil {
		return nil, err
	}
	if len(body) > 950<<10 {
		return nil, errors.New("reference image request exceeds provider size limit")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+g.config.Key)
	req.Header.Set("Content-Type", "application/json")
	key := sha256.Sum256([]byte(requestID + ":" + g.config.Model))
	req.Header.Set("Idempotency-Key", "forklane-image-"+hex.EncodeToString(key[:]))
	task, err := g.requestOmniaTask(req, http.StatusAccepted)
	if err != nil {
		return nil, err
	}
	if task.ID == "" || strings.ContainsAny(task.ID, "/?#") {
		return nil, errors.New("image provider returned invalid task ID")
	}
	for task.Status != "succeeded" && task.Status != "failed" && task.Status != "canceled" {
		timer := time.NewTimer(3 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
		poll, requestErr := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(endpoint, "/")+"/"+url.PathEscape(task.ID), nil)
		if requestErr != nil {
			return nil, requestErr
		}
		poll.Header.Set("Authorization", "Bearer "+g.config.Key)
		task, err = g.requestOmniaTask(poll, http.StatusOK)
		if err != nil {
			return nil, err
		}
		if task.Status != "queued" && task.Status != "processing" && task.Status != "pending" && task.Status != "running" && task.Status != "succeeded" && task.Status != "failed" && task.Status != "canceled" {
			return nil, fmt.Errorf("image provider returned unknown task status %q", task.Status)
		}
	}
	if task.Status != "succeeded" {
		detail := strings.TrimSpace(string(task.Error))
		if len(detail) > 300 {
			detail = detail[:300]
		}
		if detail != "" && detail != "null" {
			return nil, fmt.Errorf("image provider task ended with status %q: %s", task.Status, detail)
		}
		return nil, fmt.Errorf("image provider task ended with status %q", task.Status)
	}
	if len(task.Assets) != 1 || task.Assets[0].Kind != "image" || task.Assets[0].MimeType != "image/png" {
		return nil, errors.New("image provider returned no PNG asset")
	}
	return g.downloadOmniaImage(ctx, task.Assets[0].URL)
}

// requestOmniaTask reads a bounded task response and preserves upstream HTTP failures.
func (g *ImageGenerator) requestOmniaTask(req *http.Request, expectedStatus int) (omniaTask, error) {
	resp, err := g.http.Do(req)
	if err != nil {
		return omniaTask{}, fmt.Errorf("image provider unavailable: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != expectedStatus {
		var failure struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&failure)
		message := failure.Error.Message
		if len(message) > 300 {
			message = message[:300]
		}
		return omniaTask{}, imageProviderFailure{status: resp.StatusCode, code: failure.Error.Code, message: message}
	}
	var task omniaTask
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&task); err != nil {
		return omniaTask{}, errors.New("image provider returned invalid task")
	}
	return task, nil
}

// downloadOmniaImage downloads a signed HTTPS asset without forwarding the API key.
func (g *ImageGenerator) downloadOmniaImage(ctx context.Context, address string) ([]byte, error) {
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1")) {
		return nil, errors.New("image provider returned invalid asset URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	resp, err := g.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("image asset unavailable: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("image asset download failed (HTTP %d)", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, (20<<20)+1))
	if err != nil || len(data) == 0 || len(data) > 20<<20 {
		return nil, errors.New("image provider returned invalid image")
	}
	_, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != "png" {
		return nil, errors.New("image provider returned invalid PNG")
	}
	return data, nil
}
