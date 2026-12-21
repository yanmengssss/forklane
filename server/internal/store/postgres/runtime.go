package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	d "server-greate/internal/domain/runtime"
)

type Runtime struct{ pool *pgxpool.Pool }

// NewRuntime assembles the PostgreSQL runtime repository.
func NewRuntime(pool *pgxpool.Pool) *Runtime { return &Runtime{pool} }

// CreateConversation persists a conversation belonging to an authorized project.
func (r *Runtime) CreateConversation(ctx context.Context, c d.Conversation) error {
	_, e := r.pool.Exec(ctx, `INSERT INTO fl_conversations(id,project_id,owner_id,created_at) VALUES($1,$2,$3,$4)`, c.ID, c.ProjectID, c.Owner, c.CreatedAt)
	return e
}

// Conversation loads a conversation constrained by owner and project.
func (r *Runtime) Conversation(ctx context.Context, owner, pid, id string) (d.Conversation, error) {
	var c d.Conversation
	e := r.pool.QueryRow(ctx, `SELECT id,project_id,owner_id,created_at FROM fl_conversations WHERE id=$1 AND project_id=$2 AND owner_id=$3`, id, pid, owner).Scan(&c.ID, &c.ProjectID, &c.Owner, &c.CreatedAt)
	return c, runtimeError(e)
}

// runtimeError maps a missing database row to the runtime not-found error.
func runtimeError(e error) error {
	if errors.Is(e, pgx.ErrNoRows) {
		return d.ErrNotFound
	}
	return e
}

const jobColumns = `id,project_id,owner_id,COALESCE(conversation_id,''),input_revision_id,kind,status,input,result,error,epoch,attempts,created_at,updated_at`

// scanJob decodes a persisted job row.
func scanJob(row pgx.Row) (d.Job, error) {
	var j d.Job
	e := row.Scan(&j.ID, &j.ProjectID, &j.Owner, &j.ConversationID, &j.InputRevisionID, &j.Kind, &j.Status, &j.Input, &j.Result, &j.Error, &j.Epoch, &j.Attempts, &j.CreatedAt, &j.UpdatedAt)
	return j, runtimeError(e)
}

// Job loads one job scoped to the owner and project.
func (r *Runtime) Job(ctx context.Context, owner, pid, id string) (d.Job, error) {
	return scanJob(r.pool.QueryRow(ctx, `SELECT `+jobColumns+` FROM fl_jobs WHERE id=$1 AND project_id=$2 AND owner_id=$3`, id, pid, owner))
}

// Jobs lists the authorized project jobs.
func (r *Runtime) Jobs(ctx context.Context, owner, pid string) ([]d.Job, error) {
	rows, e := r.pool.Query(ctx, `SELECT `+jobColumns+` FROM fl_jobs WHERE project_id=$1 AND owner_id=$2 AND visible ORDER BY created_at DESC LIMIT 1000`, pid, owner)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []d.Job{}
	for rows.Next() {
		j, e := scanJob(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// Messages loads the conversation transcript in creation order.
func (r *Runtime) Messages(ctx context.Context, cid string) ([]d.Message, error) {
	rows, e := r.pool.Query(ctx, `SELECT m.id,m.conversation_id,m.role,m.content,m.context,m.run_id,m.created_at,EXISTS(SELECT 1 FROM fl_message_checkpoints cp WHERE cp.message_id=m.id) FROM fl_messages m WHERE m.conversation_id=$1 AND m.visible ORDER BY m.created_at,m.id`, cid)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []d.Message{}
	for rows.Next() {
		var m d.Message
		if e = rows.Scan(&m.ID, &m.ConversationID, &m.Role, &m.Content, &m.Context, &m.RunID, &m.CreatedAt, &m.Restorable); e != nil {
			return nil, e
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Enqueue atomically persists the job, user message, idempotency record and events.
func (r *Runtime) Enqueue(ctx context.Context, j d.Job, key string, m *d.Message) (d.Job, error) {
	if len(key) > 128 {
		return d.Job{}, d.Fail("invalid", "幂等键过长")
	}
	tx, e := r.pool.Begin(ctx)
	if e != nil {
		return d.Job{}, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "checkpoint:"+j.ProjectID); e != nil {
		return d.Job{}, e
	}
	request := j.Request
	if len(request) == 0 {
		request = j.Input
	}
	hash := sha256.Sum256([]byte(j.Kind + "\x00" + j.ConversationID + "\x00" + string(request)))
	fingerprint := hex.EncodeToString(hash[:])
	if key != "" {
		if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, j.Owner+":"+j.ProjectID+":"+key); e != nil {
			return d.Job{}, e
		}
		var oldID, oldHash string
		e = tx.QueryRow(ctx, `SELECT job_id,fingerprint FROM fl_job_keys WHERE owner_id=$1 AND project_id=$2 AND key=$3`, j.Owner, j.ProjectID, key).Scan(&oldID, &oldHash)
		if e == nil {
			if oldHash != fingerprint {
				return d.Job{}, d.Fail("conflict", "幂等键已用于不同请求")
			}
			return scanJob(tx.QueryRow(ctx, `SELECT `+jobColumns+` FROM fl_jobs WHERE id=$1`, oldID))
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return d.Job{}, e
		}
	}
	// Media submission validates the head again while holding the transaction lock.
	if m == nil {
		project, err := lockProject(ctx, tx, j.Owner, j.ProjectID)
		if err != nil {
			return d.Job{}, err
		}
		if project.RevisionID != j.InputRevisionID {
			return d.Job{}, d.Fail("conflict", "作品版本已变化，请重新提交")
		}
	}
	_, e = tx.Exec(ctx, `INSERT INTO fl_jobs(id,project_id,owner_id,conversation_id,input_revision_id,kind,status,input,created_at,updated_at) VALUES($1,$2,$3,NULLIF($4,''),$5,$6,$7,$8,$9,$9)`, j.ID, j.ProjectID, j.Owner, j.ConversationID, j.InputRevisionID, j.Kind, j.Status, j.Input, j.CreatedAt)
	if e != nil {
		return d.Job{}, e
	}
	if j.Kind == d.Image {
		var input d.GenerationInput
		if e = json.Unmarshal(j.Input, &input); e != nil {
			return d.Job{}, e
		}
		if input.AssetKind != "" {
			_, e = tx.Exec(ctx, `INSERT INTO fl_art_asset_images(image_job_id,project_id,revision_id,asset_id,kind,name,prompt,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, j.ID, j.ProjectID, j.InputRevisionID, input.AssetID, input.AssetKind, input.AssetName, input.Prompt, j.CreatedAt)
			if e != nil {
				return d.Job{}, e
			}
		}
	}
	if m != nil {
		var revision string
		var positions []byte
		var layoutVersion int64
		e = tx.QueryRow(ctx, `SELECT p.head_revision_id,l.positions,l.layout_version FROM projects p JOIN canvas_layouts l ON l.project_id=p.id WHERE p.id=$1 AND p.owner_id=$2 AND p.deleted_at IS NULL FOR UPDATE OF p`, j.ProjectID, j.Owner).Scan(&revision, &positions, &layoutVersion)
		if e != nil {
			return d.Job{}, runtimeError(e)
		}
		if revision != j.InputRevisionID {
			return d.Job{}, d.Fail("conflict", "作品版本已变化，请刷新后重试")
		}
		_, e = tx.Exec(ctx, `INSERT INTO fl_messages(id,conversation_id,role,content,context,run_id,created_at) VALUES($1,$2,$3,$4,$5,$6,$7)`, m.ID, m.ConversationID, m.Role, m.Content, m.Context, m.RunID, m.CreatedAt)
		if e != nil {
			return d.Job{}, e
		}
		_, e = tx.Exec(ctx, `INSERT INTO fl_message_checkpoints(message_id,conversation_id,project_id,revision_id,positions,layout_version) VALUES($1,$2,$3,$4,$5,$6)`, m.ID, m.ConversationID, j.ProjectID, revision, positions, layoutVersion)
		if e != nil {
			return d.Job{}, e
		}
	}
	if key != "" {
		_, e = tx.Exec(ctx, `INSERT INTO fl_job_keys(owner_id,project_id,key,fingerprint,job_id) VALUES($1,$2,$3,$4,$5)`, j.Owner, j.ProjectID, key, fingerprint, j.ID)
		if e != nil {
			return d.Job{}, e
		}
	}
	if e = recordRuntimeEvent(ctx, tx, j); e != nil {
		return d.Job{}, e
	}
	return j, tx.Commit(ctx)
}

// recordRuntimeEvent records the job transition and advances the project event cursor in one transaction.
func recordRuntimeEvent(ctx context.Context, tx pgx.Tx, j d.Job) error {
	_, e := tx.Exec(ctx, `INSERT INTO fl_job_events(job_id,status,epoch) VALUES($1,$2,$3)`, j.ID, j.Status, j.Epoch)
	if e != nil {
		return e
	}
	tag, e := tx.Exec(ctx, `WITH updated AS (UPDATE projects SET event_cursor=event_cursor+1,updated_at=now() WHERE id=$1 AND deleted_at IS NULL RETURNING id,event_cursor,head_revision_id) INSERT INTO project_events(project_id,sequence,type,revision_id) SELECT id,event_cursor,$2,head_revision_id FROM updated`, j.ProjectID, "job."+j.Status)
	if e == nil && tag.RowsAffected() != 1 {
		return d.ErrNotFound
	}
	return e
}

// Transition changes job status under a row lock and fences previous workers.
func (r *Runtime) Transition(ctx context.Context, owner, pid, id, target string) (d.Job, error) {
	tx, e := r.pool.Begin(ctx)
	if e != nil {
		return d.Job{}, e
	}
	defer tx.Rollback(ctx)
	j, e := scanJob(tx.QueryRow(ctx, `SELECT `+jobColumns+` FROM fl_jobs WHERE id=$1 AND project_id=$2 AND owner_id=$3 FOR UPDATE`, id, pid, owner))
	if e != nil {
		return j, e
	}
	if e = d.CheckTransition(j.Status, target); e != nil {
		return j, e
	}
	previous := j
	j, e = scanJob(tx.QueryRow(ctx, `UPDATE fl_jobs SET status=$2,epoch=epoch+1,lease_until=NULL,error='',updated_at=now() WHERE id=$1 RETURNING `+jobColumns, id, target))
	if e != nil {
		return j, e
	}
	if e = recordRuntimeEvent(ctx, tx, j); e != nil {
		return j, e
	}
	if target == d.Cancelled && previous.Status == d.Dispatching {
		if _, e = tx.Exec(ctx, `INSERT INTO fl_job_slot_releases(job_id,epoch,owner_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, previous.ID, previous.Epoch, previous.Owner); e != nil {
			return j, e
		}
	}
	return j, tx.Commit(ctx)
}

// Conversations lists conversations for the authorized project.
func (r *Runtime) Conversations(ctx context.Context, owner, pid string) ([]d.Conversation, error) {
	rows, e := r.pool.Query(ctx, `SELECT id,project_id,owner_id,created_at FROM fl_conversations WHERE owner_id=$1 AND project_id=$2 ORDER BY created_at DESC LIMIT 100`, owner, pid)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []d.Conversation{}
	for rows.Next() {
		var c d.Conversation
		if e = rows.Scan(&c.ID, &c.ProjectID, &c.Owner, &c.CreatedAt); e != nil {
			return nil, e
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Replay checks the original client payload without rebinding it to a newer revision.
func (r *Runtime) Replay(ctx context.Context, owner, pid, key, kind, cid string, input json.RawMessage) (d.Job, bool, error) {
	if key == "" {
		return d.Job{}, false, nil
	}
	var id, stored string
	var visible bool
	e := r.pool.QueryRow(ctx, `SELECT k.job_id,k.fingerprint,j.visible FROM fl_job_keys k JOIN fl_jobs j ON j.id=k.job_id WHERE k.owner_id=$1 AND k.project_id=$2 AND k.key=$3`, owner, pid, key).Scan(&id, &stored, &visible)
	if errors.Is(e, pgx.ErrNoRows) {
		return d.Job{}, false, nil
	}
	if e != nil {
		return d.Job{}, false, e
	}
	hash := sha256.Sum256([]byte(kind + "\x00" + cid + "\x00" + string(input)))
	if stored != hex.EncodeToString(hash[:]) {
		return d.Job{}, false, d.Fail("conflict", "幂等键已用于不同请求")
	}
	if !visible {
		return d.Job{}, false, d.Fail("conflict", "该请求属于已回退的对话，请重新发送")
	}
	j, e := r.Job(ctx, owner, pid, id)
	return j, true, e
}
