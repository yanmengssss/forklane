package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	d "server-greate/internal/domain/runtime"
)

type VoiceChoice struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// ClipName derives a safe reusable reference to the published audio bytes.
func ClipName(data []byte, mime string) string {
	sum := sha256.Sum256(data)
	ext := ".mp3"
	if mime == "audio/wav" {
		ext = ".wav"
	}
	return hex.EncodeToString(sum[:]) + ext
}

// UploadClip accepts only bounded MP3 or WAVE media for the current user's library.
func (p *Preview) UploadClip(ctx context.Context, owner string, data []byte) (string, error) {
	if len(data) < 44 || len(data) > d.MaxAudioBytes {
		return "", d.Fail("invalid", "音频文件无效或超过 32 MiB")
	}
	mime := "audio/mpeg"
	if bytes.HasPrefix(data, []byte("RIFF")) && string(data[8:12]) == "WAVE" {
		mime = "audio/wav"
	} else if !bytes.HasPrefix(data, []byte("ID3")) && !(data[0] == 255 && data[1]&224 == 224) {
		return "", d.Fail("invalid", "仅支持 MP3 或 WAV 音频")
	}
	if err := p.files.SaveAudio(ctx, owner, mime, data); err != nil {
		return "", ErrUnavailable
	}
	return ClipName(data, mime), nil
}

// ReadClip resolves a content reference only within the authenticated namespace.
func (p *Preview) ReadClip(ctx context.Context, owner, asset string) ([]byte, string, error) {
	reader, ok := p.files.(interface {
		ReadAudio(context.Context, string, string) ([]byte, string, error)
	})
	if !ok {
		return nil, "", ErrUnavailable
	}
	if !d.ValidAudioAsset(asset) {
		return nil, "", d.Fail("invalid", "音频 ID 无效")
	}
	return reader.ReadAudio(ctx, owner, asset)
}

// VoiceOptions lists server-configured dramatic voices without exposing credentials.
func (p *Preview) VoiceOptions() []VoiceChoice {
	if s, ok := p.synth.(interface{ VoiceOptions() []VoiceChoice }); ok {
		return s.VoiceOptions()
	}
	return []VoiceChoice{}
}
