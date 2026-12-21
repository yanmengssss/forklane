package postgres

import (
	"context"
	"encoding/json"
	"os"
	"server-greate/internal/testoss"
	"testing"

	generated "server-greate/internal/adapters/media"
	"server-greate/internal/agent"
	d "server-greate/internal/domain/runtime"
	"server-greate/internal/pipeline"
	"server-greate/internal/service/artifact"
)

type fixtureImageGenerator struct{}

// Simulated identifies fixture images so video provenance can be verified.
func (fixtureImageGenerator) Simulated() bool { return true }

// Generate returns image bytes without contacting a paid provider.
func (fixtureImageGenerator) Generate(context.Context, string, string) ([]byte, error) {
	return []byte("fixture-image"), nil
}

type fixtureVideoRenderer struct{}

// Render writes a fixture file so the test checks task and artifact plumbing.
func (fixtureVideoRenderer) RenderFrames(_ context.Context, sources []string, _ []int, _ []string, output string) error {
	if len(sources) != 1 {
		return os.ErrInvalid
	}
	if _, err := os.Stat(sources[0]); err != nil {
		return err
	}
	return os.WriteFile(output, []byte("fixture-video"), 0600)
}

// TestMediaJobsThroughDispatch verifies image then video tasks use the same durable queue and owned files.
func TestMediaJobsThroughDispatch(t *testing.T) {
	ctx, repo, svc, _, owner, project := runtimeFixture(t)
	files, err := generated.NewFiles(testoss.New(t).Client(), "bucket")
	if err != nil {
		t.Fatal(err)
	}
	worker := pipeline.New(repo, func(ctx context.Context, job d.Job) agent.Store { return repo.AgentStore(ctx, job) }, testModel{})
	worker.SetMedia(pipeline.MediaWork{Images: fixtureImageGenerator{}, Videos: fixtureVideoRenderer{}, Files: files, Jobs: repo})
	slots, publisher := &fakeSlots{}, &fakePublisher{}
	worker.SetExecutionSlots(slots)
	dispatcher := pipeline.NewDispatcher(repo, slots, publisher)
	image, err := svc.Generate(ctx, owner, project.ID, "image-1", d.GenerationInput{Mode: d.Image, Prompt: "forest"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Generate(ctx, owner, project.ID, "early-video", d.GenerationInput{Mode: d.Video, ImageJobIDs: []string{image.ID}, SecondsPerImage: 2}); err == nil {
		t.Fatal("unfinished image accepted as video source")
	}
	if err = dispatcher.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if len(publisher.notices) != 1 {
		t.Fatalf("image dispatches=%d", len(publisher.notices))
	}
	if err = worker.RunDispatched(ctx, image.ID, publisher.notices[0].Epoch); err != nil {
		t.Fatal(err)
	}
	finishedImage, err := svc.Job(ctx, owner, project.ID, image.ID)
	if err != nil || finishedImage.Status != d.Succeeded {
		t.Fatalf("image: %+v %v", finishedImage, err)
	}
	if _, err = svc.Job(ctx, "intruder", project.ID, image.ID); err == nil {
		t.Fatal("image job leaked across users")
	}
	video, err := svc.Generate(ctx, owner, project.ID, "video-1", d.GenerationInput{Mode: d.Video, ImageJobIDs: []string{image.ID}, SecondsPerImage: 2})
	if err != nil {
		t.Fatal(err)
	}
	if err = dispatcher.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if len(publisher.notices) != 2 {
		t.Fatalf("video dispatches=%d", len(publisher.notices))
	}
	if err = worker.RunDispatched(ctx, video.ID, publisher.notices[1].Epoch); err != nil {
		t.Fatal(err)
	}
	finishedVideo, err := svc.Job(ctx, owner, project.ID, video.ID)
	if err != nil || finishedVideo.Status != d.Succeeded {
		t.Fatalf("video: %+v %v", finishedVideo, err)
	}
	var result struct {
		FileURL             string `json:"fileUrl"`
		Simulated           bool   `json:"simulated"`
		UsesSimulatedImages bool   `json:"usesSimulatedImages"`
	}
	if err = json.Unmarshal(finishedVideo.Result, &result); err != nil || result.FileURL == "" || result.Simulated || !result.UsesSimulatedImages {
		t.Fatalf("video result: %s %v", finishedVideo.Result, err)
	}
	file, mediaType, err := artifact.New(files).Open(ctx, finishedVideo)
	if err != nil || mediaType != "video/mp4" {
		t.Fatalf("video artifact: %s %v", mediaType, err)
	}
	file.Close()
}
