package media

import (
	"bytes"
	"context"
	"image/png"
	"testing"
)

// TestSimulatedImageGenerator verifies stable, valid images differ across shot prompts.
func TestSimulatedImageGenerator(t *testing.T) {
	generator := SimulatedImageGenerator{}
	first, err := generator.Generate(context.Background(), "河镇冬夜远景", "first")
	if err != nil {
		t.Fatal(err)
	}
	again, err := generator.Generate(context.Background(), "河镇冬夜远景", "again")
	if err != nil || !bytes.Equal(first, again) {
		t.Fatalf("simulated output changed: %v", err)
	}
	second, err := generator.Generate(context.Background(), "火车站近景", "second")
	if err != nil || bytes.Equal(first, second) {
		t.Fatalf("different shots share an image: %v", err)
	}
	image, err := png.Decode(bytes.NewReader(first))
	if err != nil || image.Bounds().Dx() != 1280 || image.Bounds().Dy() != 720 {
		t.Fatalf("invalid simulated PNG: %v", err)
	}
}
