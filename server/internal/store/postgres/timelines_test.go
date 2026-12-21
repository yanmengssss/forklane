package postgres

import (
	d "server-greate/internal/domain/runtime"
	"testing"
)

// TestTimelineCAS checks version isolation and protects editing sessions from stale or foreign writes.
func TestTimelineCAS(t *testing.T) {
	ctx, repo, svc, _, owner, p := runtimeFixture(t)
	image, err := svc.Generate(ctx, owner, p.ID, "test-timeline", d.GenerationInput{Mode: d.Image, Prompt: "test"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = repo.pool.Exec(ctx, `UPDATE fl_jobs SET status='succeeded',input='{"nodeId":"start","shotId":"a"}'::jsonb WHERE id=$1`, image.ID)
	if err != nil {
		t.Fatal(err)
	}
	edit := d.Timeline{Frames: []d.VideoFrame{{ImageJobID: image.ID, ClipID: "first", ShotID: "a", DurationSeconds: 1, DurationMs: 1250}}, Audio: d.VideoAudio{Edit: &d.VideoEdit{Tracks: []d.TrackClip{{ID: "line", Kind: "subtitle", Text: "test", DurationMs: 800}}}}}
	save := func() (d.Timeline, error) { return svc.Timeline(ctx, owner, p.ID, p.RevisionID, "start", &edit) }
	saved, err := save()
	if err != nil || saved.Version != 1 {
		t.Fatalf("first save: %v %v", saved, err)
	}
	if _, err = save(); err == nil {
		t.Fatal("stale update")
	}
	if _, err = svc.Timeline(ctx, "foreign", p.ID, p.RevisionID, "start", nil); err == nil {
		t.Fatal("foreign read")
	}
	restored, err := svc.Timeline(ctx, owner, p.ID, p.RevisionID, "start", nil)
	if err != nil || restored.Frames[0].DurationMs != 1250 || restored.Audio.Edit.Tracks[0].Text != "test" {
		t.Fatalf("restore %v %v", restored, err)
	}
	edit.Version = 1
	edit.Audio.Edit.Tracks[0].StartMs = 900
	if _, err = save(); err == nil {
		t.Fatal("out of bounds clip")
	}
	edit.Audio.Edit.Tracks[0].StartMs = 250
	saved, err = save()
	if err != nil || saved.Version != 2 {
		t.Fatalf("second save %v %v", saved, err)
	}
}
