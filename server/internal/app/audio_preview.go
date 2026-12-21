package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"server-greate/internal/service/media"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// AudioPreviewer synthesizes on-demand speech and background track audio for the timeline editor.
type AudioPreviewer interface {
	SynthesizeSpeech(ctx context.Context, owner, text, voice, rate, pitch, instruction string) (data []byte, contentType string, durationSec float64, err error)
	SynthesizeTrack(ctx context.Context, owner, category, preset string, seconds int) (data []byte, contentType string, err error)
}

// ttsPreview synthesizes a single voice line for immediate playback in the video editor.
func (h handlers) ttsPreview(c *gin.Context) {
	if h.deps.AudioPreview == nil {
		respond(c, 503, gin.H{}, "配音试听服务未启用")
		return
	}
	var input struct {
		Text        string `json:"text"`
		Voice       string `json:"voice"`
		Rate        string `json:"rate"`
		Pitch       string `json:"pitch"`
		Emotion     string `json:"emotion"`
		Instruction string `json:"instruction"`
	}
	if !decode(c, &input) {
		return
	}
	if input.Emotion != "" && strings.HasPrefix(input.Voice, "minimax:") {
		input.Voice += ":" + input.Emotion
	}
	data, contentType, duration, err := h.deps.AudioPreview.SynthesizeSpeech(c.Request.Context(), owner(c), input.Text, input.Voice, input.Rate, input.Pitch, input.Instruction)
	if err != nil {
		if errors.Is(err, media.ErrUnavailable) {
			failure(c, err)
			return
		}
		respond(c, 400, gin.H{}, err.Error())
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, no-store")
	if duration > 0 {
		c.Header("X-Audio-Duration", fmt.Sprintf("%.2f", duration))
	}
	c.Header("X-Audio-Asset", media.ClipName(data, contentType))
	c.Data(http.StatusOK, contentType, data)
}

// trackPreview streams a loopable BGM mood or ambience audio track for browser timeline preview.
func (h handlers) trackPreview(c *gin.Context) {
	if h.deps.AudioPreview == nil {
		respond(c, 503, gin.H{}, "音轨试听服务未启用")
		return
	}
	category := strings.TrimSpace(c.Query("category"))
	preset := strings.TrimSpace(c.Query("preset"))
	seconds, _ := strconv.Atoi(c.Query("seconds"))
	if seconds == 0 {
		seconds = 16
	}
	data, contentType, err := h.deps.AudioPreview.SynthesizeTrack(c.Request.Context(), owner(c), category, preset, seconds)
	if err != nil {
		if errors.Is(err, media.ErrUnavailable) {
			failure(c, err)
			return
		}
		respond(c, 400, gin.H{}, err.Error())
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, no-store")
	c.Data(http.StatusOK, contentType, data)
}

type audioLibrary interface {
	UploadClip(context.Context, string, []byte) (string, error)
	ReadClip(context.Context, string, string) ([]byte, string, error)
	VoiceOptions() []media.VoiceChoice
}

// uploadClip passes a bounded binary request to the media service.
func (h handlers) uploadClip(c *gin.Context) {
	library, ok := h.deps.AudioPreview.(audioLibrary)
	if !ok {
		failure(c, media.ErrUnavailable)
		return
	}
	data, err := io.ReadAll(c.Request.Body)
	if err != nil {
		respond(c, 400, gin.H{}, "文件读取失败，最多 32 MiB")
		return
	}
	asset, err := library.UploadClip(c.Request.Context(), owner(c), data)
	if err != nil {
		failure(c, err)
		return
	}
	respond(c, 200, gin.H{"asset": asset}, "success")
}

// readClip returns a verified private audio stream for an editor track.
func (h handlers) readClip(c *gin.Context) {
	library, ok := h.deps.AudioPreview.(audioLibrary)
	if !ok {
		failure(c, media.ErrUnavailable)
		return
	}
	data, mime, err := library.ReadClip(c.Request.Context(), owner(c), c.Param("asset"))
	if err != nil {
		failure(c, err)
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, no-store")
	c.Data(200, mime, data)
}

// voiceOptions returns the public list of available additional TTS voices.
func (h handlers) voiceOptions(c *gin.Context) {
	voices := []media.VoiceChoice{}
	if library, ok := h.deps.AudioPreview.(audioLibrary); ok {
		voices = library.VoiceOptions()
	}
	designer, _ := h.deps.AudioPreview.(voiceDesigner)
	respond(c, 200, gin.H{"items": voices, "cosyVoiceConfigured": designer != nil && designer.CosyVoiceConfigured()}, "success")
}
