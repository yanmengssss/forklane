package media

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
)

const maxOpenAIReferenceBytes = 20 << 20

// generateOpenAIEdit submits inline reference images to the OpenAI-compatible images/edits endpoint.
func (g *ImageGenerator) generateOpenAIEdit(ctx context.Context, prompt string, references [][]byte) ([]byte, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	fields := []struct{ name, value string }{
		{"model", g.config.Model},
		{"prompt", prompt},
		{"size", "1536x1024"},
		{"response_format", "b64_json"},
	}
	for _, field := range fields {
		if err := writer.WriteField(field.name, field.value); err != nil {
			return nil, err
		}
	}
	for _, reference := range references {
		if len(reference) == 0 {
			continue
		}
		if len(reference) > maxOpenAIReferenceBytes {
			return nil, fmt.Errorf("reference image exceeds %d bytes", maxOpenAIReferenceBytes)
		}
		part, err := writer.CreateFormFile("image[]", "reference.jpg")
		if err != nil {
			return nil, err
		}
		if _, err := part.Write(reference); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.config.EditURL(), bytes.NewReader(body.Bytes()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+g.config.Key)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := g.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("image provider unavailable: %w", err)
	}
	defer resp.Body.Close()
	return decodeOpenAIImage(io.LimitReader(resp.Body, 32<<20), resp.StatusCode)
}
