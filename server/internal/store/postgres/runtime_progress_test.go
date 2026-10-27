package postgres

import (
	"errors"
	"testing"

	d "server-greate/internal/domain/runtime"
)

// TestJobProgressSurvivesCancellation verifies parent milestones remain visible after fencing the worker.
func TestJobProgressSurvivesCancellation(t *testing.T) {
	ctx, repo, svc, _, owner, project := runtimeFixture(t)
	conversation, err := svc.CreateConversation(ctx, owner, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	sent, err := svc.Send(ctx, owner, project.ID, conversation.ID, "progress-test", d.SendInput{Content: "生成全作品分镜"})
	if err != nil {
		t.Fatal(err)
	}
	job, err := repo.Claim(ctx)
	if err != nil || job.ID != sent.RunID {
		t.Fatalf("claim: %+v %v", job, err)
	}
	if err = repo.AppendProgress(ctx, job, "node_started", "正在设计《起点》的分镜"); err != nil {
		t.Fatal(err)
	}
	progress, err := svc.Progress(ctx, owner, project.ID, job.ID)
	if err != nil || len(progress.Items) != 1 || progress.Items[0].Label != "正在设计《起点》的分镜" {
		t.Fatalf("running progress: %+v %v", progress, err)
	}
	if _, err = svc.Cancel(ctx, owner, project.ID, job.ID); err != nil {
		t.Fatal(err)
	}
	progress, err = svc.Progress(ctx, owner, project.ID, job.ID)
	if err != nil || progress.Status != d.Cancelled || len(progress.Items) != 2 || progress.Items[0].Label != "正在设计《起点》的分镜" || progress.Items[1].Label != "任务已停止" {
		t.Fatalf("cancelled progress: %+v %v", progress, err)
	}
	if err = repo.AppendProgress(ctx, job, "node_completed", "stale"); !errors.Is(err, d.ErrLease) {
		t.Fatalf("stale milestone accepted: %v", err)
	}
}
