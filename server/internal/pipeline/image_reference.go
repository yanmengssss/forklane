package pipeline

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	_ "image/png"
	"os"
)

// compactReferenceImage downsizes a saved asset for the provider's one-megabyte edit request limit.
func compactReferenceImage(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	source, _, err := image.Decode(file)
	if err != nil {
		return nil, err
	}
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width < 1 || height < 1 {
		return nil, errors.New("empty reference image")
	}
	const maximum = 512
	if width > maximum || height > maximum {
		if width >= height {
			height = height * maximum / width
			width = maximum
		} else {
			width = width * maximum / height
			height = maximum
		}
	}
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	resized := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			resized.Set(x, y, source.At(bounds.Min.X+x*bounds.Dx()/width, bounds.Min.Y+y*bounds.Dy()/height))
		}
	}
	var output bytes.Buffer
	if err := jpeg.Encode(&output, resized, &jpeg.Options{Quality: 65}); err != nil {
		return nil, err
	}
	if output.Len() > 220<<10 {
		return nil, errors.New("reference image is too large")
	}
	return output.Bytes(), nil
}
