package media

import "context"

type Synthesizer interface {
	SynthesizeSpeech(context.Context, string, string, string, string, string) ([]byte, string, float64, error)
	SynthesizeTrack(context.Context, string, string, int) ([]byte, string, error)
}

type AudioFiles interface {
	SaveAudio(context.Context, string, string, []byte) error
}

type Preview struct {
	synth Synthesizer
	files AudioFiles
}

// NewPreview ensures every audio preview is backed by a verified OSS object.
func NewPreview(synth Synthesizer, files AudioFiles) *Preview {
	return &Preview{synth, files}
}

// SynthesizeSpeech publishes a voice line for its authenticated owner before playback.
func (p *Preview) SynthesizeSpeech(ctx context.Context, owner, text, voice, rate, pitch, instruction string) ([]byte, string, float64, error) {
	data, mime, duration, err := p.synth.SynthesizeSpeech(ctx, text, voice, rate, pitch, instruction)
	if err != nil {
		return nil, "", 0, err
	}
	if err = p.files.SaveAudio(ctx, owner, mime, data); err != nil {
		return nil, "", 0, ErrUnavailable
	}
	return data, mime, duration, nil
}

// SynthesizeTrack publishes a music or ambience preview before exposing the bytes.
func (p *Preview) SynthesizeTrack(ctx context.Context, owner, category, preset string, seconds int) ([]byte, string, error) {
	data, mime, err := p.synth.SynthesizeTrack(ctx, category, preset, seconds)
	if err != nil {
		return nil, "", err
	}
	if err = p.files.SaveAudio(ctx, owner, mime, data); err != nil {
		return nil, "", ErrUnavailable
	}
	return data, mime, nil
}
