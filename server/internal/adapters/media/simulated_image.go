package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"image"
	"image/color"
	"image/draw"
	"image/png"
)

// SimulatedImageGenerator creates deterministic visual placeholders for local workflow testing.
type SimulatedImageGenerator struct{}

// Simulated marks generated files as test media in persistent job results.
func (SimulatedImageGenerator) Simulated() bool { return true }

// Generate makes a distinct playable PNG for each prompt without contacting an image provider.
func (SimulatedImageGenerator) Generate(ctx context.Context, prompt, _ string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	hash := sha256.Sum256([]byte(prompt))
	const width, height = 1280, 720
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		if y%64 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		for x := 0; x < width; x++ {
			shade := uint8((y * 90) / height)
			canvas.SetRGBA(x, y, color.RGBA{R: hash[0]/3 + shade/3, G: hash[1]/3 + shade/2, B: hash[2]/2 + shade, A: 255})
		}
	}
	for i := 0; i < 8; i++ {
		x := int(hash[i]) * 4
		y := 120 + int(hash[i+8])*2
		w := 70 + int(hash[i+16])
		h := 140 + int(hash[i+24])
		box := image.Rect(x, y, x+w, y+h).Intersect(canvas.Bounds())
		draw.Draw(canvas, box, &image.Uniform{C: color.RGBA{R: hash[(i+3)%32], G: hash[(i+11)%32], B: hash[(i+19)%32], A: 255}}, image.Point{}, draw.Src)
	}
	var output bytes.Buffer
	if err := png.Encode(&output, canvas); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}
