package media

import (
	"context"
	d "server-greate/internal/domain/runtime"
	"strings"
	"unicode/utf8"
)

type VoiceDesign struct {
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
	Text   string `json:"text"`
}
type DesignedVoice struct {
	ID      string `json:"id"`
	Preview string `json:"preview"`
}
type designer interface {
	CosyVoiceConfigured() bool
	DesignVoice(context.Context, VoiceDesign) (DesignedVoice, error)
}

// CosyVoiceConfigured reports whether the synthesizer has server-side Bailian credentials.
func (p *Preview) CosyVoiceConfigured() bool {
	provider, ok := p.synth.(designer)
	return ok && provider.CosyVoiceConfigured()
}

// DesignVoice accepts only supported target models and bounded prompts for an explicit creation request.
func (p *Preview) DesignVoice(ctx context.Context, in VoiceDesign) (DesignedVoice, error) {
	var zero DesignedVoice
	if !p.CosyVoiceConfigured() {
		return zero, d.Fail("invalid", "请先配置服务端 cosyVoice.key")
	}
	in.Prompt = strings.TrimSpace(in.Prompt)
	in.Text = strings.TrimSpace(in.Text)
	if in.Model != d.CosyPlus && in.Model != d.CosyFlash {
		return zero, d.Fail("invalid", "不支持的百炼语音模型")
	}
	if in.Prompt == "" || utf8.RuneCountInString(in.Prompt) > 500 || utf8.RuneCountInString(in.Text) < 15 || utf8.RuneCountInString(in.Text) > 200 {
		return zero, d.Fail("invalid", "请填写 1 至 500 字音色描述和 15 至 200 字试听台词")
	}
	out, err := p.synth.(designer).DesignVoice(ctx, in)
	if err != nil {
		return zero, d.Fail("invalid", err.Error())
	}
	return out, nil
}
