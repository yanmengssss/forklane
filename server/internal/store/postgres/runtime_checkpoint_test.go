package postgres

import (
	"encoding/json"
	"errors"
	"testing"

	d "server-greate/internal/domain/runtime"
	ws "server-greate/internal/service/workspace"
)

// TestRuntimeCheckpointRestore verifies the saved project, visible transcript, worker fencing, and replay behavior.
func TestRuntimeCheckpointRestore(t *testing.T) {
	ctx, repo, svc, projects, owner, original := runtimeFixture(t)
	conversation, err := svc.CreateConversation(ctx, owner, original.ID)
	if err != nil {
		t.Fatal(err)
	}
	first, err := svc.Send(ctx, owner, original.ID, conversation.ID, "first", d.SendInput{Content: "第一条"})
	if err != nil {
		t.Fatal(err)
	}
	if !first.Message.Restorable {
		t.Fatal("new message did not expose its checkpoint")
	}
	claimed, err := repo.Claim(ctx)
	if err != nil || claimed.ID != first.RunID {
		t.Fatalf("first run was not leased: %+v %v", claimed, err)
	}
	changedTitle := "Changed after checkpoint"
	changed, err := projects.Change(ctx, owner, original.ID, "edit-after", ws.ChangeInput{BaseRevisionID: original.RevisionID, Title: &changedTitle})
	if err != nil {
		t.Fatal(err)
	}
	_, err = projects.Layout(ctx, owner, original.ID, "layout-after", ws.LayoutInput{BaseLayoutVersion: changed.LayoutVersion, Positions: json.RawMessage(`{"start":{"x":42,"y":17}}`)})
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Send(ctx, owner, original.ID, conversation.ID, "second", d.SendInput{Content: "第二条"})
	if err != nil {
		t.Fatal(err)
	}
	queued, err := svc.Job(ctx, owner, original.ID, second.RunID)
	if err != nil {
		t.Fatal(err)
	}
	reserved, err := repo.ReserveDispatch(ctx, queued)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.RestoreCheckpoint(ctx, "other-owner", original.ID, conversation.ID, first.Message.ID, "unauthorized"); err == nil {
		t.Fatal("another owner restored the project")
	}
	restored, err := svc.RestoreCheckpoint(ctx, owner, original.ID, conversation.ID, first.Message.ID, "restore-first")
	if err != nil {
		t.Fatal(err)
	}
	if restored.RevisionID == original.RevisionID || restored.Title != original.Title || string(restored.Story) != string(original.Story) || string(restored.Positions) != string(original.Positions) || restored.LayoutVersion <= original.LayoutVersion {
		t.Fatalf("checkpoint did not restore project: %+v", restored)
	}
	visible, err := svc.Messages(ctx, owner, original.ID, conversation.ID)
	if err != nil || len(visible) != 0 {
		t.Fatalf("later transcript still visible: %+v %v", visible, err)
	}
	jobs, err := svc.Jobs(ctx, owner, original.ID)
	if err != nil || len(jobs) != 0 {
		t.Fatalf("later jobs still visible: %+v %v", jobs, err)
	}
	for _, id := range []string{first.RunID, second.RunID} {
		var status string
		if err := repo.pool.QueryRow(ctx, `SELECT status FROM fl_jobs WHERE id=$1`, id).Scan(&status); err != nil || status != d.Cancelled {
			t.Fatalf("run %s was not cancelled: %s %v", id, status, err)
		}
	}
	if err = repo.Complete(ctx, claimed, json.RawMessage(`{}`), "late reply", nil); !errors.Is(err, d.ErrLease) {
		t.Fatalf("old worker published after restore: %v", err)
	}
	var releasedEpoch int64
	if err = repo.pool.QueryRow(ctx, `SELECT epoch FROM fl_job_slot_releases WHERE job_id=$1`, second.RunID).Scan(&releasedEpoch); err != nil || releasedEpoch != reserved.Epoch {
		t.Fatalf("dispatch reservation was not released: %d %v", releasedEpoch, err)
	}
	again, err := svc.RestoreCheckpoint(ctx, owner, original.ID, conversation.ID, first.Message.ID, "restore-first")
	if err != nil || again.RevisionID != restored.RevisionID {
		t.Fatalf("restore replay created another revision: %+v %v", again, err)
	}
	if _, err = svc.Send(ctx, owner, original.ID, conversation.ID, "first", d.SendInput{Content: "第一条"}); err == nil {
		t.Fatal("hidden request key replayed into the new branch")
	}
	newTurn, err := svc.Send(ctx, owner, original.ID, conversation.ID, "third", d.SendInput{Content: "新的分支"})
	if err != nil {
		t.Fatal(err)
	}
	job, err := svc.Job(ctx, owner, original.ID, newTurn.RunID)
	if err != nil {
		t.Fatal(err)
	}
	history, err := repo.ChatHistory(ctx, job)
	if err != nil || len(history) != 0 {
		t.Fatalf("restored turn leaked into new branch: %+v %v", history, err)
	}
}

// TestRuntimeCheckpointKeepsEarlierTurns verifies a restored branch retains completed earlier chat context.
func TestRuntimeCheckpointKeepsEarlierTurns(t *testing.T) {
	ctx, repo, svc, _, owner, project := runtimeFixture(t)
	conversation, err := svc.CreateConversation(ctx, owner, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	worker := routedTestWorker(repo, testModel{}, "creative-partner")
	first, err := svc.Send(ctx, owner, project.ID, conversation.ID, "first-completed", d.SendInput{Content: "保留这条"})
	if err != nil {
		t.Fatal(err)
	}
	if worked, err := worker.RunOnce(ctx); err != nil || !worked {
		t.Fatalf("first completion: %v", err)
	}
	second, err := svc.Send(ctx, owner, project.ID, conversation.ID, "second-completed", d.SendInput{Content: "回退这条"})
	if err != nil {
		t.Fatal(err)
	}
	if worked, err := worker.RunOnce(ctx); err != nil || !worked {
		t.Fatalf("second completion: %v", err)
	}
	if _, err = svc.RestoreCheckpoint(ctx, owner, project.ID, conversation.ID, second.Message.ID, "restore-second"); err != nil {
		t.Fatal(err)
	}
	visible, err := svc.Messages(ctx, owner, project.ID, conversation.ID)
	if err != nil || len(visible) != 2 || visible[0].ID != first.Message.ID || visible[1].Role != "assistant" {
		t.Fatalf("earlier turn was not retained: %+v %v", visible, err)
	}
	if visible[0].RunID == second.RunID {
		t.Fatal("removed turn leaked into visible transcript")
	}
	newTurn, err := svc.Send(ctx, owner, project.ID, conversation.ID, "new-branch", d.SendInput{Content: "继续"})
	if err != nil {
		t.Fatal(err)
	}
	job, err := svc.Job(ctx, owner, project.ID, newTurn.RunID)
	if err != nil {
		t.Fatal(err)
	}
	history, err := repo.ChatHistory(ctx, job)
	if err != nil || len(history) != 2 || history[0].ID != first.Message.ID || history[1].Role != "assistant" {
		t.Fatalf("new branch history is incorrect: %+v %v", history, err)
	}
}
