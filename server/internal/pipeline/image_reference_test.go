package pipeline

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestCompactReferenceImageWithBudgetPreservesHigherResolution(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 1536, 1024))
	for y := 0; y < 1024; y++ {
		for x := 0; x < 1536; x++ {
			src.SetRGBA(x, y, color.RGBA{
				R: uint8((x * 255) / 1536),
				G: uint8((y * 255) / 1024),
				B: uint8(((x + y) * 127) / 2560),
				A: 255,
			})
		}
	}
	var input bytes.Buffer
	if err := png.Encode(&input, src); err != nil {
		t.Fatal(err)
	}

	budget := referenceByteBudget(1)
	data, err := compactReferenceImageWithBudget(&input, budget)
	if err != nil {
		t.Fatalf("compactReferenceImageWithBudget failed: %v", err)
	}
	if len(data) > budget {
		t.Fatalf("expected output <= %d bytes, got %d", budget, len(data))
	}
	decoded, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode jpeg failed: %v", err)
	}
	if decoded.Bounds().Dx() != 1024 || decoded.Bounds().Dy() != 683 {
		t.Fatalf("expected 1024x683 high-res reference, got %dx%d", decoded.Bounds().Dx(), decoded.Bounds().Dy())
	}
}

func TestReferenceByteBudgetScalesWithCount(t *testing.T) {
	if got := referenceByteBudget(1); got != maxSingleReferenceBytes {
		t.Fatalf("count=1 expected %d, got %d", maxSingleReferenceBytes, got)
	}
	if got := referenceByteBudget(3); got != totalReferenceRawBudget/3 {
		t.Fatalf("count=3 expected %d, got %d", totalReferenceRawBudget/3, got)
	}
	if got := referenceByteBudget(20); got != 64<<10 {
		t.Fatalf("count=20 expected floor 64KiB, got %d", got)
	}
}
