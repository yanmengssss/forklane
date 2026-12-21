package media

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"strings"
	"time"

	"server-greate/internal/config"
)

type ImageGenerator struct {
	config config.Image
	http   *http.Client
}

type imageProviderFailure struct {
	status  int
	code    string
	message string
}

// Error reports the provider's bounded failure details for server diagnostics.
func (e imageProviderFailure) Error() string {
	return fmt.Sprintf("image provider rejected generation (HTTP %d, code %q): %s", e.status, e.code, e.message)
}

// StatusCode exposes the upstream status without exposing its response body.
func (e imageProviderFailure) StatusCode() int { return e.status }

// NewImageGenerator builds the configured image provider client.
func NewImageGenerator(c config.Image) *ImageGenerator {
	return &ImageGenerator{config: c, http: &http.Client{Timeout: 8 * time.Minute}}
}

// Generate requests one image, decodes its bytes and rejects empty or invalid provider output.
func (g *ImageGenerator) Generate(ctx context.Context, prompt, requestID string) ([]byte, error) {
	if strings.TrimSpace(g.config.Key) == "" || g.config.Validate() != nil {
		return nil, errors.New("image provider is not configured")
	}
	if g.config.Provider == "omniakey" {
		return g.generateOmniaKey(ctx, prompt, requestID)
	}
	body, err := json.Marshal(map[string]any{"model": g.config.Model, "prompt": prompt, "size": "1536x1024", "response_format": "b64_json"})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.config.URL(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+g.config.Key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := g.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("image provider unavailable: %w", err)
	}
	defer resp.Body.Close()
	return decodeOpenAIImage(resp.Body, resp.StatusCode)
}

// decodeOpenAIImage maps an OpenAI-compatible image response to validated PNG bytes.
func decodeOpenAIImage(body io.Reader, status int) ([]byte, error) {
	if status < 200 || status >= 300 {
		var failure struct {
			Error struct {
				Message string `json:"message"`
				Code    string `json:"code"`
			} `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(body, 4096)).Decode(&failure)
		message := strings.TrimSpace(failure.Error.Message)
		if len(message) > 300 {
			message = message[:300]
		}
		return nil, imageProviderFailure{status: status, code: failure.Error.Code, message: message}
	}
	var output struct {
		Data []struct {
			B64JSON string `json:"b64_json"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(body, 32<<20)).Decode(&output); err != nil || len(output.Data) != 1 || output.Data[0].B64JSON == "" {
		return nil, errors.New("image provider returned no image")
	}
	decoded, err := base64.StdEncoding.DecodeString(output.Data[0].B64JSON)
	if err != nil || len(decoded) == 0 || len(decoded) > 20<<20 {
		return nil, errors.New("image provider returned invalid image")
	}
	_, format, err := image.DecodeConfig(bytes.NewReader(decoded))
	if err != nil || format != "png" {
		return nil, errors.New("image provider returned invalid PNG")
	}
	return decoded, nil
}

// GenerateWithReferences edits selected art images into a new image on the configured provider.
func (g *ImageGenerator) GenerateWithReferences(ctx context.Context, prompt, requestID string, references [][]byte) ([]byte, error) {
	if strings.TrimSpace(g.config.Key) == "" || g.config.Validate() != nil {
		return nil, errors.New("image provider is not configured")
	}
	if len(references) == 0 {
		return g.Generate(ctx, prompt, requestID)
	}
	if g.config.Provider == "omniakey" {
		return g.generateOmniaKeyWithReferences(ctx, prompt, requestID, references)
	}
	return g.generateOpenAIEdit(ctx, prompt, references)
}
