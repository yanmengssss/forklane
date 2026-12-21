package pipeline

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"

	d "server-greate/internal/domain/runtime"
)

type mediaFixture struct {
	t                          *testing.T
	temp                       string
	inputs                     map[string][]byte
	opened, closed             int
	output                     []byte
	rendered                   []byte
	refs                       [][]byte
	key                        string
	renderErr, uploadErr       error
	cancelRender, cancelUpload context.CancelFunc
	cancelDownload             context.CancelFunc
}

type trackedInput struct {
	io.ReadSeeker
	fixture *mediaFixture
}

// Read can interrupt a frame download after it has produced partial data.
func (input trackedInput) Read(p []byte) (int, error) {
	n, err := input.ReadSeeker.Read(p)
	if input.fixture.cancelDownload != nil {
		input.fixture.cancelDownload()
		return n, context.Canceled
	}
	return n, err
}

// Close records the release of an object reader.
func (input trackedInput) Close() error {
	input.fixture.closed++
	return nil
}

// Job returns a completed image within the test project's revision history.
func (f *mediaFixture) Job(_ context.Context, owner, project, id string) (d.Job, error) {
	if owner != "user" || project != "project" {
		f.t.Fatal("missing owner or project scope")
	}
	revision := "revision"
	if id == "foreign" {
		revision = "unrelated"
	}
	return d.Job{ID: id, Owner: owner, ProjectID: project, Kind: d.Image, Status: d.Succeeded, InputRevisionID: revision, Result: json.RawMessage(`{"objectKey":"archive/input.png","simulated":true}`)}, nil
}

// Open provides a source stream without exposing any path to the worker.
func (f *mediaFixture) Open(ctx context.Context, job d.Job) (io.ReadSeekCloser, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	data, ok := f.inputs[job.ID]
	if !ok {
		return nil, "", d.ErrNotFound
	}
	f.opened++
	return trackedInput{bytes.NewReader(data), f}, "image/png", nil
}

// Save asserts that all temporary resources are gone before the upload attempt.
func (f *mediaFixture) Save(_ context.Context, job d.Job, data []byte) (string, error) {
	f.assertClean()
	if job.ID != "new" || f.output != nil {
		f.t.Fatal("wrong or duplicate upload")
	}
	f.output = bytes.Clone(data)
	if f.cancelUpload != nil {
		f.cancelUpload()
	}
	return f.key, f.uploadErr
}

// Generate returns a provider response for a plain prompt.
func (f *mediaFixture) Generate(context.Context, string, string) ([]byte, error) {
	return f.rendered, nil
}

// GenerateWithReferences captures the prepared inline references sent to the provider.
func (f *mediaFixture) GenerateWithReferences(_ context.Context, _, _ string, references [][]byte) ([]byte, error) {
	f.refs = references
	return f.rendered, nil
}

// RenderFrames checks the staged inputs and leaves a partial file even on simulated failure.
func (f *mediaFixture) RenderFrames(_ context.Context, paths []string, durations []int, captions []string, output string) error {
	if len(paths) != 2 || len(durations) != 2 || durations[1] != 3 || len(captions) != 2 || captions[0] != "first" {
		f.t.Fatal("incomplete video timeline")
	}
	for i, id := range []string{"one", "two"} {
		frame, err := os.ReadFile(paths[i])
		if err != nil || !bytes.Equal(frame, f.inputs[id]) || filepath.Dir(paths[i]) != filepath.Dir(output) {
			f.t.Fatalf("invalid temporary frame %q: %v", id, err)
		}
	}
	if err := os.WriteFile(output, f.rendered, 0600); err != nil {
		return err
	}
	if f.cancelRender != nil {
		f.cancelRender()
	}
	return f.renderErr
}

type timelineFixture struct{ *mediaFixture }

// RenderTimeline checks that object staging preserves audio and per-shot narration settings.
func (f timelineFixture) RenderTimeline(ctx context.Context, paths []string, frames []d.VideoFrame, audio *d.VideoAudio, output string) error {
	if len(frames) != 2 || frames[0].Speaker != "actor" || audio == nil || audio.Mood != "calm" {
		f.t.Fatal("timeline settings lost")
	}
	return f.mediaFixture.RenderFrames(ctx, paths, []int{frames[0].DurationSeconds, frames[1].DurationSeconds}, []string{frames[0].Subtitle, frames[1].Subtitle}, output)
}

// RenderFrames catches accidental use of the legacy renderer for a complete timeline.
func (f timelineFixture) RenderFrames(context.Context, []string, []int, []string, string) error {
	return errors.New("timeline renderer was bypassed")
}

// assertClean checks both object streams and the worker's temporary root.
func (f *mediaFixture) assertClean() {
	f.t.Helper()
	if f.closed != f.opened {
		f.t.Fatalf("opened %d but closed %d", f.opened, f.closed)
	}
	entries, err := os.ReadDir(f.temp)
	if err != nil || len(entries) != 0 {
		f.t.Fatalf("unexpected scratch files %v, error %v", entries, err)
	}
}

// newMediaFixture isolates the OS scratch directory for each worker invocation.
func newMediaFixture(t *testing.T) (*Worker, *mediaFixture, d.Job) {
	t.Helper()
	f := &mediaFixture{t: t, temp: t.TempDir(), key: "archive/output.mp4", inputs: map[string][]byte{"one": []byte("A"), "two": []byte("B")}, rendered: []byte("video")}
	for _, name := range []string{"TEMP", "TMP", "TMPDIR"} {
		t.Setenv(name, f.temp)
	}
	w := &Worker{}
	w.SetMedia(MediaWork{Images: f, Videos: f, Jobs: f, Files: f})
	return w, f, d.Job{ID: "new", Owner: "user", ProjectID: "project", InputRevisionID: "revision"}
}

// TestMediaImageObjects exercises memory-only reference compression and verified publication.
func TestMediaImageObjects(t *testing.T) {
	w, f, job := newMediaFixture(t)
	for _, name := range []string{"TEMP", "TMP", "TMPDIR"} {
		t.Setenv(name, filepath.Join(f.temp, "nonexistent"))
	}
	var source bytes.Buffer
	if err := png.Encode(&source, image.NewRGBA(image.Rect(0, 0, 3, 4))); err != nil {
		t.Fatal(err)
	}
	f.inputs["one"] = source.Bytes()
	f.key = "archive/output.png"
	f.rendered = source.Bytes()
	job.Kind = d.Image
	job.Input = json.RawMessage(`{"referenceImageJobIds":["one"]}`)
	result, _, err := w.executeMedia(context.Background(), job)
	if err != nil {
		t.Fatal(err)
	}
	if f.opened != 1 || len(f.refs) != 1 || !bytes.Equal(f.output, source.Bytes()) {
		t.Fatal("reference or uploaded image missing")
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(f.refs[0]))
	if err != nil || cfg.Width != 3 || cfg.Height != 4 {
		t.Fatalf("invalid reference: %v", err)
	}
	var meta map[string]any
	if json.Unmarshal(result, &meta) != nil || meta["objectKey"] != f.key || meta["mediaType"] != "image/png" || meta["inputRevisionId"] != "revision" || meta["fileUrl"] != "/api/v1/projects/project/generation-runs/new/file" {
		t.Fatalf("unexpected image result: %s", result)
	}
	f.assertClean()
}

// TestMediaImageFailure rejects invalid references and unconfirmed uploads without a result.
func TestMediaImageFailure(t *testing.T) {
	for _, mode := range []string{"invalid", "foreign", "upload", "emptyKey", "emptyImage", "cancelUpload"} {
		t.Run(mode, func(t *testing.T) {
			w, f, job := newMediaFixture(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			job.Kind = d.Image
			job.Input = json.RawMessage(`{}`)
			switch mode {
			case "invalid":
				job.Input = json.RawMessage(`{"referenceImageJobIds":["one"]}`)
			case "foreign":
				job.Input = json.RawMessage(`{"referenceImageJobIds":["foreign"]}`)
			case "upload":
				f.uploadErr = errors.New("upload failed")
			case "emptyKey":
				f.key = ""
			case "emptyImage":
				f.rendered = nil
			case "cancelUpload":
				f.cancelUpload = cancel
			}
			result, _, err := w.executeMedia(ctx, job)
			if err == nil || result != nil {
				t.Fatalf("unexpected publication: %s", result)
			}
			if mode == "foreign" && f.opened != 0 {
				t.Fatal("foreign source opened")
			}
			if mode == "invalid" && f.closed != 1 {
				t.Fatal("invalid reference not closed")
			}
			if (mode == "foreign" || mode == "invalid" || mode == "emptyImage") && f.output != nil {
				t.Fatal("invalid output uploaded")
			}
			if mode == "cancelUpload" && !errors.Is(err, context.Canceled) {
				t.Fatalf("unexpected cancellation: %v", err)
			}
			f.assertClean()
		})
	}
}

// TestMediaVideoObjects ensures that every rendering exit cleans staged frames and partial video.
func TestMediaVideoObjects(t *testing.T) {
	for _, mode := range []string{"success", "timeline", "missingFrame", "cancelDownload", "renderFailure", "cancelRender", "uploadFailure", "emptyVideo"} {
		t.Run(mode, func(t *testing.T) {
			w, f, job := newMediaFixture(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			job.Kind = d.Video
			job.Input = json.RawMessage(`{"imageJobIds":["one","two"],"frames":[{"durationSeconds":2,"subtitle":"first","speaker":"actor"},{"durationSeconds":3,"subtitle":"second"}],"audio":{"mood":"calm"}}`)
			switch mode {
			case "timeline":
				w.media.Videos = timelineFixture{f}
			case "cancelDownload":
				f.cancelDownload = cancel
			case "missingFrame":
				delete(f.inputs, "two")
			case "renderFailure":
				f.renderErr = errors.New("ffmpeg failed")
			case "cancelRender":
				f.cancelRender = cancel
			case "uploadFailure":
				f.uploadErr = errors.New("upload failed")
			case "emptyVideo":
				f.rendered = nil
			}
			result, _, err := w.executeMedia(ctx, job)
			f.assertClean()
			success := mode == "success" || mode == "timeline"
			if success || mode == "uploadFailure" {
				if !bytes.Equal(f.output, f.rendered) || f.closed != 2 {
					t.Fatal("missing upload or source")
				}
			} else if f.output != nil {
				t.Fatal("invalid video uploaded")
			}
			if !success {
				if err == nil || result != nil {
					t.Fatalf("unexpected publication: %s", result)
				}
				if (mode == "cancelRender" || mode == "cancelDownload") && !errors.Is(err, context.Canceled) {
					t.Fatalf("unexpected cancellation: %v", err)
				}
				if (mode == "missingFrame" || mode == "cancelDownload") && f.closed != 1 {
					t.Fatal("first input not released")
				}
				return
			}
			var meta map[string]any
			if err != nil || json.Unmarshal(result, &meta) != nil || meta["objectKey"] != f.key || meta["mediaType"] != "video/mp4" || meta["captionsBurned"] != true || meta["usesSimulatedImages"] != true {
				t.Fatalf("unexpected video result: %s, %v", result, err)
			}
		})
	}
}
