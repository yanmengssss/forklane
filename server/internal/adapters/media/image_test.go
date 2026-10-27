package media

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"server-greate/internal/config"
)

// TestImageGenerator verifies the configured endpoint, credential and decoded PNG output.
func TestImageGenerator(t *testing.T) {
	var imageBytes bytes.Buffer
	fixture := image.NewRGBA(image.Rect(0, 0, 2, 2))
	fixture.Set(0, 0, color.RGBA{R: 255, A: 255})
	if err := png.Encode(&imageBytes, fixture); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RequestURI() != "/custom/images?route=a%2Fb" || r.Header.Get("Authorization") != "Bearer image-key" {
			t.Errorf("unexpected image request: %s", r.URL.RequestURI())
		}
		var request struct {
			Model          string `json:"model"`
			Prompt         string `json:"prompt"`
			Size           string `json:"size"`
			ResponseFormat string `json:"response_format"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Model != "gpt-image-2" || request.Prompt != "forest" || request.Size != "1536x1024" || request.ResponseFormat != "b64_json" {
			t.Errorf("unexpected body: %+v %v", request, err)
		}
		json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]string{"b64_json": base64.StdEncoding.EncodeToString(imageBytes.Bytes())}}})
	}))
	defer server.Close()
	generator := NewImageGenerator(config.Image{Endpoint: server.URL + "/custom/images?route=a%2Fb", Model: "gpt-image-2", Key: "image-key"})
	result, err := generator.Generate(context.Background(), "forest", "request-1")
	if err != nil || !bytes.Equal(result, imageBytes.Bytes()) {
		t.Fatalf("image result: %d bytes, %v", len(result), err)
	}
}

// TestImageGeneratorProviderFailure keeps the upstream status visible to worker diagnostics.
func TestImageGeneratorProviderFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":{"message":"No available channel for model gpt-image-2","code":"no_channel"}}`))
	}))
	defer server.Close()
	generator := NewImageGenerator(config.Image{Endpoint: server.URL, Model: "gpt-image-2", Key: "image-key"})
	_, err := generator.Generate(context.Background(), "forest", "request-2")
	if err == nil || !strings.Contains(err.Error(), "HTTP 503") || !strings.Contains(err.Error(), "no_channel") {
		t.Fatalf("provider failure diagnostics: %v", err)
	}
	var statusError interface{ StatusCode() int }
	if !errors.As(err, &statusError) || statusError.StatusCode() != http.StatusServiceUnavailable {
		t.Fatalf("provider status: %v", err)
	}
}
