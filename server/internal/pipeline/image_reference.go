package pipeline

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"io"
	"math"
)

const (
	// totalReferenceRawBudget keeps base64-encoded images plus prompt safely under OmniaKey's 950 KiB JSON limit.
	totalReferenceRawBudget = 660 << 10
	maxSingleReferenceBytes = 500 << 10
)

type referenceCompressionTier struct {
	maxSide int
	quality int
}

var referenceCompressionTiers = []referenceCompressionTier{
	{maxSide: 1024, quality: 86},
	{maxSide: 1024, quality: 80},
	{maxSide: 896, quality: 80},
	{maxSide: 768, quality: 78},
	{maxSide: 640, quality: 75},
	{maxSide: 512, quality: 72},
	{maxSide: 512, quality: 65},
}

// referenceByteBudget divides the provider's inline payload budget across all reference images.
func referenceByteBudget(count int) int {
	if count <= 1 {
		return maxSingleReferenceBytes
	}
	budget := totalReferenceRawBudget / count
	if budget > maxSingleReferenceBytes {
		return maxSingleReferenceBytes
	}
	if budget < 64<<10 {
		return 64 << 10
	}
	return budget
}

// compactReferenceImageWithBudget preserves maximum facial and wardrobe clarity within maxBytes.
func compactReferenceImageWithBudget(input io.Reader, maxBytes int) ([]byte, error) {
	if maxBytes < 16<<10 {
		maxBytes = 16 << 10
	}
	source, _, err := image.Decode(input)
	if err != nil {
		return nil, err
	}
	bounds := source.Bounds()
	srcW, srcH := bounds.Dx(), bounds.Dy()
	if srcW < 1 || srcH < 1 {
		return nil, errors.New("empty reference image")
	}

	var cachedW, cachedH int
	var cachedImg image.Image
	for _, tier := range referenceCompressionTiers {
		w, h := fitWithin(srcW, srcH, tier.maxSide)
		if cachedImg == nil || w != cachedW || h != cachedH {
			if w == srcW && h == srcH {
				cachedImg = source
			} else {
				cachedImg = resizeArea(source, w, h)
			}
			cachedW, cachedH = w, h
		}
		var output bytes.Buffer
		if err := jpeg.Encode(&output, cachedImg, &jpeg.Options{Quality: tier.quality}); err != nil {
			return nil, err
		}
		if output.Len() <= maxBytes {
			return output.Bytes(), nil
		}
	}
	return nil, errors.New("reference image is too large")
}

func fitWithin(width, height, maximum int) (int, int) {
	if width <= maximum && height <= maximum {
		return width, height
	}
	if width >= height {
		height = int(math.Round(float64(height) * float64(maximum) / float64(width)))
		width = maximum
	} else {
		width = int(math.Round(float64(width) * float64(maximum) / float64(height)))
		height = maximum
	}
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	return width, height
}

// resizeArea downscales an image with anti-aliased area averaging to avoid jagged facial details.
func resizeArea(source image.Image, dstW, dstH int) *image.RGBA {
	bounds := source.Bounds()
	srcW, srcH := bounds.Dx(), bounds.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	scaleX := float64(srcW) / float64(dstW)
	scaleY := float64(srcH) / float64(dstH)

	for y := 0; y < dstH; y++ {
		sy0 := float64(y) * scaleY
		sy1 := float64(y+1) * scaleY
		iy0 := int(math.Floor(sy0))
		iy1 := int(math.Ceil(sy1))
		if iy1 > srcH {
			iy1 = srcH
		}
		for x := 0; x < dstW; x++ {
			sx0 := float64(x) * scaleX
			sx1 := float64(x+1) * scaleX
			ix0 := int(math.Floor(sx0))
			ix1 := int(math.Ceil(sx1))
			if ix1 > srcW {
				ix1 = srcW
			}
			var sumR, sumG, sumB, sumA, weightSum float64
			for sy := iy0; sy < iy1; sy++ {
				wy := math.Min(sy1, float64(sy+1)) - math.Max(sy0, float64(sy))
				if wy <= 0 {
					continue
				}
				for sx := ix0; sx < ix1; sx++ {
					wx := math.Min(sx1, float64(sx+1)) - math.Max(sx0, float64(sx))
					if wx <= 0 {
						continue
					}
					w := wx * wy
					r, g, b, a := source.At(bounds.Min.X+sx, bounds.Min.Y+sy).RGBA()
					sumR += float64(r) * w
					sumG += float64(g) * w
					sumB += float64(b) * w
					sumA += float64(a) * w
					weightSum += w
				}
			}
			if weightSum > 0 {
				dst.SetRGBA(x, y, color.RGBA{
					R: uint8(math.Round(sumR / weightSum / 257.0)),
					G: uint8(math.Round(sumG / weightSum / 257.0)),
					B: uint8(math.Round(sumB / weightSum / 257.0)),
					A: uint8(math.Round(sumA / weightSum / 257.0)),
				})
			}
		}
	}
	return dst
}
