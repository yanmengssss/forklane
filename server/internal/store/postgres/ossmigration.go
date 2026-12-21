package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	d "server-greate/internal/domain/runtime"
)

type OSSMigration struct{ pool *pgxpool.Pool }

// NewOSSMigration connects the legacy artifact scan to the existing project database.
func NewOSSMigration(pool *pgxpool.Pool) *OSSMigration { return &OSSMigration{pool: pool} }

// ProjectOwners returns the current owners of active projects in the requested scope.
func (r *OSSMigration) ProjectOwners(ctx context.Context, project string) (map[string]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT id,owner_id FROM projects WHERE deleted_at IS NULL AND ($1::text='' OR id=$1)`, project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	owners := map[string]string{}
	for rows.Next() {
		var id, owner string
		if err = rows.Scan(&id, &owner); err != nil {
			return nil, err
		}
		owners[id] = owner
	}
	return owners, rows.Err()
}

// LegacyMediaPage scans completed media across revisions without loading prompts or holding locks during uploads.
func (r *OSSMigration) LegacyMediaPage(ctx context.Context, owner, project, after string) ([]d.Job, error) {
	rows, err := r.pool.Query(ctx, `SELECT j.id,j.owner_id,j.project_id,j.kind,j.status,j.input_revision_id,j.epoch,j.result
 FROM fl_jobs j JOIN projects p ON p.id=j.project_id AND p.owner_id=j.owner_id
 WHERE p.deleted_at IS NULL AND p.owner_id=$1 AND p.id=$2 AND j.id>$3
 AND j.status='succeeded' AND j.kind IN ('image','video') ORDER BY j.id LIMIT 256`, owner, project, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var jobs []d.Job
	for rows.Next() {
		var j d.Job
		if err = rows.Scan(&j.ID, &j.Owner, &j.ProjectID, &j.Kind, &j.Status, &j.InputRevisionID, &j.Epoch, &j.Result); err != nil {
			return nil, err
		}
		jobs = append(jobs, j)
	}
	return jobs, rows.Err()
}

// AttachObjectKey adds one verified key only while the original job, result and ownership still match.
func (r *OSSMigration) AttachObjectKey(ctx context.Context, j d.Job, key string) (bool, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE fl_jobs j SET result=jsonb_set(j.result,'{objectKey}',to_jsonb($8::text)), updated_at=now()
 FROM projects p WHERE j.id=$1 AND j.project_id=$2 AND j.owner_id=$3 AND j.kind=$4
 AND j.input_revision_id=$5 AND j.epoch=$6 AND j.result=$7::jsonb AND j.status='succeeded'
 AND j.kind IN ('image','video') AND COALESCE(j.result->>'objectKey','')='' AND $8::text<>''
 AND p.id=j.project_id AND p.owner_id=j.owner_id AND p.deleted_at IS NULL`,
		j.ID, j.ProjectID, j.Owner, j.Kind, j.InputRevisionID, j.Epoch, j.Result, key)
	return tag.RowsAffected() == 1, err
}
