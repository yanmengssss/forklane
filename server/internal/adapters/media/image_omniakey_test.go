package media

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"server-greate/internal/config"
)

// TestOmniaKeyImageGenerator verifies task creation, polling, signed download and retry identity.
func TestOmniaKeyImageGenerator(t *testing.T) {
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	var server *httptest.Server
	creates := 0
	keys := []string{}
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/media/tasks":
			creates++
			keys = append(keys, r.Header.Get("Idempotency-Key"))
			if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer image-key" {
				t.Errorf("unexpected create request")
			}
			var body struct {
				Model     string `json:"model"`
				Type      string `json:"type"`
				Operation string `json:"operation"`
				Input     struct {
					Prompt string `json:"prompt"`
				} `json:"input"`
				Parameters struct {
					Size    string `json:"size"`
					Quality string `json:"quality"`
				} `json:"parameters"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Model != "gpt-image-2.5-flare" || body.Type != "image" || body.Operation != "generate" || body.Input.Prompt != "forest" || body.Parameters.Size != "1536x1024" || body.Parameters.Quality != "high" {
				t.Errorf("unexpected create body: %+v, %v", body, err)
			}
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"id":"task_one"}`))
		case "/v1/media/tasks/task_one":
			if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer image-key" {
				t.Errorf("unexpected poll request")
			}
			_, _ = w.Write([]byte(`{"id":"task_one","status":"succeeded","assets":[{"kind":"image","mime_type":"image/png","url":"` + server.URL + `/asset.png"}]}`))
		case "/asset.png":
			if r.Header.Get("Authorization") != "" {
				t.Error("asset download leaked API key")
			}
			_, _ = w.Write(pngBytes.Bytes())
		default:
			t.Errorf("unexpected URL: %s", r.URL)
		}
	}))
	defer server.Close()
	generator := NewImageGenerator(config.Image{Provider: "omniakey", BaseURL: server.URL + "/v1", Model: "gpt-image-2.5-flare", Key: "image-key"})
	for range 2 {
		data, err := generator.Generate(context.Background(), "forest", "stable-job")
		if err != nil || !bytes.Equal(data, pngBytes.Bytes()) {
			t.Fatalf("image result: %d bytes, %v", len(data), err)
		}
	}
	if creates != 2 || keys[0] == "" || keys[0] != keys[1] {
		t.Fatalf("idempotency keys were not stable: %v", keys)
	}
}

// TestOmniaKeyEditReferences verifies selected image bytes are sent as edit inputs.
func TestOmniaKeyEditReferences(t *testing.T) {
	var output bytes.Buffer
	if err := png.Encode(&output, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/media/tasks":
			var body struct {
				Operation string `json:"operation"`
				Input     struct {
					Prompt string `json:"prompt"`
					Images []struct {
						Data     string `json:"data"`
						MimeType string `json:"mime_type"`
					} `json:"images"`
				} `json:"input"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			decoded, err := base64.StdEncoding.DecodeString(body.Input.Images[0].Data)
			if err != nil || body.Operation != "edit" || body.Input.Prompt != "keep the character" || len(body.Input.Images) != 1 || body.Input.Images[0].MimeType != "image/jpeg" || string(decoded) != "jpeg-reference" {
				t.Errorf("unexpected edit body: %+v %v", body, err)
			}
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"id":"edit_task","status":"succeeded","assets":[{"kind":"image","mime_type":"image/png","url":"` + server.URL + `/asset.png"}]}`))
		case "/asset.png":
			_, _ = w.Write(output.Bytes())
		default:
			t.Errorf("unexpected URL %s", r.URL)
		}
	}))
	defer server.Close()
	generator := NewImageGenerator(config.Image{Provider: "omniakey", BaseURL: server.URL + "/v1", Model: "gpt-image-2.5-flare", Key: "image-key"})
	data, err := generator.GenerateWithReferences(context.Background(), "keep the character", "edit-job", [][]byte{[]byte("jpeg-reference")})
	if err != nil || !bytes.Equal(data, output.Bytes()) {
		t.Fatalf("edit result: %d bytes, %v", len(data), err)
	}
}

// TestOmniaKeyTaskFailure rejects terminal failures without downloading an asset.
func TestOmniaKeyTaskFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"id":"task_failed","status":"failed","error":{"message":"upstream failed"}}`))
	}))
	defer server.Close()
	generator := NewImageGenerator(config.Image{Provider: "omniakey", BaseURL: server.URL + "/v1", Model: "gpt-image-2.5-flare", Key: "image-key"})
	_, err := generator.Generate(context.Background(), "forest", "failed-job")
	if err == nil || !strings.Contains(err.Error(), "failed") {
		t.Fatalf("expected task failure, got %v", err)
	}
}
