package media

import (
	"bytes"
	"context"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"server-greate/internal/config"
)

// TestLiveImageUpstream makes one opt-in image request through the configured production adapter.
func TestLiveImageUpstream(t *testing.T) {
	if os.Getenv("FORKLANE_TEST_IMAGE_UPSTREAM") != "1" {
		t.Skip("set FORKLANE_TEST_IMAGE_UPSTREAM=1 to make one paid upstream request")
	}
	t.Setenv("FORKLANE_CONFIG", filepath.Join("..", "..", "..", "config.local.json"))
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	data, err := NewImageGenerator(cfg.Image).Generate(ctx, "Cinematic illustrated still of a quiet riverside town on a snowy winter night, a distant train crossing the bridge, warm window lights, no people, no text", "live-image-check")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join("..", "..", "..", ".run"), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("..", "..", "..", ".run", "upstream-smoke.png")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	imageConfig, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("real upstream image saved: %s (%d x %d, %d bytes)", path, imageConfig.Width, imageConfig.Height, len(data))
}
