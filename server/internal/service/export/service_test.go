package export

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	runtime "server-greate/internal/domain/runtime"
	workspace "server-greate/internal/domain/workspace"
)

type testProjects struct{ project workspace.Project }

// Get returns the fixture only to its owner and project.
func (p testProjects) Get(_ context.Context, owner, id string) (workspace.Project, error) {
	if owner != "owner" || id != p.project.ID {
		return workspace.Project{}, workspace.Fail("not_found", "作品不存在")
	}
	return p.project, nil
}

type testJobs struct{ jobs []runtime.Job }

// Jobs returns media fixture jobs for the owned project.
func (j testJobs) Jobs(context.Context, string, string) ([]runtime.Job, error) { return j.jobs, nil }

type testReader struct{ *bytes.Reader }

// Close completes the in-memory artifact read.
func (testReader) Close() error { return nil }

type testArtifacts struct{}

// Open returns a fixture video for a completed job.
func (testArtifacts) Open(context.Context, runtime.Job) (io.ReadSeekCloser, string, error) {
	return testReader{bytes.NewReader([]byte("video-data"))}, "video/mp4", nil
}

type testFiles struct{ data []byte }

// Save captures the completed export for assertions.
func (f *testFiles) Save(_ context.Context, _, _, _ string, data []byte) error {
	f.data = append([]byte(nil), data...)
	return nil
}

// Open exposes the captured export for authorization assertions.
func (f *testFiles) Open(_ context.Context, _, _, _ string) (io.ReadSeekCloser, error) {
	return testReader{bytes.NewReader(f.data)}, nil
}

// TestCreateBuildsStandaloneHTML verifies revision pinning and embedded video content.
func TestCreateBuildsStandaloneHTML(t *testing.T) {
	project := workspace.Project{ID: workspace.ID(), RevisionID: workspace.ID(), Title: "小城", Story: json.RawMessage(`{"start":{"title":"开场","choices":[{"text":"继续","next":"end"}]},"end":{"title":"结局","ending":"end"}}`)}
	job := runtime.Job{ID: workspace.ID(), Kind: runtime.Video, Status: runtime.Succeeded, InputRevisionID: project.RevisionID, Input: json.RawMessage(`{"nodeId":"start"}`)}
	files := &testFiles{}
	svc := New(testProjects{project}, testJobs{[]runtime.Job{job}}, testArtifacts{}, files)
	result, err := svc.Create(context.Background(), "owner", project.ID, project.RevisionID)
	if err != nil {
		t.Fatal(err)
	}
	if result.RevisionID != project.RevisionID || result.Size != len(files.data) || !strings.Contains(string(files.data), "data:video/mp4;base64,") || !strings.Contains(string(files.data), `id="cinema"`) || !strings.Contains(string(files.data), `id="journal"`) {
		t.Fatal("export did not freeze the revision and embed video")
	}
	if _, err = svc.Open(context.Background(), "other", project.ID, result.ID); err == nil {
		t.Fatal("other owner accessed export")
	}
	if _, err = svc.Create(context.Background(), "owner", project.ID, workspace.ID()); err == nil {
		t.Fatal("stale revision was exported")
	}
}

// TestRenderHTMLEscapesStoryMarkup keeps authored text inside JSON instead of executable markup.
func TestRenderHTMLEscapesStoryMarkup(t *testing.T) {
	payload, err := json.Marshal(map[string]string{"title": `</script><script>alert(1)</script>`})
	if err != nil {
		t.Fatal(err)
	}
	html := string(renderHTML(payload, []byte(`{"images":{},"videos":{}}`), []byte(`{"title":"x"}`)))
	if strings.Contains(html, `</script><script>alert(1)`) {
		t.Fatal("story text escaped the JSON script")
	}
}

// TestSelectMediaUsesVideoFirstFrame verifies that a video's opening frame becomes its poster.
func TestSelectMediaUsesVideoFirstFrame(t *testing.T) {
	now := time.Now()
	jobs := []runtime.Job{
		{ID: "newer-image", Kind: runtime.Image, Status: runtime.Succeeded, InputRevisionID: "rev", Input: json.RawMessage(`{"nodeId":"start"}`), CreatedAt: now},
		{ID: "first-frame", Kind: runtime.Image, Status: runtime.Succeeded, InputRevisionID: "rev", Input: json.RawMessage(`{"nodeId":"start"}`), CreatedAt: now.Add(-time.Minute)},
		{ID: "video", Kind: runtime.Video, Status: runtime.Succeeded, InputRevisionID: "rev", Input: json.RawMessage(`{"nodeId":"start","frames":[{"imageJobId":"first-frame"}]}`), CreatedAt: now},
	}
	selected := selectMedia(jobs, "rev", map[string]json.RawMessage{"start": json.RawMessage(`{}`)})
	if selected["start"][runtime.Image].ID != "first-frame" || selected["start"][runtime.Video].ID != "video" {
		t.Fatal("video poster did not match its opening frame")
	}
}

// TestImportCoverSurvivesShotRegistration keeps the authored cover on an externally edited video.
func TestImportCoverSurvivesShotRegistration(t *testing.T) {
	jobs := []runtime.Job{
		{ID: "shot", Kind: runtime.Image, Status: runtime.Succeeded, InputRevisionID: "rev", Input: json.RawMessage(`{"nodeId":"start","shotId":"a"}`), Result: json.RawMessage(`{"origin":"imported"}`), CreatedAt: time.Now()},
		{ID: "cover", Kind: runtime.Image, Status: runtime.Succeeded, InputRevisionID: "rev", Input: json.RawMessage(`{"nodeId":"start"}`), Result: json.RawMessage(`{"origin":"imported"}`)},
		{ID: "film", Kind: runtime.Video, Status: runtime.Succeeded, InputRevisionID: "rev", Input: json.RawMessage(`{"nodeId":"start"}`)},
	}
	got := selectMedia(jobs, "rev", map[string]json.RawMessage{"start": json.RawMessage(`{}`)})
	if got["start"][runtime.Image].ID != "cover" {
		t.Fatal("shot displaced the dedicated cover")
	}
}

// TestExportTitleKeepsTheStoryName verifies that a long description does not fill the player header.
func TestExportTitleKeepsTheStoryName(t *testing.T) {
	if got := exportTitle("暴雨夜的灯塔：海边小镇在暴雨中断电"); got != "暴雨夜的灯塔" {
		t.Fatalf("unexpected player title %q", got)
	}
}
