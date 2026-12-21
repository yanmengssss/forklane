package media

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type speechTransport func(*http.Request) (*http.Response, error)

// TestNamedVoiceOrder verifies that visible names take precedence over random provider IDs.
func TestNamedVoiceOrder(t *testing.T) {
	t.Setenv("FORKLANE_MINIMAX_KEY", "")
	p := NewAudioPreviewer()
	p.Bailian = NewBailian("fixture", "")
	p.CosyVoices = map[string]string{
		"cosyvoice-v3.5-plus-aaa": "角色 · 船童",
		"cosyvoice-v3.5-plus-zzz": "旁白",
		"cosyvoice-v3.5-plus-yyy": "旁白",
	}
	options := p.VoiceOptions()
	if len(options) != 3 || options[0].ID != "cosyvoice-v3.5-plus-yyy" || options[1].ID != "cosyvoice-v3.5-plus-zzz" {
		t.Fatalf("unexpected catalogue order: %+v", options)
	}
}

// RoundTrip uses a local fixture to exercise request mapping without a provider account.
func (send speechTransport) RoundTrip(r *http.Request) (*http.Response, error) { return send(r) }

// TestDramaticSpeech checks opt-in configuration, role restrictions, emotion and response decoding.
func TestDramaticSpeech(t *testing.T) {
	p := NewAudioPreviewer()
	t.Setenv("FORKLANE_MINIMAX_KEY", "")
	t.Setenv("FORKLANE_MINIMAX_VOICES", `{"actor":"角色音色"}`)
	if len(p.VoiceOptions()) != 0 {
		t.Fatal("missing key should disable provider")
	}
	t.Setenv("FORKLANE_MINIMAX_KEY", "fixture")
	calls := 0
	p.speechTransport = speechTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		var req struct {
			Setting map[string]any `json:"voice_setting"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		s := req.Setting
		if s["voice_id"] != "actor" || s["emotion"] != "sad" || s["speed"] != 0.85 || s["pitch"] != float64(5) || r.Header.Get("Authorization") != "Bearer fixture" {
			t.Fatalf("wrong voice setting: %+v", s)
		}
		body := `{"base_resp":{"status_code":0},"extra_info":{"audio_length":1350},"data":{"audio":"` + strings.Repeat("aa", 144) + `"}}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	ctx := context.Background()
	for _, voice := range []string{"minimax:unknown", "minimax:actor:unknown"} {
		if _, _, _, err := p.SynthesizeSpeech(ctx, "测试", voice, "", "", ""); err == nil {
			t.Fatal("invalid settings accepted")
		}
	}
	data, mime, seconds, err := p.SynthesizeSpeech(ctx, "测试", "minimax:actor:sad", "-15%", "+10Hz", "")
	if err != nil || mime != "audio/mpeg" || seconds != 1.35 || len(data) != 144 || calls != 1 {
		t.Fatalf("response %v %s %f %d %d", err, mime, seconds, len(data), calls)
	}
}
