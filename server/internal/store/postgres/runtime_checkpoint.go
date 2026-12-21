package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	runtime "server-greate/internal/domain/runtime"
	workspace "server-greate/internal/domain/workspace"
)

// RestoreCheckpoint creates a new project revision from a message's pre-run state and retires the later conversation branch.
func (r *Runtime) RestoreCheckpoint(ctx context.Context, owner, projectID, conversationID, messageID, key string) (workspace.Project, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return workspace.Project{}, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "checkpoint:"+projectID); err != nil {
		return workspace.Project{}, err
	}
	scope := "checkpoint-restore:" + conversationID
	hash := sha256.Sum256([]byte(messageID))
	fingerprint := hex.EncodeToString(hash[:])
	var savedHash string
	var saved []byte
	err = tx.QueryRow(ctx, `SELECT request_hash,response FROM idempotency_records WHERE owner_id=$1 AND scope=$2 AND request_key=$3`, owner, scope, key).Scan(&savedHash, &saved)
	if err == nil {
		if savedHash != fingerprint {
			return workspace.Project{}, runtime.Fail("conflict", "幂等键已用于另一条消息")
		}
		var project workspace.Project
		if err = json.Unmarshal(saved, &project); err != nil {
			return project, err
		}
		return project, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return workspace.Project{}, err
	}
	var revision string
	var positions []byte
	var createdAt time.Time
	err = tx.QueryRow(ctx, `SELECT cp.revision_id,cp.positions,m.created_at FROM fl_message_checkpoints cp JOIN fl_messages m ON m.id=cp.message_id JOIN fl_conversations c ON c.id=m.conversation_id WHERE cp.message_id=$1 AND cp.conversation_id=$2 AND cp.project_id=$3 AND c.owner_id=$4 AND m.role='user' AND m.visible FOR UPDATE OF m`, messageID, conversationID, projectID, owner).Scan(&revision, &positions, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return workspace.Project{}, runtime.ErrNotFound
	}
	if err != nil {
		return workspace.Project{}, err
	}
	// Retire queued work before locking the project, matching the worker's job-to-project lock order.
	if _, err = tx.Exec(ctx, `WITH retiring AS (
 SELECT id,status,epoch,owner_id FROM fl_jobs
 WHERE project_id=$1 AND status IN ('queued','dispatching','running') FOR UPDATE
), updated AS (
 UPDATE fl_jobs j SET status='cancelled',epoch=j.epoch+1,lease_until=NULL,updated_at=now()
 FROM retiring r WHERE j.id=r.id
 RETURNING r.id,r.status,r.epoch,r.owner_id
)
INSERT INTO fl_job_slot_releases(job_id,epoch,owner_id)
SELECT id,epoch,owner_id FROM updated WHERE status='dispatching' ON CONFLICT DO NOTHING`, projectID); err != nil {
		return workspace.Project{}, err
	}
	current, err := lockProject(ctx, tx, owner, projectID)
	if err != nil {
		return current, err
	}
	var story, metadata []byte
	err = tx.QueryRow(ctx, `SELECT story_document,metadata FROM project_revisions WHERE id=$1 AND project_id=$2`, revision, projectID).Scan(&story, &metadata)
	if err != nil {
		return workspace.Project{}, runtimeError(err)
	}
	var fields map[string]string
	if err = json.Unmarshal(metadata, &fields); err != nil {
		return workspace.Project{}, err
	}
	restored := current
	restored.RevisionID = workspace.ID()
	restored.Story = story
	restored.Positions = positions
	restored.Title, restored.Theme, restored.Style, restored.Mode = fields["title"], fields["theme"], fields["style"], fields["mode"]
	if err = recordRevision(ctx, tx, restored, current.RevisionID); err != nil {
		return workspace.Project{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE project_revisions SET media_parent_id=$2 WHERE id=$1`, restored.RevisionID, revision); err != nil {
		return workspace.Project{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE projects SET head_revision_id=$2,title=$3,theme=$4,style=$5,mode=$6 WHERE id=$1`, projectID, restored.RevisionID, restored.Title, restored.Theme, restored.Style, restored.Mode); err != nil {
		return workspace.Project{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE canvas_layouts SET positions=$2,layout_version=layout_version+1 WHERE project_id=$1`, projectID, positions); err != nil {
		return workspace.Project{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE fl_messages SET visible=false WHERE conversation_id=$1 AND visible AND (created_at,id)>=($2,$3)`, conversationID, createdAt, messageID); err != nil {
		return workspace.Project{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE fl_jobs j SET visible=false FROM fl_messages m WHERE m.run_id=j.id AND m.conversation_id=$1 AND NOT m.visible`, conversationID); err != nil {
		return workspace.Project{}, err
	}
	if err = emitEvent(ctx, tx, projectID, "project.restored"); err != nil {
		return workspace.Project{}, err
	}
	restored, err = lockProject(ctx, tx, owner, projectID)
	if err != nil {
		return restored, err
	}
	saved, err = json.Marshal(restored)
	if err != nil {
		return restored, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO idempotency_records(owner_id,scope,request_key,request_hash,response) VALUES($1,$2,$3,$4,$5)`, owner, scope, key, fingerprint, saved); err != nil {
		return restored, err
	}
	return restored, tx.Commit(ctx)
}
