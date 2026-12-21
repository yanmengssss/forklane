package media

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	d "server-greate/internal/domain/runtime"
	storage "server-greate/internal/service/media"
	"sort"
	"strconv"
	"strings"
	"time"
)

// VoiceOptions returns only explicitly shared voice IDs from configured providers.
func (p *AudioPreviewer) VoiceOptions() []storage.VoiceChoice {
	out := []storage.VoiceChoice{}
	if p.CosyVoiceConfigured() {
		for id, name := range p.CosyVoices {
			if model := d.CosyModel(id); model != "" && name != "" {
				label := "Plus"
				if model == d.CosyFlash {
					label = "Flash"
				}
				out = append(out, storage.VoiceChoice{ID: id, Label: "百炼 " + label + " · " + name})
			}
		}
	}
	var voices map[string]string
	if os.Getenv("FORKLANE_MINIMAX_KEY") != "" && json.Unmarshal([]byte(os.Getenv("FORKLANE_MINIMAX_VOICES")), &voices) == nil {
		for id, label := range voices {
			if id != "" && label != "" && !strings.Contains(id, ":") {
				out = append(out, storage.VoiceChoice{ID: "minimax:" + id, Label: "MiniMax · " + label})
			}
		}
	}
	// Group named casts by label so random provider IDs do not choose the first narrator.
	sort.Slice(out, func(i, j int) bool {
		if out[i].Label == out[j].Label {
			return out[i].ID < out[j].ID
		}
		return out[i].Label < out[j].Label
	})
	return out
}

// dramaticSpeech synthesizes a complete line with an allowlisted voice and explicit performance direction.
func (p *AudioPreviewer) dramaticSpeech(ctx context.Context, text, voice, rate, pitch string) ([]byte, string, float64, error) {
	base, emotion, _ := strings.Cut(strings.TrimPrefix(voice, "minimax:"), ":")
	valid := false
	for _, v := range p.VoiceOptions() {
		if v.ID == "minimax:"+base {
			valid = true
		}
	}
	if !valid {
		return nil, "", 0, errors.New("该 MiniMax 音色未配置")
	}
	switch emotion {
	case "", "angry", "sad", "happy", "fearful", "disgusted", "surprised", "neutral":
	default:
		return nil, "", 0, errors.New("不支持的表演情绪")
	}
	speed, _ := strconv.Atoi(strings.TrimSuffix(sanitizeRate(rate), "%"))
	tone, _ := strconv.Atoi(strings.TrimSuffix(sanitizePitch(pitch), "Hz"))
	setting := map[string]any{"voice_id": base, "speed": 1 + float64(speed)/100, "pitch": min(12, max(-12, tone/2))}
	if emotion != "" {
		setting["emotion"] = emotion
	}
	body, _ := json.Marshal(map[string]any{"model": "speech-2.8-hd", "text": text, "voice_setting": setting, "audio_setting": map[string]any{"format": "mp3", "sample_rate": 32000, "bitrate": 128000, "channel": 1}})
	key := previewCacheKey("minimax", string(body))
	if hit, ok := p.get(key); ok {
		return hit.data, hit.contentType, hit.duration, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", "https://api.minimax.cn/v1/t2a_v2", bytes.NewReader(body))
	if err != nil {
		return nil, "", 0, err
	}
	req.Header.Set("Authorization", "Bearer "+os.Getenv("FORKLANE_MINIMAX_KEY"))
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Transport: p.speechTransport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, "", 0, errors.New("MiniMax 请求失败")
	}
	defer res.Body.Close()
	var result struct {
		Data struct {
			Audio string `json:"audio"`
		} `json:"data"`
		Info struct {
			Length float64 `json:"audio_length"`
		} `json:"extra_info"`
		Status struct {
			Code int `json:"status_code"`
		} `json:"base_resp"`
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(&result) != nil || result.Status.Code != 0 || result.Info.Length <= 0 {
		return nil, "", 0, errors.New("MiniMax 未返回有效配音，请检查音色和服务配置")
	}
	data, err := hex.DecodeString(result.Data.Audio)
	if err != nil || len(data) < 128 {
		return nil, "", 0, errors.New("MiniMax 音频无效")
	}
	entry := cachedAudio{data, "audio/mpeg", result.Info.Length / 1000}
	p.put(key, entry)
	return data, entry.contentType, entry.duration, nil
}
