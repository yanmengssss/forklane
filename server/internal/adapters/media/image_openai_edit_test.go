package media

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"server-greate/internal/config"
)

func testPNGBytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestOpenAIEditSendsReferences(t *testing.T) {
	output := testPNGBytes(t)
	var gotPath, gotContentType string
	var gotFields map[string]string
	var gotImages [][]byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotContentType = r.Header.Get("Content-Type")
		if r.Header.Get("Authorization") != "Bearer image-key" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		mediaType, params, err := mime.ParseMediaType(gotContentType)
		if err != nil || mediaType != "multipart/form-data" {
			t.Errorf("content type = %q, %v", gotContentType, err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		reader := multipart.NewReader(r.Body, params["boundary"])
		gotFields = make(map[string]string)
		for {
			part, err := reader.NextPart()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Errorf("read part: %v", err)
				break
			}
			data, err := io.ReadAll(part)
			if err != nil {
				t.Errorf("read part data: %v", err)
				break
			}
			if strings.HasPrefix(part.FormName(), "image") {
				gotImages = append(gotImages, data)
				continue
			}
			gotFields[part.FormName()] = string(data)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]string{{"b64_json": base64.StdEncoding.EncodeToString(output)}},
		})
	}))
	defer server.Close()

	generator := NewImageGenerator(config.Image{
		Provider: "openai", BaseURL: server.URL + "/v1",
		Model: "gpt-image-2.5-sunburst", Key: "image-key",
	})
	data, err := generator.GenerateWithReferences(context.Background(), "change sky to night", "edit-job",
		[][]byte{[]byte("reference-one"), []byte("reference-two")})
	if err != nil {
		t.Fatalf("edit result: %v", err)
	}
	if !bytes.Equal(data, output) {
		t.Fatalf("edited image = %d bytes, want %d", len(data), len(output))
	}
	if gotPath != "/v1/images/edits" {
		t.Errorf("request path = %q", gotPath)
	}
	if gotFields["model"] != "gpt-image-2.5-sunburst" || gotFields["prompt"] != "change sky to night" {
		t.Errorf("fields = %v", gotFields)
	}
	if len(gotImages) != 2 || !bytes.Equal(gotImages[0], []byte("reference-one")) || !bytes.Equal(gotImages[1], []byte("reference-two")) {
		t.Errorf("reference images = %d", len(gotImages))
	}
}

func TestOpenAIEditProviderFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]string{"message": "no available channel", "code": "model_not_found"},
		})
	}))
	defer server.Close()

	generator := NewImageGenerator(config.Image{
		Provider: "openai", BaseURL: server.URL + "/v1",
		Model: "gpt-image-2.5-sunburst", Key: "image-key",
	})
	_, err := generator.GenerateWithReferences(context.Background(), "prompt", "edit-job", [][]byte{[]byte("reference")})
	var failure imageProviderFailure
	if !errors.As(err, &failure) || failure.StatusCode() != http.StatusServiceUnavailable {
		t.Fatalf("error = %v", err)
	}
}

func TestOpenAIEditEmptyReferencesUsesGeneration(t *testing.T) {
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]string{"message": "no image"},
		})
	}))
	defer server.Close()

	generator := NewImageGenerator(config.Image{
		Provider: "openai", BaseURL: server.URL + "/v1",
		Model: "gpt-image-2.5-sunburst", Key: "image-key",
	})
	_, err := generator.GenerateWithReferences(context.Background(), "prompt", "job", nil)
	if err == nil {
		t.Fatal("expected provider error")
	}
	if gotPath != "/v1/images/generations" {
		t.Errorf("request path = %q, want generations endpoint", gotPath)
	}
}
