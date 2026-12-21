package export

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"server-greate/internal/domain/creative"
	d "server-greate/internal/domain/runtime"
	w "server-greate/internal/domain/workspace"
)

// productionFixture builds a complete story with a choice and two distinct endings.
func productionFixture() (w.Project, []d.Job) {
	p := w.Project{ID: "demo", RevisionID: "rev", Title: "渡口", Story: json.RawMessage(`{"start":{"title":"登船","choices":[{"id":"x","text":"东","next":"east"},{"id":"y","text":"西","next":"west"}]},"east":{"ending":"东"},"west":{"ending":"西"}}`)}
	jobs := []d.Job{}
	for _, id := range []string{"start", "east", "west"} {
		in, _ := json.Marshal(d.GenerationInput{NodeID: id})
		jobs = append(jobs, d.Job{ID: id, Status: d.Succeeded, Kind: d.Video, Input: in, InputRevisionID: "rev", Result: json.RawMessage(`{"origin":"imported","fileUrl":"https://untrusted.invalid/watch"}`)})
	}
	return p, jobs
}

// TestStreamRequiresAuthorizedCompleteCurrentVideos protects both media URLs and revision-scoped progress.
func TestStreamRequiresAuthorizedCompleteCurrentVideos(t *testing.T) {
	p, jobs := productionFixture()
	svc := New(testProjects{p}, testJobs{jobs}, nil, nil)
	ctx := context.Background()
	if _, err := svc.Stream(ctx, "other", "demo", "rev"); err == nil {
		t.Fatal("cross-owner playback")
	}
	if _, err := svc.ProductionStatus(ctx, "owner", "demo", "old"); err == nil {
		t.Fatal("stale revision")
	}
	report, err := svc.ProductionStatus(ctx, "owner", "demo", "rev")
	if err != nil || report.PlayURL != "/api/v1/projects/demo/play?revisionId=rev" || report.Current != 3 {
		t.Fatalf("%+v %v", report, err)
	}
	html, err := svc.Stream(ctx, "owner", "demo", "rev")
	if err != nil || !strings.Contains(string(html), "/api/v1/projects/demo/generation-runs/start/file") || strings.Contains(string(html), "untrusted.invalid") {
		t.Fatal("unsafe or missing media path", err)
	}
	jobs[0].Result = json.RawMessage(`{"usesSimulatedImages":true}`)
	jobs[1].Outdated = true
	jobs[2].Status = d.Failed
	report, err = svc.ProductionStatus(ctx, "owner", "demo", "rev")
	if err != nil || report.PlayURL != "" || strings.Join(report.Review, ",") != "east,start" || strings.Join(report.Missing, ",") != "west" {
		t.Fatalf("%+v %v", report, err)
	}
	if _, err = svc.Stream(ctx, "owner", "demo", "rev"); err == nil {
		t.Fatal("incomplete streaming player")
	}
}

// TestCoverageUsesLatestUniqueShots checks correction, inheritance and batch replacement behavior.
func TestCoverageUsesLatestUniqueShots(t *testing.T) {
	p, jobs := productionFixture()
	jobs[0].Input = json.RawMessage(`{"nodeId":"start","imageJobIds":["old"]}`)
	for i, batch := range []string{"one", "two", "two"} {
		in, _ := json.Marshal(d.GenerationInput{NodeID: "start", ShotID: "a", BatchID: batch})
		jobs = append(jobs, d.Job{ID: []string{"old", "draft", "final"}[i], Status: d.Succeeded, Kind: d.Image, Input: in, InputRevisionID: "rev", CreatedAt: time.Unix(int64(i), 0), Outdated: i < 2})
	}
	svc := New(testProjects{p}, testJobs{jobs}, nil, nil)
	r, err := svc.ProductionStatus(context.Background(), "owner", "demo", "rev")
	n := r.Nodes["start"]
	if err != nil || n == nil || n.BatchID != "two" || n.Shots != 1 || n.ReviewShots != 0 || !n.Outdated || r.PlayURL != "" {
		t.Fatalf("%+v %v", n, err)
	}
}

// TestEditedCoverage distinguishes an intentional cut from a replaced source.
func TestEditedCoverage(t *testing.T) {
	p, jobs := productionFixture()
	jobs[0].Input = json.RawMessage(`{"nodeId":"start","imageJobIds":["kept","kept"],"audio":{"edit":{"tracks":[]}}}`)
	for _, id := range []string{"kept", "cut"} {
		in, _ := json.Marshal(d.GenerationInput{NodeID: "start", ShotID: id, BatchID: "batch"})
		jobs = append(jobs, d.Job{ID: id, Status: d.Succeeded, Kind: d.Image, Input: in, InputRevisionID: "rev"})
	}
	svc := New(testProjects{p}, testJobs{jobs}, nil, nil)
	r, err := svc.ProductionStatus(context.Background(), "owner", "demo", "rev")
	if err != nil || r.PlayURL == "" {
		t.Fatalf("manual cut: %+v %v", r, err)
	}
	for i := range jobs {
		if jobs[i].ID == "kept" {
			jobs[i].ID = "replacement"
		}
	}
	r, err = svc.ProductionStatus(context.Background(), "owner", "demo", "rev")
	if err != nil || !r.Nodes["start"].Outdated || r.PlayURL != "" {
		t.Fatalf("replaced source: %+v %v", r, err)
	}
}

type savedPlans []creative.Deliverable

// List supplies a newest-first ordered document fixture.
func (plans savedPlans) List(context.Context, string, string) ([]creative.Deliverable, error) {
	return plans, nil
}

// TestAfterwordUsesOnlyCurrentPlan prevents old story details and internal planning notes reaching the player.
func TestAfterwordUsesOnlyCurrentPlan(t *testing.T) {
	p, jobs := productionFixture()
	doc := creative.Deliverable{Kind: "story-planning", RevisionID: "rev", Content: json.RawMessage(`{"private":"secret-draft","afterword":{"title":"解读","choices":{"x":"</script><b>剧情</b>"}}}`)}
	old := doc
	old.Outdated = true
	old.Content = json.RawMessage(`{"afterword":{"title":"old-plan"}}`)
	files := &testFiles{}
	cut := creative.Deliverable{Kind: "screenplay", RevisionID: "rev", Content: json.RawMessage(`{"transcripts":{"east":{"videoJobId":"east","lines":["定剪对白"]},"west":{"videoJobId":"old","lines":["过期对白"]}}}`)}
	svc := New(testProjects{p}, testJobs{jobs}, testArtifacts{}, files).WithPlans(savedPlans{old, doc, cut})
	ctx := context.Background()
	stream, err := svc.Stream(ctx, "owner", "demo", "rev")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Create(ctx, "owner", "demo", "rev"); err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{string(stream), string(files.data)} {
		if !strings.Contains(data, "定剪对白") || strings.Contains(data, "过期对白") {
			t.Fatal("transcript did not match selected video")
		}
		if strings.Contains(data, "old-plan") || strings.Contains(data, "secret-draft") || strings.Contains(data, "</script><b>") || !strings.Contains(data, "解读") {
			t.Fatal("wrong afterword payload")
		}
	}
}
