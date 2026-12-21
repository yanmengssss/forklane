package media

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	d "server-greate/internal/domain/runtime"
	storage "server-greate/internal/service/media"
	"server-greate/internal/testoss"
	"strings"
	"testing"
)

// TestEditRender checks a real encoder, overlapping clips, repeated images and separate subtitle timing.
func TestEditRender(t *testing.T) {
	r := NewVideoRenderer()
	if _, err := exec.LookPath(r.FFmpeg); err != nil {
		t.Skip("set FORKLANE_FFMPEG")
	}
	ctx := context.Background()
	dir := t.TempDir()
	src := filepath.Join(dir, "frame.png")
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	if err = png.Encode(f, image.NewRGBA(image.Rect(0, 0, 64, 64))); err != nil {
		t.Fatal(err)
	}
	f.Close()
	var frames []d.VideoFrame
	var paths []string
	for i := 0; i < 23; i++ {
		frames = append(frames, d.VideoFrame{ClipID: fmt.Sprint(i), ShotID: "shot", ImageJobID: "image", DurationMs: 150, DurationSeconds: 1})
		paths = append(paths, src)
	}
	frames[2].Motion = "in"
	frames[3].Transition = "fade"
	files, err := NewFiles(testoss.New(t).Client(), "bucket")
	if err != nil {
		t.Fatal(err)
	}
	r.Presets.Files = files
	wav := filepath.Join(dir, "voice.wav")
	if err = writeAmbience(wav, "rain", 2); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(wav)
	if err != nil {
		t.Fatal(err)
	}
	svc := storage.NewPreview(NewAudioPreviewer(), files)
	asset, err := svc.UploadClip(ctx, "editor", raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = svc.ReadClip(ctx, "stranger", asset); err == nil {
		t.Fatal("foreign audio leaked")
	}
	edit := &d.VideoEdit{Tracks: []d.TrackClip{
		{ID: "sub", Kind: "subtitle", Text: "跨镜头", Color: "#ffee00", Position: "middle", StartMs: 320, DurationMs: 2050},
		{ID: "music", Kind: "bgm", Preset: "tense", StartMs: 800, DurationMs: 2100, Volume: 28, FadeOutMs: 200},
		{ID: "speech", Kind: "voice", Asset: asset, OffsetMs: 120, StartMs: 400, DurationMs: 1200, Volume: 100},
	}}
	output := filepath.Join(dir, "out.mp4")
	if err = r.RenderEdit(ctx, "editor", paths, frames, &d.VideoAudio{Edit: edit}, output); err != nil {
		t.Fatal(err)
	}
	data, err := exec.Command(r.FFmpeg, "-i", output, "-f", "null", "-").CombinedOutput()
	if err != nil || !strings.Contains(string(data), "Duration: 00:00:03.4") || !strings.Contains(string(data), "Audio: aac") {
		t.Fatalf("bad streams: %s", data)
	}
}
