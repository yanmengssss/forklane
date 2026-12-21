package mediaimport

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/jpeg"
	"testing"
)

// TestDecodeFileNormalizesJPEGAndRejectsDisguisedPayloads verifies uploaded file bytes independently of declared types.
func TestDecodeFileNormalizesJPEGAndRejectsDisguisedPayloads(t *testing.T) {
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 3, 2)), nil); err != nil {
		t.Fatal(err)
	}
	data, err := DecodeFile("image", base64.StdEncoding.EncodeToString(encoded.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != "png" || config.Width != 3 {
		t.Fatal("JPEG was not normalized")
	}
	for _, kind := range []string{"image", "video", "other"} {
		if _, err := DecodeFile(kind, base64.StdEncoding.EncodeToString([]byte("<svg onload='bad'>"))); err == nil {
			t.Fatalf("disguised %s accepted", kind)
		}
	}
}
