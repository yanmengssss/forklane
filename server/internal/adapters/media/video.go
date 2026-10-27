package media

import (
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type VideoRenderer struct {
	FFmpeg  string
	FFprobe string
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
	if len(images) < 1 || len(images) > 12 || len(durations) != len(images) || (captions != nil && len(captions) != len(images)) {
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
		frame, err := os.Create(filepath.Join(work, name))
		if err != nil {
			input.Close()
			return err
		}
		_, copyErr := io.Copy(frame, io.LimitReader(input, 21<<20))
		input.Close()
		frame.Close()
		if copyErr != nil {
			return copyErr
		}
	}
	cues, timedDurations, err := renderNarration(ctx, work, captions, durations)
	if err != nil {
		return err
	}
	var concat strings.Builder
	totalSeconds := 0
	for i, seconds := range timedDurations {
		fmt.Fprintf(&concat, "file 'frame-%02d.png'\nduration %d\n", i, seconds)
		totalSeconds += seconds
	}
	fmt.Fprintf(&concat, "file 'frame-%02d.png'\n", len(images)-1)
	if err = os.WriteFile(filepath.Join(work, "frames.txt"), []byte(concat.String()), 0600); err != nil {
		return err
	}
	hasNarration := len(cues) > 0
	if hasNarration {
		if err = writeScore(filepath.Join(work, "score.wav"), totalSeconds); err != nil {
			return err
		}
	}
	filter := "fps=24,scale=1280:720:force_original_aspect_ratio=decrease,pad=1280:720:(ow-iw)/2:(oh-ih)/2,format=yuv420p"
	if hasNarration {
		hasCaption, captionErr := writeSubtitles(work, cues)
		if captionErr != nil {
			return captionErr
		}
		if hasCaption {
			filter += ",ass=captions.ass:fontsdir=."
		}
	}
	partial := filepath.Join(work, "output.mp4")
	input, encoded := "frames.txt", partial
	_, ffmpegErr := exec.LookPath(r.FFmpeg)
	_, ffprobeErr := exec.LookPath(r.FFprobe)
	useDocker := ffmpegErr != nil || ffprobeErr != nil
	if useDocker {
		input, encoded = "/config/frames.txt", "/config/output.mp4"
		filter = strings.ReplaceAll(filter, "ass=captions.ass:fontsdir=.", "ass=/config/captions.ass:fontsdir=/config")
	}
	args := []string{"-hide_banner", "-loglevel", "error", "-y", "-f", "concat", "-safe", "0", "-i", input}
	if hasNarration {
		for _, cue := range cues {
			voice := cue.File
			if useDocker {
				voice = "/config/" + voice
			}
			args = append(args, "-i", voice)
		}
		score := "score.wav"
		if useDocker {
			score = "/config/score.wav"
		}
		args = append(args, "-i", score)
	}
	args = append(args, "-t", fmt.Sprint(totalSeconds), "-vf", filter, "-map", "0:v", "-c:v", "libx264", "-preset", "veryfast")
	if hasNarration {
		fadeStart := max(0, totalSeconds-2)
		var mix strings.Builder
		for index, cue := range cues {
			fmt.Fprintf(&mix, "[%d:a]adelay=%d:all=1,volume=1.5[v%d];", index+1, int(cue.Delay*1000+0.5), index)
		}
		for index := range cues {
			fmt.Fprintf(&mix, "[v%d]", index)
		}
		fmt.Fprintf(&mix, "amix=inputs=%d:duration=longest:normalize=0[voice];[%d:a]volume=0.3,afade=t=out:st=%d:d=2[bg];[voice][bg]amix=inputs=2:duration=longest:normalize=0,alimiter=limit=0.95[a]", len(cues), len(cues)+1, fadeStart)
		args = append(args, "-filter_complex", mix.String(), "-map", "[a]", "-c:a", "aac", "-b:a", "96k")
	}
	args = append(args, "-movflags", "+faststart", encoded)
	command := exec.CommandContext(ctx, r.FFmpeg, args...)
	if useDocker {
		command = exec.CommandContext(ctx, "docker", append([]string{"run", "--rm", "--network", "none", "-v", work + ":/config", dockerFFmpegImage}, args...)...)
	}
	command.Dir = work
	if detail, runErr := command.CombinedOutput(); runErr != nil {
		return fmt.Errorf("video render failed: %w: %s", runErr, limitDetail(detail))
	}
	probeArgs := []string{"-v", "error", "-select_streams", "v:0", "-show_entries", "stream=codec_name", "-of", "default=nw=1", partial}
	probe := exec.CommandContext(ctx, r.FFprobe, probeArgs...)
	if useDocker {
		probeArgs[len(probeArgs)-1] = "/config/output.mp4"
		probe = exec.CommandContext(ctx, "docker", append([]string{"run", "--rm", "--network", "none", "-v", work + ":/config", "--entrypoint", "ffprobe", dockerFFmpegImage}, probeArgs...)...)
	}
	if detail, runErr := probe.CombinedOutput(); runErr != nil || !strings.Contains(string(detail), "codec_name=h264") {
		return errors.New("rendered video failed playback verification")
	}
	if hasNarration {
		audioArgs := []string{"-v", "error", "-select_streams", "a:0", "-show_entries", "stream=codec_name", "-of", "default=nw=1", partial}
		audioProbe := exec.CommandContext(ctx, r.FFprobe, audioArgs...)
		if useDocker {
			audioArgs[len(audioArgs)-1] = "/config/output.mp4"
			audioProbe = exec.CommandContext(ctx, "docker", append([]string{"run", "--rm", "--network", "none", "-v", work + ":/config", "--entrypoint", "ffprobe", dockerFFmpegImage}, audioArgs...)...)
		}
		if detail, runErr := audioProbe.CombinedOutput(); runErr != nil || !strings.Contains(string(detail), "codec_name=aac") {
			return errors.New("rendered video is missing its narration audio")
		}
	}
	decodeArgs := []string{"-hide_banner", "-loglevel", "error", "-i", partial, "-f", "null", "-"}
	decode := exec.CommandContext(ctx, r.FFmpeg, decodeArgs...)
	if useDocker {
		decodeArgs[4] = "/config/output.mp4"
		decode = exec.CommandContext(ctx, "docker", append([]string{"run", "--rm", "--network", "none", "-v", work + ":/config", dockerFFmpegImage}, decodeArgs...)...)
	}
	if detail, runErr := decode.CombinedOutput(); runErr != nil {
		return fmt.Errorf("rendered video failed decode: %w: %s", runErr, limitDetail(detail))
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
