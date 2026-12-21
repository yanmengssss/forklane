package media

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	d "server-greate/internal/domain/runtime"
	storage "server-greate/internal/service/media"
	"strings"
	"testing"
)

// TestBailianSpeech checks the workspace endpoint, both models, preview stitching and the legacy render path.
func TestBailianSpeech(t *testing.T) {
	for _, model := range []string{d.CosyPlus, d.CosyFlash} {
		t.Run(model, func(t *testing.T) {
			b := NewBailian("test-secret", "ws-demo")
			id := model + "-vd-test-id"
			n := 0
			b.client.Transport = speechTransport(func(r *http.Request) (*http.Response, error) {
				n++
				if r.URL.String() != "https://ws-demo.cn-beijing.maas.aliyuncs.com/api/v1/services/audio/tts/SpeechSynthesizer" || r.Header.Get("X-DashScope-SSE") != "enable" || r.Header.Get("Authorization") != "Bearer test-secret" {
					t.Fatal("invalid request")
				}
				var req struct {
					Model string
					Input map[string]any
				}
				if json.NewDecoder(r.Body).Decode(&req) != nil || req.Model != model || req.Input["voice"] != id || req.Input["format"] != "pcm" || req.Input["text"] != "雨停了，走吧。" {
					t.Fatal("invalid payload")
				}
				if n == 1 && (req.Input["instruction"] != "轻声" || req.Input["rate"] != 0.85 || req.Input["pitch"] != 1.05) {
					t.Fatal("direction missing")
				}
				chunk := base64.StdEncoding.EncodeToString(make([]byte, 24000))
				data := "event:result\ndata:{\"output\":{\"audio\":{\"data\":\"" + chunk + "\"}}}\n\n"
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data + data + "data: {\"output\":{\"finish_reason\":\"stop\"}}\n\n"))}, nil
			})
			p := NewAudioPreviewer()
			p.Bailian = b
			audio, mime, seconds, err := p.SynthesizeSpeech(context.Background(), "雨停了，走吧。", id, "-15%", "+5Hz", "轻声")
			if err != nil || mime != "audio/wav" || seconds != 1 || len(audio) != 48044 || binary.LittleEndian.Uint32(audio[24:]) != 24000 {
				t.Fatalf("invalid PCM decode: %v", err)
			}
			dir := t.TempDir()
			cues, err := synthesizeCuesWithFrames(context.Background(), "unused", dir, []string{"老范：雨停了，走吧。"}, nil, &d.VideoAudio{CharacterVoices: map[string]string{"老范": id}}, b)
			if err != nil || len(cues) != 1 || cues[0].end != 1 || n != 2 {
				t.Fatalf("legacy voice render: %v", err)
			}
			if _, err = os.Stat(filepath.Join(dir, cues[0].media)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestBailianRejectsIncompleteSpeech prevents accidental Edge fallback or publication of partial audio.
func TestBailianRejectsIncompleteSpeech(t *testing.T) {
	if _, err := readBailianPCM(strings.NewReader("data:{\"output\":{\"audio\":{\"data\":\"AAAAAA==\"}}}")); err == nil {
		t.Fatal("incomplete audio accepted")
	}
	p := NewAudioPreviewer()
	for _, id := range []string{d.CosyFlash + "-test", "cosyvoice-v3-plus-invalid"} {
		if _, _, _, err := p.SynthesizeSpeech(context.Background(), "测试", id, "", "", ""); err == nil {
			t.Fatal("invalid config accepted")
		}
	}
	if d.ValidInstruction(strings.Repeat("慢", 51)) || !d.ValidInstruction(strings.Repeat("慢", 50)) {
		t.Fatal("instruction length")
	}
}

// TestDesignOptionalTarget accepts the real API response without target_model and rejects a mismatched ID.
func TestDesignOptionalTarget(t *testing.T) {
	p := NewAudioPreviewer()
	p.Bailian = NewBailian("test", "")
	p.Bailian.client.Transport = speechTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/api/v1/services/audio/tts/customization" {
			t.Fatal(r.URL.Path)
		}
		var req struct{ Input map[string]any }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Input["action"] != "create_voice" {
			t.Fatal("invalid design payload")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"output":{"voice_id":"cosyvoice-v3.5-plus-vd-forklane-1234"}}`))}, nil
	})
	svc := storage.NewPreview(p, nil)
	req := storage.VoiceDesign{Model: d.CosyPlus, Prompt: "温暖", Text: "雨停了，渡口的灯还亮着，别着急，我们等下一班船。"}
	if v, err := svc.DesignVoice(context.Background(), req); err != nil || v.ID == "" {
		t.Fatalf("optional model rejected: %v", err)
	}
	req.Model = d.CosyFlash
	if _, err := svc.DesignVoice(context.Background(), req); err == nil {
		t.Fatal("voice mismatch accepted")
	}
}
