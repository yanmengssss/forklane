package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	rd "server-greate/internal/domain/runtime"
	w "server-greate/internal/domain/workspace"
	b "server-greate/internal/service/bundle"
	s "server-greate/internal/service/workspace"
)

type Bundles struct{ pool *pgxpool.Pool }

// NewBundles constructs the transactional project bundle persistence adapter.
func NewBundles(pool *pgxpool.Pool) *Bundles { return &Bundles{pool} }

// Replay returns a prior import only when the owner and canonical request agree.
func (r *Bundles) Replay(ctx context.Context, owner, key, fingerprint string) (w.Project, bool, error) {
	var previous string
	var raw []byte
	err := r.pool.QueryRow(ctx, `SELECT request_hash,response FROM idempotency_records WHERE owner_id=$1 AND scope='import:' AND request_key=$2`, owner, key).Scan(&previous, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return w.Project{}, false, nil
	}
	if err != nil {
		return w.Project{}, false, err
	}
	if previous != fingerprint {
		return w.Project{}, false, w.Fail("idempotency_conflict", "导入幂等键已用于其他工程")
	}
	var p w.Project
	if err = json.Unmarshal(raw, &p); err != nil {
		return p, false, err
	}
	if _, err = NewProjects(r.pool).Get(ctx, owner, p.ID); err != nil {
		return w.Project{}, false, err
	}
	return p, true, nil
}

// Import publishes a new project, creative documents and imported media atomically.
func (r *Bundles) Import(ctx context.Context, m b.Mutation) (w.Project, error) {
	projects := NewProjects(r.pool)
	return projects.mutate(ctx, s.Mutation{Owner: m.Owner, Key: m.Key, Hash: m.Hash, Operation: "import"}, func(tx pgx.Tx) (w.Project, error) {
		p := m.Project
		if _, err := tx.Exec(ctx, `INSERT INTO projects(id,owner_id,title,theme,style,mode,head_revision_id) VALUES($1,$2,$3,$4,$5,$6,$7)`, p.ID, m.Owner, p.Title, p.Theme, p.Style, p.Mode, p.RevisionID); err != nil {
			return p, err
		}
		if err := recordRevision(ctx, tx, p, ""); err != nil {
			return p, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO canvas_layouts(project_id,positions) VALUES($1,$2)`, p.ID, []byte(p.Positions)); err != nil {
			return p, err
		}
		for _, item := range m.Documents {
			_, err := tx.Exec(ctx, `INSERT INTO fl_creative_deliverables(id,project_id,owner_id,revision_id,kind,content,source,request_key,fingerprint,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, item.ID, p.ID, m.Owner, p.RevisionID, item.Kind, []byte(item.Content), item.Source, "bundle:"+item.ID, m.Hash, item.CreatedAt)
			if err != nil {
				return p, err
			}
		}
		for _, job := range m.Jobs {
			_, err := tx.Exec(ctx, `INSERT INTO fl_jobs(id,project_id,owner_id,input_revision_id,kind,status,input,result,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, job.ID, p.ID, m.Owner, p.RevisionID, job.Kind, job.Status, []byte(job.Input), []byte(job.Result), job.CreatedAt, job.UpdatedAt)
			if err != nil {
				return p, err
			}
			var input rd.GenerationInput
			_ = json.Unmarshal(job.Input, &input)
			if input.AssetKind != "" {
				_, err = tx.Exec(ctx, `INSERT INTO fl_art_asset_images(image_job_id,project_id,revision_id,asset_id,kind,name,prompt,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, job.ID, p.ID, p.RevisionID, input.AssetID, input.AssetKind, input.AssetName, input.Prompt, job.CreatedAt)
				if err != nil {
					return p, err
				}
			}
		}
		for asset, id := range m.Selections {
			if _, err := tx.Exec(ctx, `INSERT INTO fl_asset_selections(project_id,revision_id,asset_id,image_job_id) VALUES($1,$2,$3,$4)`, p.ID, p.RevisionID, asset, id); err != nil {
				return p, err
			}
		}
		if err := emitEvent(ctx, tx, p.ID, "project.imported"); err != nil {
			return p, err
		}
		return lockProject(ctx, tx, m.Owner, p.ID)
	})
}
