package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	d "server-greate/internal/domain/creative"
	w "server-greate/internal/domain/workspace"
	s "server-greate/internal/service/creative"
)

type Creative struct{ pool *pgxpool.Pool }

// NewCreative constructs the durable creative document repository.
func NewCreative(pool *pgxpool.Pool) *Creative { return &Creative{pool: pool} }

const creativeColumns = `id,project_id,revision_id,kind,content,source,created_at`

// scanCreative decodes an immutable creative document row.
func scanCreative(row pgx.Row) (d.Deliverable, error) {
	var item d.Deliverable
	err := row.Scan(&item.ID, &item.ProjectID, &item.RevisionID, &item.Kind, &item.Content, &item.Source, &item.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		err = w.Fail("not_found", "创作资料不存在")
	}
	return item, err
}

// Save atomically checks the owned head and persists a document with its retry identity.
func (r *Creative) Save(ctx context.Context, m s.Mutation) (d.Deliverable, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return d.Deliverable{}, err
	}
	defer tx.Rollback(ctx)
	p, err := lockProject(ctx, tx, m.Owner, m.Document.ProjectID)
	if err != nil {
		return d.Deliverable{}, err
	}
	var fingerprint string
	err = tx.QueryRow(ctx, `SELECT fingerprint FROM fl_creative_deliverables WHERE owner_id=$1 AND project_id=$2 AND request_key=$3`, m.Owner, p.ID, m.Key).Scan(&fingerprint)
	if err == nil {
		if fingerprint != m.Fingerprint {
			return d.Deliverable{}, w.Fail("conflict", "幂等键已用于不同请求")
		}
		return scanCreative(tx.QueryRow(ctx, `SELECT `+creativeColumns+` FROM fl_creative_deliverables WHERE owner_id=$1 AND project_id=$2 AND request_key=$3`, m.Owner, p.ID, m.Key))
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return d.Deliverable{}, err
	}
	if p.RevisionID != m.Document.RevisionID {
		return d.Deliverable{}, w.Fail("conflict", "作品版本已变化，请重新读取后提交")
	}
	item := m.Document
	_, err = tx.Exec(ctx, `INSERT INTO fl_creative_deliverables(id,project_id,owner_id,revision_id,kind,content,source,request_key,fingerprint,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, item.ID, p.ID, m.Owner, item.RevisionID, item.Kind, item.Content, item.Source, m.Key, m.Fingerprint, item.CreatedAt)
	if err != nil {
		return d.Deliverable{}, err
	}
	if err = emitEvent(ctx, tx, p.ID, "deliverable.saved"); err != nil {
		return d.Deliverable{}, err
	}
	return item, tx.Commit(ctx)
}

const creativeHistory = `SELECT d.id,d.project_id,d.revision_id,d.kind,d.content,d.source,d.created_at FROM fl_creative_deliverables d JOIN projects p ON p.id=d.project_id WHERE d.project_id=$1 AND p.owner_id=$2 AND d.owner_id=$2 AND p.deleted_at IS NULL
 UNION ALL
 SELECT 'legacy:'||j.id,j.project_id,j.input_revision_id,j.result->>'roleSkill',j.result->'deliverable','legacy-chat',j.created_at FROM fl_jobs j JOIN projects p ON p.id=j.project_id WHERE j.project_id=$1 AND j.owner_id=$2 AND p.owner_id=$2 AND p.deleted_at IS NULL AND j.visible AND j.kind='chat' AND j.status='succeeded' AND j.result->>'roleSkill' IN ('story-planning','screenplay','art-direction','storyboarding') AND jsonb_typeof(j.result->'deliverable')='object'`

// List includes legacy chat deliverables without mutating their historical source records.
func (r *Creative) List(ctx context.Context, owner, pid string) ([]d.Deliverable, error) {
	rows, err := r.pool.Query(ctx, `SELECT * FROM (`+creativeHistory+`) history ORDER BY created_at DESC,id DESC LIMIT 500`, pid, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []d.Deliverable{}
	for rows.Next() {
		item, err := scanCreative(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// Get scopes a current or legacy document to its owning active project.
func (r *Creative) Get(ctx context.Context, owner, pid, id string) (d.Deliverable, error) {
	return scanCreative(r.pool.QueryRow(ctx, `SELECT * FROM (`+creativeHistory+`) history WHERE id=$3`, pid, owner, id))
}

// CreativeDocument resolves a standalone media source through the owned document repository.
func (r *Runtime) CreativeDocument(ctx context.Context, owner, pid, id string) (d.Deliverable, error) {
	return NewCreative(r.pool).Get(ctx, owner, pid, id)
}

// LatestCreativeDocument returns the newest saved or legacy deliverable of one kind for the project.
func (r *Runtime) LatestCreativeDocument(ctx context.Context, owner, pid, kind string) (d.Deliverable, error) {
	return scanCreative(r.pool.QueryRow(ctx, `SELECT * FROM (`+creativeHistory+`) history WHERE kind=$3 ORDER BY created_at DESC,id DESC LIMIT 1`, pid, owner, kind))
}
