package postgres

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	d "server-greate/internal/domain/runtime"
	"server-greate/internal/service/runtime"
)

// TestRoleDeliverablesUsesOwnedRevision checks the database handoff excludes stale and foreign artifacts.
func TestRoleDeliverablesUsesOwnedRevision(t *testing.T) {
	ctx, repo, _, _, owner, project := runtimeFixture(t)
	now := time.Now().UTC()
	rows := []struct {
		owner, revision, role, marker string
		created                       time.Time
	}{
		{owner, project.RevisionID, "screenplay", "first", now.Add(-3 * time.Minute)},
		{owner, project.RevisionID, "screenplay", "latest", now.Add(-2 * time.Minute)},
		{owner, "old-revision", "art-direction", "stale", now.Add(-time.Minute)},
		{"another-owner", project.RevisionID, "story-planning", "foreign", now.Add(-time.Minute)},
	}
	for _, row := range rows {
		result, _ := json.Marshal(map[string]any{"roleSkill": row.role, "deliverable": map[string]any{"sourceRevisionId": row.revision, "marker": row.marker}})
		_, err := repo.pool.Exec(ctx, `INSERT INTO fl_jobs(id,project_id,owner_id,input_revision_id,kind,status,input,result,created_at,updated_at)
 VALUES($1,$2,$3,$4,'chat','succeeded','{}',$5,$6,$6)`, runtime.ID(), project.ID, row.owner, row.revision, result, row.created)
		if err != nil {
			t.Fatal(err)
		}
	}
	job := d.Job{ID: runtime.ID(), ProjectID: project.ID, Owner: owner, InputRevisionID: project.RevisionID, CreatedAt: now}
	got, err := repo.RoleDeliverables(ctx, job)
	if err != nil || len(got) != 1 || !json.Valid(got["screenplay"]) || string(got["screenplay"]) == "" {
		t.Fatalf("unexpected handoff set: %s %v", got, err)
	}
	var artifact struct {
		Marker string `json:"marker"`
	}
	if json.Unmarshal(got["screenplay"], &artifact) != nil || artifact.Marker != "latest" {
		t.Fatalf("latest artifact not selected: %s", got["screenplay"])
	}
}

// TestConversationMemoryFollowsVisibleBranch checks that a retired checkpoint branch cannot supply memory.
func TestConversationMemoryFollowsVisibleBranch(t *testing.T) {
	ctx, repo, svc, _, owner, project := runtimeFixture(t)
	conversation, err := svc.CreateConversation(ctx, owner, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	previousID, sourceID := runtime.ID(), runtime.ID()
	created := time.Now().UTC().Add(-time.Minute)
	memory := d.ConversationMemory{CoveredThrough: sourceID, Requirements: []d.MemoryFact{{Text: "保持暖色", SourceMessageID: sourceID, Scope: "project"}}}
	encoded, _ := json.Marshal(memory)
	if _, err = repo.pool.Exec(ctx, `INSERT INTO fl_jobs(id,project_id,owner_id,conversation_id,input_revision_id,kind,status,input,created_at,updated_at) VALUES($1,$2,$3,$4,$5,'chat','succeeded','{}',$6,$6)`, previousID, project.ID, owner, conversation.ID, project.RevisionID, created); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.pool.Exec(ctx, `INSERT INTO fl_messages(id,conversation_id,role,content,run_id,created_at) VALUES($1,$2,'assistant','完成',$3,$4)`, sourceID, conversation.ID, previousID, created); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.pool.Exec(ctx, `INSERT INTO fl_conversation_memory(job_id,conversation_id,project_id,owner_id,covered_through,document) VALUES($1,$2,$3,$4,$5,$6)`, previousID, conversation.ID, project.ID, owner, sourceID, encoded); err != nil {
		t.Fatal(err)
	}
	job := d.Job{ID: runtime.ID(), ConversationID: conversation.ID, ProjectID: project.ID, Owner: owner, CreatedAt: time.Now().UTC()}
	loaded, err := repo.ConversationMemory(ctx, job)
	if err != nil || len(loaded.Requirements) != 1 {
		t.Fatalf("visible memory missing: %+v %v", loaded, err)
	}
	if _, err = repo.pool.Exec(ctx, `UPDATE fl_jobs SET visible=false WHERE id=$1`, previousID); err != nil {
		t.Fatal(err)
	}
	loaded, err = repo.ConversationMemory(ctx, job)
	if err != nil || loaded.CoveredThrough != "" {
		t.Fatalf("retired memory leaked into branch: %+v %v", loaded, err)
	}
}

// TestCompleteKeepsConversationMemoryPrivate checks the success transaction stores memory outside the public job result.
func TestCompleteKeepsConversationMemoryPrivate(t *testing.T) {
	ctx, repo, svc, _, owner, project := runtimeFixture(t)
	conversation, err := svc.CreateConversation(ctx, owner, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	previousID, sourceID, currentID := runtime.ID(), runtime.ID(), runtime.ID()
	created := time.Now().UTC().Add(-time.Minute)
	if _, err = repo.pool.Exec(ctx, `INSERT INTO fl_jobs(id,project_id,owner_id,conversation_id,input_revision_id,kind,status,input,created_at,updated_at) VALUES($1,$2,$3,$4,$5,'chat','succeeded','{}',$6,$6)`, previousID, project.ID, owner, conversation.ID, project.RevisionID, created); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.pool.Exec(ctx, `INSERT INTO fl_messages(id,conversation_id,role,content,run_id,created_at) VALUES($1,$2,'assistant','旧回复',$3,$4)`, sourceID, conversation.ID, previousID, created); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.pool.Exec(ctx, `INSERT INTO fl_jobs(id,project_id,owner_id,conversation_id,input_revision_id,kind,status,input,epoch,lease_until) VALUES($1,$2,$3,$4,$5,'chat','running','{}',1,now()+interval '1 minute')`, currentID, project.ID, owner, conversation.ID, project.RevisionID); err != nil {
		t.Fatal(err)
	}
	memory := d.ConversationMemory{CoveredThrough: sourceID, Requirements: []d.MemoryFact{{Text: "保持暖色", SourceMessageID: sourceID, Scope: "project"}}}
	result, _ := json.Marshal(map[string]any{"reply": "已了解", "conversationMemory": memory})
	job := d.Job{ID: currentID, Epoch: 1, Kind: d.Chat, ConversationID: conversation.ID, ProjectID: project.ID, Owner: owner, InputRevisionID: project.RevisionID}
	if err = repo.Complete(ctx, job, result, "已了解", nil); err != nil {
		t.Fatal(err)
	}
	stored, err := repo.Job(ctx, owner, project.ID, currentID)
	if err != nil || strings.Contains(string(stored.Result), "conversationMemory") {
		t.Fatalf("private memory leaked into job result: %s %v", stored.Result, err)
	}
	loaded, err := repo.ConversationMemory(ctx, d.Job{ID: runtime.ID(), ConversationID: conversation.ID, ProjectID: project.ID, Owner: owner, CreatedAt: time.Now().UTC().Add(time.Minute)})
	if err != nil || loaded.CoveredThrough != sourceID {
		t.Fatalf("memory not committed with reply: %+v %v", loaded, err)
	}
}
