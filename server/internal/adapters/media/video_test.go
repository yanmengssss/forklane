package media

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestVideoRenderer checks that two source images become a nonempty playable MP4.
func TestVideoRenderer(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		if os.Getenv("FORKLANE_TEST_VIDEO_RENDER") != "1" {
			t.Skip("set FORKLANE_TEST_VIDEO_RENDER=1 to test Docker rendering")
		}
		if _, err = exec.LookPath("docker"); err != nil {
			t.Skip("FFmpeg or Docker required")
		}
	}
	dir := t.TempDir()
	inputs := []string{}
	for i := 0; i < 2; i++ {
		picture := image.NewRGBA(image.Rect(0, 0, 16, 16))
		picture.Set(i, i, color.RGBA{R: uint8(100 * i), B: 255, A: 255})
		path := filepath.Join(dir, string(rune('a'+i))+".png")
		file, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err = png.Encode(file, picture); err != nil {
			t.Fatal(err)
		}
		file.Close()
		inputs = append(inputs, path)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	output := filepath.Join(dir, "film.mp4")
	if err := NewVideoRenderer().RenderFrames(ctx, inputs, []int{2, 3}, []string{"暴雨压城", "码头救援"}, output); err != nil {
		t.Fatal(err)
	}
	stat, err := os.Stat(output)
	if err != nil || stat.Size() < 1000 {
		t.Fatalf("unusable video: %v, %v", stat, err)
	}
	probeArgs := []string{"-v", "error", "-show_entries", "format=duration", "-of", "default=noprint_wrappers=1:nokey=1", output}
	probe := exec.CommandContext(ctx, "ffprobe", probeArgs...)
	if _, err := exec.LookPath("ffprobe"); err != nil {
		probeArgs[len(probeArgs)-1] = "/config/film.mp4"
		probe = exec.CommandContext(ctx, "docker", append([]string{"run", "--rm", "--network", "none", "-v", dir + ":/config", "--entrypoint", "ffprobe", dockerFFmpegImage}, probeArgs...)...)
	}
	result, err := probe.Output()
	if err != nil {
		t.Fatal(err)
	}
	seconds, err := strconv.ParseFloat(strings.TrimSpace(string(result)), 64)
	if err != nil || seconds < 4.95 || seconds > 9.05 {
		t.Fatalf("video duration = %q, want at least the requested 5 seconds plus any speech extension: %v", result, err)
	}
	audioArgs := []string{"-v", "error", "-select_streams", "a:0", "-show_entries", "stream=codec_name", "-of", "default=nw=1", output}
	audioProbe := exec.CommandContext(ctx, "ffprobe", audioArgs...)
	if _, err := exec.LookPath("ffprobe"); err != nil {
		audioArgs[len(audioArgs)-1] = "/config/film.mp4"
		audioProbe = exec.CommandContext(ctx, "docker", append([]string{"run", "--rm", "--network", "none", "-v", dir + ":/config", "--entrypoint", "ffprobe", dockerFFmpegImage}, audioArgs...)...)
	}
	audio, err := audioProbe.Output()
	if err != nil || !strings.Contains(string(audio), "codec_name=aac") {
		t.Fatalf("narration audio missing: %s: %v", audio, err)
	}
	framePath := filepath.Join(dir, "caption-frame.png")
	frameArgs := []string{"-hide_banner", "-loglevel", "error", "-y", "-ss", "1", "-i", output, "-frames:v", "1", framePath}
	frameCommand := exec.CommandContext(ctx, "ffmpeg", frameArgs...)
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		frameArgs[7], frameArgs[len(frameArgs)-1] = "/config/film.mp4", "/config/caption-frame.png"
		frameCommand = exec.CommandContext(ctx, "docker", append([]string{"run", "--rm", "--network", "none", "-v", dir + ":/config", dockerFFmpegImage}, frameArgs...)...)
	}
	if detail, err := frameCommand.CombinedOutput(); err != nil {
		t.Fatalf("extract subtitle frame: %v: %s", err, detail)
	}
	file, err := os.Open(framePath)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	frame, err := png.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	bright := 0
	for y := 600; y < 700; y++ {
		for x := 300; x < 980; x++ {
			r, g, b, _ := frame.At(x, y).RGBA()
			if r > 50000 && g > 50000 && b > 50000 {
				bright++
			}
		}
	}
	if bright < 30 {
		t.Fatalf("burned Chinese subtitle not visible: %d bright pixels", bright)
	}
}
