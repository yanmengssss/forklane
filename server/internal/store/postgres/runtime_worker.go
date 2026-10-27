package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"os"
	"server-greate/internal/domain"
	d "server-greate/internal/domain/runtime"
	workspace "server-greate/internal/domain/workspace"
)

// Claim fences a queued or expired job before releasing its row lock.
func (r *Runtime) Claim(ctx context.Context) (d.Job, error) {
	tx, e := r.pool.Begin(ctx)
	if e != nil {
		return d.Job{}, e
	}
	defer tx.Rollback(ctx)
	j, e := scanJob(tx.QueryRow(ctx, `UPDATE fl_jobs SET status='running',epoch=epoch+1,attempts=attempts+1,lease_until=now()+interval '30 seconds',updated_at=now() WHERE id=(SELECT j.id FROM fl_jobs j JOIN projects p ON p.id=j.project_id WHERE p.deleted_at IS NULL AND (j.status='queued' OR (j.status='running' AND j.kind<>'image' AND j.lease_until<now())) ORDER BY j.created_at FOR UPDATE OF j SKIP LOCKED LIMIT 1) RETURNING `+jobColumns))
	if e != nil {
		return j, e
	}
	if e = recordRuntimeEvent(ctx, tx, j); e != nil {
		return j, e
	}
	return j, tx.Commit(ctx)
}

// Renew extends only a live job lease on an undeleted project.
func (r *Runtime) Renew(ctx context.Context, j d.Job) error {
	tag, e := r.pool.Exec(ctx, `UPDATE fl_jobs SET lease_until=now()+interval '30 seconds' WHERE id=$1 AND epoch=$2 AND status='running' AND lease_until>now() AND EXISTS(SELECT 1 FROM projects p WHERE p.id=fl_jobs.project_id AND p.deleted_at IS NULL)`, j.ID, j.Epoch)
	if e == nil && tag.RowsAffected() != 1 {
		return d.ErrLease
	}
	return e
}

// Complete commits the result and assistant message under the same live lease.
func (r *Runtime) Complete(ctx context.Context, j d.Job, result json.RawMessage, content string, runErr error) error {
	tx, e := r.pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "checkpoint:"+j.ProjectID); e != nil {
		return e
	}
	var generated struct {
		Story              json.RawMessage `json:"story"`
		ConversationMemory json.RawMessage `json:"conversationMemory"`
	}
	if runErr == nil && j.Kind == d.Chat && len(result) > 0 {
		if e = json.Unmarshal(result, &generated); e != nil {
			return e
		}
		if len(generated.ConversationMemory) > 0 {
			var public map[string]json.RawMessage
			if e = json.Unmarshal(result, &public); e != nil {
				return e
			}
			delete(public, "conversationMemory")
			result, e = json.Marshal(public)
			if e != nil {
				return e
			}
		}
	}
	status, errText := d.Succeeded, ""
	if runErr != nil {
		status = d.Failed
		errText = "任务执行失败，请重试"
		var domainErr *d.Error
		if errors.As(runErr, &domainErr) && (domainErr.Reason == "route_unavailable" || domainErr.Reason == "image_provider_unavailable") {
			errText = domainErr.Message
		}
	}
	if result == nil {
		result = json.RawMessage(`{}`)
	}
	j, e = scanJob(tx.QueryRow(ctx, `UPDATE fl_jobs SET status=$3,result=$4,error=$5,lease_until=NULL,updated_at=now() WHERE id=$1 AND epoch=$2 AND status='running' AND lease_until>now() AND EXISTS(SELECT 1 FROM projects p WHERE p.id=fl_jobs.project_id AND p.deleted_at IS NULL) RETURNING `+jobColumns, j.ID, j.Epoch, status, result, errText))
	if errors.Is(e, d.ErrNotFound) {
		return d.ErrLease
	}
	if e != nil {
		return e
	}
	if runErr == nil && len(generated.Story) > 0 && string(generated.Story) != "null" {
		applied, lockErr := lockProject(ctx, tx, j.Owner, j.ProjectID)
		if lockErr != nil {
			return lockErr
		}
		if applied.RevisionID != j.InputRevisionID {
			runErr = d.Fail("revision_conflict", "作品版本已变化，请重新发送生成请求")
			j.Status = d.Failed
			j.Error = "作品版本已变化，请重新发送生成请求"
			if _, e = tx.Exec(ctx, `UPDATE fl_jobs SET status='failed',error=$2 WHERE id=$1`, j.ID, j.Error); e != nil {
				return e
			}
		} else {
			applied.Story = generated.Story
			applied.RevisionID = workspace.ID()
			if e = recordRevision(ctx, tx, applied, j.InputRevisionID); e != nil {
				return e
			}
			if _, e = tx.Exec(ctx, `UPDATE projects SET head_revision_id=$2 WHERE id=$1`, applied.ID, applied.RevisionID); e != nil {
				return e
			}
			if e = emitEvent(ctx, tx, applied.ID, "project.changed"); e != nil {
				return e
			}
			var payload map[string]json.RawMessage
			if e = json.Unmarshal(result, &payload); e != nil {
				return e
			}
			delete(payload, "story")
			payload["appliedRevisionId"], _ = json.Marshal(applied.RevisionID)
			result, e = json.Marshal(payload)
			if e != nil {
				return e
			}
			if _, e = tx.Exec(ctx, `UPDATE fl_jobs SET result=$2 WHERE id=$1`, j.ID, result); e != nil {
				return e
			}
		}
	}
	if runErr == nil && j.Kind == d.Chat {
		if len(generated.ConversationMemory) > 0 {
			var memory d.ConversationMemory
			if e = json.Unmarshal(generated.ConversationMemory, &memory); e != nil {
				return e
			}
			if _, e = tx.Exec(ctx, `INSERT INTO fl_conversation_memory(job_id,conversation_id,project_id,owner_id,covered_through,document) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(job_id) DO NOTHING`, j.ID, j.ConversationID, j.ProjectID, j.Owner, memory.CoveredThrough, generated.ConversationMemory); e != nil {
				return e
			}
		}
		_, e = tx.Exec(ctx, `INSERT INTO fl_messages(id,conversation_id,role,content,context,run_id) VALUES($1,$2,'assistant',$3,'{}',$4) ON CONFLICT(run_id,role) DO NOTHING`, j.ID+"-reply", j.ConversationID, content, j.ID)
		if e != nil {
			return e
		}
	}
	if e = recordRuntimeEvent(ctx, tx, j); e != nil {
		return e
	}
	return tx.Commit(ctx)
}

// AgentStore binds the upstream snapshot store to the worker context and fencing token.
type AgentStore struct {
	repo *Runtime
	ctx  context.Context
	job  d.Job
}

// AgentStore binds durable Agent snapshots to one leased execution.
func (r *Runtime) AgentStore(ctx context.Context, j d.Job) *AgentStore { return &AgentStore{r, ctx, j} }

// Save persists an Agent snapshot only while the job fencing token remains valid.
func (s *AgentStore) Save(t domain.Task) error {
	raw, e := json.Marshal(t)
	if e != nil {
		return e
	}
	tag, e := s.repo.pool.Exec(s.ctx, `INSERT INTO fl_agent_snapshots(id,document) SELECT $1,$2 WHERE EXISTS(SELECT 1 FROM fl_jobs WHERE id=$3 AND epoch=$4 AND status='running' AND lease_until>now()) ON CONFLICT(id) DO UPDATE SET document=excluded.document`, t.ID, raw, s.job.ID, s.job.Epoch)
	if e == nil && tag.RowsAffected() != 1 {
		return d.ErrLease
	}
	return e
}

// Load loads a durable Agent snapshot by its task identifier.
func (s *AgentStore) Load(id string) (domain.Task, error) {
	var t domain.Task
	var raw []byte
	e := s.repo.pool.QueryRow(s.ctx, `SELECT document FROM fl_agent_snapshots WHERE id=$1`, id).Scan(&raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return t, os.ErrNotExist
	}
	if e != nil {
		return t, e
	}
	e = json.Unmarshal(raw, &t)
	return t, e
}

// List returns an empty list because the lease-scoped adapter supports direct task lookup only.
func (s *AgentStore) List() ([]domain.Task, error) { return []domain.Task{}, nil }

// RevisionStory loads the immutable story document referenced by the job.
func (r *Runtime) RevisionStory(ctx context.Context, j d.Job) (json.RawMessage, error) {
	var raw json.RawMessage
	e := r.pool.QueryRow(ctx, `SELECT story_document FROM project_revisions WHERE id=$1 AND project_id=$2`, j.InputRevisionID, j.ProjectID).Scan(&raw)
	return raw, runtimeError(e)
}

// RevisionStyle reads the immutable style recorded with the job's input revision.
func (r *Runtime) RevisionStyle(ctx context.Context, j d.Job) (string, error) {
	var style string
	e := r.pool.QueryRow(ctx, `SELECT COALESCE(r.metadata->>'style','') FROM project_revisions r JOIN projects p ON p.id=r.project_id WHERE r.id=$1 AND r.project_id=$2 AND p.owner_id=$3 AND p.deleted_at IS NULL`, j.InputRevisionID, j.ProjectID, j.Owner).Scan(&style)
	return style, runtimeError(e)
}
