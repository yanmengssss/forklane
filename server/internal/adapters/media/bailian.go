package media

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	d "server-greate/internal/domain/runtime"
	storage "server-greate/internal/service/media"
)

type Bailian struct {
	key      string
	endpoint string
	client   *http.Client
}

// NewBailian selects the Beijing workspace endpoint or the shared DashScope endpoint.
func NewBailian(key, workspace string) *Bailian {
	if key == "" {
		return nil
	}
	host := "dashscope.aliyuncs.com"
	if workspace != "" {
		host = workspace + ".cn-beijing.maas.aliyuncs.com"
	}
	return &Bailian{key: key, endpoint: "https://" + host + "/api/v1/services/audio/tts/", client: &http.Client{
		Timeout: 75 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// CosyVoiceConfigured exposes availability without returning credentials or account identifiers.
func (p *AudioPreviewer) CosyVoiceConfigured() bool { return p.Bailian != nil }

// bailianFailure maps upstream errors to public messages without disclosing response bodies.
func bailianFailure(status int) error {
	switch status {
	case 401, 403:
		return errors.New("百炼认证或授权失败，请检查北京地域 API Key、业务空间及模型权限")
	case 429:
		return errors.New("百炼请求受限，请检查额度或稍后重试")
	case 400, 404:
		return errors.New("百炼参数错误，请核对音色 ID、所属模型、业务空间和指令")
	default:
		return errors.New("百炼语音请求失败，请检查服务状态和业务空间配置")
	}
}

// request sends JSON only to the configured official API and transfers ownership of the response body.
func (b *Bailian) request(ctx context.Context, path string, payload any, stream bool) (io.ReadCloser, error) {
	if b == nil {
		return nil, errors.New("请先在服务端设置 cosyVoice.key 并重启 API 和 Worker")
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, errors.New("百炼参数无效")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.endpoint+path, bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("百炼地址无效")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+b.key)
	if stream {
		req.Header.Set("X-DashScope-SSE", "enable")
	}
	res, err := b.client.Do(req)
	if err != nil {
		return nil, errors.New("连接百炼失败，请检查网络与业务空间")
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		return nil, bailianFailure(res.StatusCode)
	}
	return res.Body, nil
}

// speech requests complete lines as 24 kHz PCM so downloaded audio and rendered timing use the same samples.
func (b *Bailian) speech(ctx context.Context, text, voice, rate, pitch, instruction string) ([]byte, string, float64, error) {
	model := d.CosyModel(voice)
	if model == "" {
		return nil, "", 0, errors.New("需要与 CosyVoice 3.5 Plus 或 Flash 匹配的复刻或设计音色 ID")
	}
	instruction = strings.TrimSpace(instruction)
	if !d.ValidInstruction(instruction) {
		return nil, "", 0, errors.New("表演指令最多 100 个字符，汉字按 2 个计算")
	}
	speed, _ := strconv.Atoi(strings.TrimSuffix(sanitizeRate(rate), "%"))
	tone, _ := strconv.Atoi(strings.TrimSuffix(sanitizePitch(pitch), "Hz"))
	input := map[string]any{"text": text, "voice": voice, "format": "pcm", "sample_rate": 24000, "rate": 1 + float64(speed)/100, "pitch": 1 + float64(tone)/100}
	if instruction != "" {
		input["instruction"] = instruction
	}
	body, err := b.request(ctx, "SpeechSynthesizer", map[string]any{"model": model, "input": input}, true)
	if err != nil {
		return nil, "", 0, err
	}
	defer body.Close()
	pcm, err := readBailianPCM(body)
	if err != nil {
		return nil, "", 0, err
	}
	return monoWave(pcm), "audio/wav", float64(len(pcm)) / 48000, nil
}

// readBailianPCM rejects truncated streams even when earlier chunks were usable.
func readBailianPCM(body io.Reader) ([]byte, error) {
	var pcm []byte
	invalid := errors.New("百炼返回的音频不完整，请核对音色和语音服务")
	scan := bufio.NewScanner(io.LimitReader(body, 48<<20))
	scan.Buffer(make([]byte, 65536), 8<<20)
	for scan.Scan() {
		line, ok := strings.CutPrefix(scan.Text(), "data:")
		if !ok {
			continue
		}
		var event struct {
			Code   string `json:"code"`
			Output struct {
				Finish string `json:"finish_reason"`
				Audio  struct {
					Data string `json:"data"`
				} `json:"audio"`
			} `json:"output"`
		}
		if json.Unmarshal([]byte(strings.TrimSpace(line)), &event) != nil || event.Code != "" {
			return nil, invalid
		}
		if data := event.Output.Audio.Data; data != "" {
			raw, err := base64.StdEncoding.DecodeString(data)
			if err != nil || len(pcm)+len(raw) > d.MaxAudioBytes-44 {
				return nil, invalid
			}
			pcm = append(pcm, raw...)
		}
		if event.Output.Finish == "stop" {
			if len(pcm) < 2 || len(pcm)%2 != 0 {
				return nil, invalid
			}
			return pcm, nil
		}
	}
	return nil, invalid
}

// monoWave wraps little-endian 16-bit mono speech samples in a seekable WAV file.
func monoWave(pcm []byte) []byte {
	w := make([]byte, 44+len(pcm))
	copy(w, "RIFF")
	binary.LittleEndian.PutUint32(w[4:], uint32(36+len(pcm)))
	copy(w[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(w[16:], 16)
	binary.LittleEndian.PutUint16(w[20:], 1)
	binary.LittleEndian.PutUint16(w[22:], 1)
	binary.LittleEndian.PutUint32(w[24:], 24000)
	binary.LittleEndian.PutUint32(w[28:], 48000)
	binary.LittleEndian.PutUint16(w[32:], 2)
	binary.LittleEndian.PutUint16(w[34:], 16)
	copy(w[36:], "data")
	binary.LittleEndian.PutUint32(w[40:], uint32(len(pcm)))
	copy(w[44:], pcm)
	return w
}

// DesignVoice creates one model-bound custom voice with the provider's preview sample.
func (p *AudioPreviewer) DesignVoice(ctx context.Context, design storage.VoiceDesign) (storage.DesignedVoice, error) {
	var out storage.DesignedVoice
	input := map[string]any{"action": "create_voice", "target_model": design.Model, "prefix": "forklane", "voice_prompt": design.Prompt, "preview_text": design.Text, "language_hints": []string{"zh"}}
	payload := map[string]any{"model": "voice-enrollment", "input": input, "parameters": map[string]any{"sample_rate": 24000, "response_format": "wav"}}
	body, err := p.Bailian.request(ctx, "customization", payload, false)
	if err != nil {
		return out, err
	}
	defer body.Close()
	var response struct {
		Output struct {
			ID      string `json:"voice_id"`
			Model   string `json:"target_model"`
			Preview struct {
				Data string `json:"data"`
			} `json:"preview_audio"`
		} `json:"output"`
	}
	if json.NewDecoder(io.LimitReader(body, 8<<20)).Decode(&response) != nil || d.CosyModel(response.Output.ID) != design.Model || (response.Output.Model != "" && response.Output.Model != design.Model) {
		return out, errors.New("未收到匹配的音色 ID，请先在百炼控制台确认创建结果")
	}
	out.ID = response.Output.ID
	if data, err := base64.StdEncoding.DecodeString(response.Output.Preview.Data); err == nil && len(data) > 44 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WAVE" {
		out.Preview = response.Output.Preview.Data
	}
	return out, nil
}
