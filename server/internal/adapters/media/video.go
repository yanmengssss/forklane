package media

import (
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	d "server-greate/internal/domain/runtime"
)

type VideoRenderer struct {
	Bailian   *Bailian
	editOwner string
	Presets   AudioPresets
	FFmpeg    string
	FFprobe   string
}

const dockerFFmpegImage = "lscr.io/linuxserver/ffmpeg:latest"

// NewVideoRenderer selects locally installed FFmpeg tools or configured executable paths.
func NewVideoRenderer() *VideoRenderer {
	ffmpeg, ffprobe := os.Getenv("FORKLANE_FFMPEG"), os.Getenv("FORKLANE_FFPROBE")
	if ffmpeg == "" {
		ffmpeg = "ffmpeg"
	}
	if ffprobe == "" {
		ffprobe = "ffprobe"
	}
	return &VideoRenderer{FFmpeg: ffmpeg, FFprobe: ffprobe}
}

// Render combines verified source PNGs into a playable H.264 MP4 with fixed scene timing.
func (r *VideoRenderer) Render(ctx context.Context, images []string, seconds int, output string) error {
	durations := make([]int, len(images))
	for index := range durations {
		durations[index] = seconds
	}
	return r.RenderFrames(ctx, images, durations, nil, output)
}

// RenderFrames combines verified source PNGs and burns timed captions into an H.264 MP4.
func (r *VideoRenderer) RenderFrames(ctx context.Context, images []string, durations []int, captions []string, output string) error {
	return r.RenderFramesWithAudio(ctx, images, durations, captions, nil, output)
}

// RenderFramesWithAudio combines verified source PNGs with optional multi-voice narration, mood BGM, and ambience.
func (r *VideoRenderer) RenderFramesWithAudio(ctx context.Context, images []string, durations []int, captions []string, audio *d.VideoAudio, output string) error {
	return r.renderTimelineInternal(ctx, images, durations, captions, nil, audio, output)
}

// RenderTimeline combines verified source PNGs using per-frame voice, rate, pitch, pause, subtitle, and audio mix settings.
func (r *VideoRenderer) RenderTimeline(ctx context.Context, images []string, frames []d.VideoFrame, audio *d.VideoAudio, output string) error {
	if len(images) < 1 || len(images) > d.MaxVideoFrames || len(frames) != len(images) {
		return errors.New("invalid video render request")
	}
	durations := make([]int, len(frames))
	captions := make([]string, len(frames))
	for i, frame := range frames {
		durations[i] = frame.DurationSeconds
		captions[i] = frame.Subtitle
	}
	return r.renderTimelineInternal(ctx, images, durations, captions, frames, audio, output)
}

func (r *VideoRenderer) renderTimelineInternal(ctx context.Context, images []string, durations []int, captions []string, frames []d.VideoFrame, audio *d.VideoAudio, output string) error {
	if len(images) < 1 || len(images) > d.MaxVideoFrames || len(durations) != len(images) || (captions != nil && len(captions) != len(images)) {
		return errors.New("invalid video render request")
	}
	for _, seconds := range durations {
		if seconds < 1 || seconds > 10 {
			return errors.New("invalid video render request")
		}
	}
	work, err := os.MkdirTemp(filepath.Dir(output), "render-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	for i, source := range images {
		input, err := os.Open(source)
		if err != nil {
			return err
		}
		info, format, inspectErr := image.DecodeConfig(input)
		if inspectErr != nil || format != "png" || info.Width < 1 || info.Height < 1 || info.Width > 8192 || info.Height > 8192 {
			input.Close()
			return errors.New("video source image is invalid")
		}
		if _, err = input.Seek(0, io.SeekStart); err != nil {
			input.Close()
			return err
		}
		name := fmt.Sprintf("frame-%02d.png", i)
		if os.Link(source, filepath.Join(work, name)) == nil {
			input.Close()
			continue
		}
		frame, err := os.Create(filepath.Join(work, name))
		if err != nil {
			input.Close()
			return err
		}
		_, copyErr := io.Copy(frame, input)
		input.Close()
		copyErr = errors.Join(copyErr, frame.Close())
		if copyErr != nil {
			return copyErr
		}
	}
	if audio != nil && audio.Edit != nil {
		return r.renderEdit(ctx, work, frames, audio, output)
	}
	cues, timedDurations, fadeSec, totalDuration, err := renderNarrationWithFrames(ctx, work, captions, durations, frames, audio, r.Bailian)
	if err != nil {
		debugStage("narration", err)
		return err
	}
	hasNarration := len(cues) > 0
	scoreSeconds := max(1, int(math.Ceil(totalDuration)))
	mood := ""
	ambience := ""
	levels := audioMixLevels{bgmGain: 0.28, ambienceGain: 0.22}
	if audio != nil {
		if !audio.BgmMuted {
			mood = strings.TrimSpace(audio.Mood)
		}
		if !audio.AmbienceMuted {
			ambience = strings.TrimSpace(audio.Ambience)
		}
		if audio.BgmVolume > 0 {
			levels.bgmGain = math.Round(float64(audio.BgmVolume)) / 100.0
		}
		if audio.AmbienceVolume > 0 {
			levels.ambienceGain = math.Round(float64(audio.AmbienceVolume)) / 100.0
		}
	}
	if mood == "" && hasNarration && (audio == nil || !audio.BgmMuted) {
		mood = "calm"
	}
	bgmFile, bgmLoop, err := r.Presets.prepareOptionalAudioTrack(ctx, work, "bgm", mood, "score", scoreSeconds, writeMoodScore)
	if err != nil {
		return err
	}
	ambienceFile, ambienceLoop, err := r.Presets.prepareOptionalAudioTrack(ctx, work, "ambience", ambience, "ambience", scoreSeconds, writeAmbience)
	if err != nil {
		return err
	}
	hasBGM := bgmFile != ""
	hasAmbience := ambienceFile != ""
	hasAudioTrack := hasNarration || hasBGM || hasAmbience
	assFilter := ""
	if hasNarration {
		hasCaption, captionErr := writeSubtitles(work, cues)
		if captionErr != nil {
			return captionErr
		}
		if hasCaption {
			assFilter = "ass=captions.ass:fontsdir=."
		}
	}
	partial := filepath.Join(work, "output.mp4")
	encoded := partial
	_, ffmpegErr := exec.LookPath(r.FFmpeg)
	_, ffprobeErr := exec.LookPath(r.FFprobe)
	useDocker := ffmpegErr != nil
	if useDocker {
		encoded = "/config/output.mp4"
		if assFilter != "" {
			assFilter = "ass=/config/captions.ass:fontsdir=/config"
		}
	}
	args := []string{"-hide_banner", "-loglevel", "error", "-y"}
	for i := range images {
		frameFile := fmt.Sprintf("frame-%02d.png", i)
		if useDocker {
			frameFile = "/config/" + frameFile
		}
		args = append(args, "-i", frameFile)
	}
	if hasNarration {
		for _, cue := range cues {
			voice := cue.File
			if useDocker {
				voice = "/config/" + voice
			}
			args = append(args, "-i", voice)
		}
	}
	if hasBGM {
		score := bgmFile
		if useDocker {
			score = "/config/" + score
		}
		if bgmLoop {
			args = append(args, "-stream_loop", "-1")
		}
		args = append(args, "-i", score)
	}
	if hasAmbience {
		amb := ambienceFile
		if useDocker {
			amb = "/config/" + amb
		}
		if ambienceLoop {
			args = append(args, "-stream_loop", "-1")
		}
		args = append(args, "-i", amb)
	}
	filterComplex := buildVideoFilterComplexWithLevels(timedDurations, fadeSec, assFilter, cues, hasBGM, hasAmbience, totalDuration, levels)
	return r.encode(ctx, work, output, args, filterComplex, totalDuration, hasAudioTrack, useDocker, ffprobeErr != nil, encoded, partial)
}

// encode runs a bounded filter graph from disk and verifies the finished streams before publication.
func (r *VideoRenderer) encode(ctx context.Context, work, output string, args []string, graph string, totalDuration float64, hasAudioTrack, useDocker, noProbe bool, encoded, partial string) error {
	if err := os.WriteFile(filepath.Join(work, "graph.txt"), []byte(graph), 0600); err != nil {
		return err
	}
	script := "graph.txt"
	if useDocker {
		script = "/config/graph.txt"
	}
	args = append(args, "-filter_complex_threads", "2", "-filter_complex_script", script, "-map", "[vout]", "-t", fmt.Sprintf("%.3f", totalDuration), "-c:v", "libx264", "-preset", "veryfast")
	if hasAudioTrack {
		args = append(args, "-map", "[a]", "-c:a", "aac", "-b:a", "96k")
	}
	args = append(args, "-movflags", "+faststart", encoded)
	command := exec.CommandContext(ctx, r.FFmpeg, args...)
	if useDocker {
		command = exec.CommandContext(ctx, "docker", append([]string{"run", "--rm", "--network", "none", "-v", filepath.ToSlash(work) + ":/config", dockerFFmpegImage}, args...)...)
	}
	command.Dir = work
	if detail, runErr := command.CombinedOutput(); runErr != nil {
		debugStage("ffmpeg", fmt.Errorf("%w: %s", runErr, limitDetail(detail)))
		return fmt.Errorf("video render failed: %w: %s", runErr, limitDetail(detail))
	}
	if !useDocker && noProbe {
		// An FFmpeg-only installation can inspect the streams during its mandatory full decode.
		probe := exec.CommandContext(ctx, r.FFmpeg, "-hide_banner", "-nostats", "-i", partial, "-f", "null", "-")
		detail, probeErr := probe.CombinedOutput()
		if probeErr != nil || !strings.Contains(string(detail), "Video: h264") || (hasAudioTrack && !strings.Contains(string(detail), "Audio: aac")) {
			return errors.New("rendered video failed playback verification")
		}
	} else {
		probeArgs := []string{"-v", "error", "-select_streams", "v:0", "-show_entries", "stream=codec_name", "-of", "default=nw=1", partial}
		probe := exec.CommandContext(ctx, r.FFprobe, probeArgs...)
		if useDocker {
			probeArgs[len(probeArgs)-1] = "/config/output.mp4"
			probe = exec.CommandContext(ctx, "docker", append([]string{"run", "--rm", "--network", "none", "-v", filepath.ToSlash(work) + ":/config", "--entrypoint", "ffprobe", dockerFFmpegImage}, probeArgs...)...)
		}
		if detail, runErr := probe.CombinedOutput(); runErr != nil || !strings.Contains(string(detail), "codec_name=h264") {
			return errors.New("rendered video failed playback verification")
		}
		if hasAudioTrack {
			audioArgs := []string{"-v", "error", "-select_streams", "a:0", "-show_entries", "stream=codec_name", "-of", "default=nw=1", partial}
			audioProbe := exec.CommandContext(ctx, r.FFprobe, audioArgs...)
			if useDocker {
				audioArgs[len(audioArgs)-1] = "/config/output.mp4"
				audioProbe = exec.CommandContext(ctx, "docker", append([]string{"run", "--rm", "--network", "none", "-v", filepath.ToSlash(work) + ":/config", "--entrypoint", "ffprobe", dockerFFmpegImage}, audioArgs...)...)
			}
			if detail, runErr := audioProbe.CombinedOutput(); runErr != nil || !strings.Contains(string(detail), "codec_name=aac") {
				return errors.New("rendered video is missing its narration audio")
			}
		}
		decodeArgs := []string{"-hide_banner", "-loglevel", "error", "-i", partial, "-f", "null", "-"}
		decode := exec.CommandContext(ctx, r.FFmpeg, decodeArgs...)
		if useDocker {
			decodeArgs[4] = "/config/output.mp4"
			decode = exec.CommandContext(ctx, "docker", append([]string{"run", "--rm", "--network", "none", "-v", filepath.ToSlash(work) + ":/config", dockerFFmpegImage}, decodeArgs...)...)
		}
		if detail, runErr := decode.CombinedOutput(); runErr != nil {
			return fmt.Errorf("rendered video failed decode: %w: %s", runErr, limitDetail(detail))
		}
	}
	stat, err := os.Stat(partial)
	if err != nil || stat.Size() == 0 {
		return errors.New("rendered video is empty")
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return os.Rename(partial, output)
}

// limitDetail keeps encoder diagnostics bounded and free of large command output.
func limitDetail(detail []byte) string {
	if len(detail) > 500 {
		detail = detail[:500]
	}
	return string(detail)
}

// debugStage prints render failure details to stderr when FORKLANE_DEBUG_MEDIA is set.
func debugStage(stage string, err error) {
	if os.Getenv("FORKLANE_DEBUG_MEDIA") == "" {
		return
	}
	fmt.Fprintf(os.Stderr, "media render stage=%s error=%v\n", stage, err)
}
