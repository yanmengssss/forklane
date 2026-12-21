package mediaimport

import (
	"bytes"
	"encoding/base64"
	"image"
	_ "image/jpeg"
	"image/png"
	"net/http"

	w "server-greate/internal/domain/workspace"
)

const MaxFileBytes = 32 << 20

// DecodeFile validates bounded image or MP4 bytes and normalizes images to the storage PNG format.
func DecodeFile(kind, encoded string) ([]byte, error) {
	if len(encoded) == 0 || len(encoded) > base64.StdEncoding.EncodedLen(MaxFileBytes) {
		return nil, w.Fail("invalid_input", "媒体文件必须在 32 MiB 以内")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data) == 0 || len(data) > MaxFileBytes {
		return nil, w.Fail("invalid_input", "媒体 Base64 内容无效")
	}
	switch kind {
	case "image":
		config, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || config.Width < 1 || config.Height < 1 || config.Width > 8192 || config.Height > 8192 || int64(config.Width)*int64(config.Height) > 20_000_000 {
			return nil, w.Fail("invalid_input", "图片须为有效 PNG 或 JPEG，且不超过 2000 万像素")
		}
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, w.Fail("invalid_input", "图片文件无法解码")
		}
		var output bytes.Buffer
		if err := png.Encode(&output, img); err != nil {
			return nil, err
		}
		if output.Len() > MaxFileBytes {
			return nil, w.Fail("invalid_input", "转换后的图片超过 32 MiB")
		}
		return output.Bytes(), nil
	case "video":
		if http.DetectContentType(data) != "video/mp4" {
			return nil, w.Fail("invalid_input", "视频须为 MP4 文件")
		}
		return data, nil
	default:
		return nil, w.Fail("invalid_input", "仅支持图片和 MP4 媒体")
	}
}
