package media

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	d "server-greate/internal/domain/runtime"
	"strings"
)

// RenderEdit binds the authenticated audio namespace to a per-job renderer copy.
func (r VideoRenderer) RenderEdit(ctx context.Context, owner string, images []string, frames []d.VideoFrame, audio *d.VideoAudio, output string) error {
	r.editOwner = owner
	return r.RenderTimeline(ctx, images, frames, audio, output)
}

// pictureGraph maintains a cumulative frame clock so rounding does not compound across shots.
func pictureGraph(frames []d.VideoFrame) (string, int) {
	var b, concat strings.Builder
	elapsed, last := 0, 0
	for i, f := range frames {
		elapsed += f.DurationMs
		end := int(math.Round(float64(elapsed*videoFPS) / 1000))
		count := end - last
		last = end
		fmt.Fprintf(&b, "[%d:v]scale=1280:720:force_original_aspect_ratio=decrease,pad=1280:720:(ow-iw)/2:(oh-ih)/2:black,setsar=1,", i)
		if f.Motion != "" {
			z := fmt.Sprintf("1+0.12*on/%d", count)
			if f.Motion == "out" {
				z = fmt.Sprintf("1.12-0.12*on/%d", count)
			}
			fmt.Fprintf(&b, "zoompan=z='%s':x='iw/2-iw/zoom/2':y='ih/2-ih/zoom/2':d=%d:s=1280x720:fps=24,", z, count)
		} else {
			fmt.Fprintf(&b, "loop=loop=%d:size=1:start=0,", count-1)
		}
		fmt.Fprintf(&b, "settb=1/24,setpts=N,format=yuv420p")
		if f.Transition == "fade" {
			dur := math.Min(.3, float64(f.DurationMs)/3000)
			fmt.Fprintf(&b, ",fade=t=in:d=%.3f,fade=t=out:st=%.3f:d=%.3f", dur, float64(f.DurationMs)/1000-dur, dur)
		}
		fmt.Fprintf(&b, "[p%d];", i)
		fmt.Fprintf(&concat, "[p%d]", i)
	}
	fmt.Fprintf(&b, "%sconcat=n=%d:v=1:a=0", concat.String(), len(frames))
	return b.String(), elapsed
}

// editSubtitle uses only validated style tokens and a separate clock for each caption.
func editSubtitle(c d.TrackClip) narrationCue {
	pos := map[string]int{"top": 8, "middle": 5, "bottom": 2}[c.Position]
	if pos == 0 {
		pos = 2
	}
	size := c.Size
	if size == 0 {
		size = 38
	}
	style := fmt.Sprintf("{\\an%d\\fs%d", pos, size)
	if c.Font == "bold" {
		style += "\\b1"
	} else {
		style += "\\b0"
	}
	if len(c.Color) == 7 {
		style += "\\c&H" + c.Color[5:] + c.Color[3:5] + c.Color[1:3] + "&"
	}
	return narrationCue{Text: c.Text, Style: style + "}", Start: float64(c.StartMs) / 1000, End: float64(c.StartMs+c.DurationMs) / 1000}
}

// renderEdit combines ordered stills, authored subtitle events and independently trimmed audio clips.
func (r *VideoRenderer) renderEdit(ctx context.Context, work string, frames []d.VideoFrame, audio *d.VideoAudio, output string) error {
	if err := d.ValidateEdit(frames, audio.Edit); err != nil {
		return err
	}
	_, fferr := exec.LookPath(r.FFmpeg)
	_, probeErr := exec.LookPath(r.FFprobe)
	prefix := ""
	partial := filepath.Join(work, "output.mp4")
	encoded := partial
	if fferr != nil {
		prefix = "/config/"
		encoded = prefix + "output.mp4"
	}
	args := []string{"-hide_banner", "-loglevel", "error", "-y"}
	for i := range frames {
		args = append(args, "-i", fmt.Sprintf("%sframe-%02d.png", prefix, i))
	}
	graph, total := pictureGraph(frames)
	var captions []narrationCue
	var filters, inputs strings.Builder
	n := 0
	sources := map[string]string{}
	synth := NewAudioPreviewer()
	synth.Bailian = r.Bailian
	synth.Presets = r.Presets
	for _, c := range audio.Edit.Tracks {
		if c.Muted {
			continue
		}
		if c.Kind == "subtitle" {
			captions = append(captions, editSubtitle(c))
			continue
		}
		if c.Volume == 0 {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if c.Kind == "voice" && c.Asset == "" && strings.TrimSpace(c.Text) == "" {
			continue
		}
		key := c.Asset
		if key == "" {
			key = c.Kind + "/" + c.Preset
		}
		name := sources[key]
		if name == "" || c.Kind == "voice" && c.Asset == "" {
			data, mime, err := r.editSound(ctx, synth, c, audio)
			if err != nil {
				return err
			}
			ext := map[string]string{"audio/mpeg": ".mp3", "audio/mp4": ".m4a", "audio/wav": ".wav"}[mime]
			if ext == "" {
				return errors.New("不支持的剪辑音频")
			}
			name = fmt.Sprintf("track-%03d%s", n, ext)
			if err = os.WriteFile(filepath.Join(work, name), data, 0600); err != nil {
				return err
			}
			sources[key] = name
		}
		if c.Kind == "bgm" || c.Kind == "ambience" {
			args = append(args, "-stream_loop", "-1")
		}
		if c.Asset != "" {
			args = append(args, "-f", strings.TrimPrefix(filepath.Ext(name), "."))
		}
		args = append(args, "-i", prefix+name)
		fmt.Fprintf(&filters, ";[%d:a]aresample=48000,atrim=start=%.3f:duration=%.3f,asetpts=PTS-STARTPTS,volume=%.3f", len(frames)+n, float64(c.OffsetMs)/1000, float64(c.DurationMs)/1000, float64(c.Volume)/100)
		if c.FadeInMs > 0 {
			fmt.Fprintf(&filters, ",afade=t=in:d=%.3f", float64(c.FadeInMs)/1000)
		}
		if c.FadeOutMs > 0 {
			fmt.Fprintf(&filters, ",afade=t=out:st=%.3f:d=%.3f", float64(c.DurationMs-c.FadeOutMs)/1000, float64(c.FadeOutMs)/1000)
		}
		fmt.Fprintf(&filters, ",adelay=%d:all=1[a%d]", c.StartMs, n)
		fmt.Fprintf(&inputs, "[a%d]", n)
		n++
	}
	has, err := writeSubtitles(work, captions)
	if err != nil {
		return err
	}
	if has {
		graph += ",ass=" + prefix + "captions.ass:fontsdir=" + prefix + "."
	}
	graph += "[vout]"
	if n > 0 {
		graph += filters.String() + fmt.Sprintf(";%samix=inputs=%d:normalize=0:duration=longest,alimiter=limit=0.95:level=0:latency=1,apad[a]", inputs.String(), n)
	}
	return r.encode(ctx, work, output, args, graph, float64(total)/1000, n > 0, fferr != nil, probeErr != nil, encoded, partial)
}

// editSound reuses uploaded audio or renders a whole line rather than splitting at subtitle breaks.
func (r *VideoRenderer) editSound(ctx context.Context, s *AudioPreviewer, c d.TrackClip, audio *d.VideoAudio) ([]byte, string, error) {
	if c.Asset != "" {
		if r.Presets.Files == nil {
			return nil, "", errors.New("音频存储不可用")
		}
		return r.Presets.Files.ReadAudio(ctx, r.editOwner, c.Asset)
	}
	if c.Kind == "voice" {
		voice := c.Voice
		if voice == "" {
			voice = audio.CharacterVoices[c.Speaker]
		}
		if voice == "" {
			voice = audio.NarratorVoice
		}
		if strings.HasPrefix(voice, "minimax:") && c.Emotion != "" {
			voice += ":" + c.Emotion
		}
		data, mime, _, err := s.SynthesizeSpeech(ctx, c.Text, voice, c.Rate, c.Pitch, c.Instruction)
		return data, mime, err
	}
	kind := c.Kind
	if kind == "effect" {
		kind = "ambience"
	}
	return s.SynthesizeTrack(ctx, kind, c.Preset, 16)
}
