package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type cachedAudio struct {
	data        []byte
	contentType string
	duration    float64
}

// AudioPreviewer synthesizes single-line TTS and background tracks for real-time timeline preview.
type AudioPreviewer struct {
	CosyVoices      map[string]string
	Bailian         *Bailian
	Presets         AudioPresets
	speechTransport http.RoundTripper
	mu              sync.Mutex
	cache           map[string]cachedAudio
	order           []string
}

// NewAudioPreviewer creates a bounded in-memory cached preview synthesizer.
func NewAudioPreviewer() *AudioPreviewer {
	return &AudioPreviewer{cache: make(map[string]cachedAudio)}
}

// SynthesizeSpeech selects a configured speech engine for one preview line with voice, rate, and pitch controls.
func (p *AudioPreviewer) SynthesizeSpeech(ctx context.Context, text, voice, rate, pitch, instruction string) ([]byte, string, float64, error) {
	cleaned := safeSubtitle(text)
	if cleaned == "" || utf8.RuneCountInString(cleaned) > 200 {
		return nil, "", 0, errors.New("配音文本不能为空且不超过 200 字")
	}
	if strings.HasPrefix(voice, "cosyvoice") {
		return p.Bailian.speech(ctx, cleaned, voice, rate, pitch, instruction)
	}
	if strings.HasPrefix(voice, "minimax:") {
		return p.dramaticSpeech(ctx, cleaned, voice, rate, pitch)
	}
	resolvedVoice := resolveVoiceID(voice)
	safeRate := sanitizeRate(rate)
	safePitch := sanitizePitch(pitch)
	cacheKey := previewCacheKey("tts", cleaned, resolvedVoice, safeRate, safePitch)
	if hit, ok := p.get(cacheKey); ok {
		return hit.data, hit.contentType, hit.duration, nil
	}
	commandName := os.Getenv("FORKLANE_EDGE_TTS")
	if commandName == "" {
		commandName = "edge-tts"
	}
	if _, err := exec.LookPath(commandName); err != nil {
		return nil, "", 0, errors.New("Edge TTS 未安装，无法生成配音试听")
	}
	work, err := os.MkdirTemp("", "forklane-tts-preview-*")
	if err != nil {
		return nil, "", 0, err
	}
	defer os.RemoveAll(work)
	ctx, cancel := context.WithTimeout(ctx, 75*time.Second)
	defer cancel()
	if err := synthesizeCueWithOptions(ctx, commandName, work, cleaned, resolvedVoice, safeRate, safePitch, "preview.mp3", "preview.srt"); err != nil {
		return nil, "", 0, errors.New("Edge TTS 无法生成该句，请检查网络和台词后重试")
	}
	audioBytes, err := os.ReadFile(filepath.Join(work, "preview.mp3"))
	if err != nil || len(audioBytes) < 1000 {
		return nil, "", 0, errors.New("Edge TTS 未返回有效配音")
	}
	var duration float64
	if srtBytes, srtErr := os.ReadFile(filepath.Join(work, "preview.srt")); srtErr == nil {
		if _, end, bErr := speechBounds(string(srtBytes)); bErr == nil && end > 0 {
			duration = end
		}
	}
	entry := cachedAudio{data: audioBytes, contentType: "audio/mpeg", duration: duration}
	p.put(cacheKey, entry)
	return entry.data, entry.contentType, entry.duration, nil
}

// SynthesizeTrack returns a loopable BGM mood or ambience audio clip matching the server renderer.
func (p *AudioPreviewer) SynthesizeTrack(ctx context.Context, category, preset string, seconds int) ([]byte, string, error) {
	cat := strings.ToLower(strings.TrimSpace(category))
	key := sanitizeAudioKey(preset)
	if key == "" || key == "none" {
		return nil, "", errors.New("无效的音轨预设")
	}
	if seconds < 4 {
		seconds = 16
	} else if seconds > 30 {
		seconds = 30
	}
	cacheKey := previewCacheKey("track", cat, key, string(rune(seconds)))
	if hit, ok := p.get(cacheKey); ok {
		return hit.data, hit.contentType, nil
	}
	work, err := os.MkdirTemp("", "forklane-track-preview-*")
	if err != nil {
		return nil, "", err
	}
	defer os.RemoveAll(work)
	var fallback func(string, string, int) error
	switch cat {
	case "bgm":
		fallback = writeMoodScore
	case "ambience":
		fallback = writeAmbience
	default:
		return nil, "", errors.New("不支持的音轨类型")
	}
	fileName, _, err := p.Presets.prepareOptionalAudioTrack(ctx, work, cat, key, "track", seconds, fallback)
	if err != nil || fileName == "" {
		return nil, "", errors.New("无法生成音轨试听")
	}
	data, err := os.ReadFile(filepath.Join(work, fileName))
	if err != nil {
		return nil, "", err
	}
	contentType := "audio/wav"
	switch strings.ToLower(filepath.Ext(fileName)) {
	case ".mp3":
		contentType = "audio/mpeg"
	case ".m4a":
		contentType = "audio/mp4"
	}
	p.put(cacheKey, cachedAudio{data: data, contentType: contentType})
	return data, contentType, nil
}

func previewCacheKey(parts ...string) string {
	h := sha256.New()
	for _, part := range parts {
		_, _ = h.Write([]byte(part))
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (p *AudioPreviewer) get(key string) (cachedAudio, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	item, ok := p.cache[key]
	return item, ok
}

func (p *AudioPreviewer) put(key string, item cachedAudio) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, exists := p.cache[key]; !exists {
		if len(p.order) >= 64 {
			evict := p.order[0]
			p.order = p.order[1:]
			delete(p.cache, evict)
		}
		p.order = append(p.order, key)
	}
	p.cache[key] = item
}
