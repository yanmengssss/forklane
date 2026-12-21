package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	d "server-greate/internal/domain/runtime"
)

// AncestorRevisions walks media inheritance independently from the editing audit history.
func (r *Runtime) AncestorRevisions(ctx context.Context, owner, pid, revision string) (map[string]bool, error) {
	rows, err := r.pool.Query(ctx, `WITH RECURSIVE chain AS (
 SELECT r.id,r.media_parent_id,ARRAY[r.id] AS path FROM project_revisions r JOIN projects p ON p.id=r.project_id WHERE r.id=$3 AND p.id=$1 AND p.owner_id=$2 AND p.deleted_at IS NULL
 UNION ALL SELECT r.id,r.media_parent_id,c.path||r.id FROM project_revisions r JOIN chain c ON r.id=c.media_parent_id WHERE r.project_id=$1 AND NOT r.id=ANY(c.path)
 ) SELECT id FROM chain`, pid, owner, revision)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := map[string]bool{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		ids[id] = true
	}
	return ids, rows.Err()
}

// RegisterImportedMedia atomically records a verified artifact and its asset association.
func (r *Runtime) RegisterImportedMedia(ctx context.Context, j d.Job, key string) (d.Job, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return d.Job{}, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "checkpoint:"+j.ProjectID); err != nil {
		return d.Job{}, err
	}
	var requestInput d.GenerationInput
	_ = json.Unmarshal(j.Input, &requestInput)
	if requestInput.BatchID == "import-"+j.ID {
		requestInput.BatchID = ""
	}
	var requestResult map[string]json.RawMessage
	_ = json.Unmarshal(j.Result, &requestResult)
	delete(requestResult, "fileUrl")
	delete(requestResult, "objectKey")
	request, _ := json.Marshal(struct {
		Kind   string
		Input  d.GenerationInput
		Result map[string]json.RawMessage
	}{j.Kind, requestInput, requestResult})
	hash := sha256.Sum256(request)
	fingerprint := hex.EncodeToString(hash[:])
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, j.Owner+":"+j.ProjectID+":"+key); err != nil {
		return d.Job{}, err
	}
	var oldID, oldHash string
	err = tx.QueryRow(ctx, `SELECT job_id,fingerprint FROM fl_job_keys WHERE owner_id=$1 AND project_id=$2 AND key=$3`, j.Owner, j.ProjectID, key).Scan(&oldID, &oldHash)
	if err == nil {
		if oldHash != fingerprint {
			return d.Job{}, d.Fail("conflict", "幂等键已用于不同请求")
		}
		return scanJob(tx.QueryRow(ctx, `SELECT `+jobColumns+` FROM fl_jobs WHERE id=$1`, oldID))
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return d.Job{}, err
	}
	p, err := lockProject(ctx, tx, j.Owner, j.ProjectID)
	if err != nil {
		return d.Job{}, err
	}
	if p.RevisionID != j.InputRevisionID {
		return d.Job{}, d.Fail("conflict", "作品版本已变化，请重新导入")
	}
	_, err = tx.Exec(ctx, `INSERT INTO fl_jobs(id,project_id,owner_id,input_revision_id,kind,status,input,result,created_at,updated_at) VALUES($1,$2,$3,$4,$5,'succeeded',$6,$7,$8,$8)`, j.ID, j.ProjectID, j.Owner, j.InputRevisionID, j.Kind, j.Input, j.Result, j.CreatedAt)
	if err != nil {
		return d.Job{}, err
	}
	var input d.GenerationInput
	if err = json.Unmarshal(j.Input, &input); err != nil {
		return d.Job{}, err
	}
	if input.AssetKind != "" {
		_, err = tx.Exec(ctx, `INSERT INTO fl_art_asset_images(image_job_id,project_id,revision_id,asset_id,kind,name,prompt,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, j.ID, j.ProjectID, j.InputRevisionID, input.AssetID, input.AssetKind, input.AssetName, input.Prompt, j.CreatedAt)
		if err != nil {
			return d.Job{}, err
		}
	}
	if _, err = tx.Exec(ctx, `INSERT INTO fl_job_keys(owner_id,project_id,key,fingerprint,job_id) VALUES($1,$2,$3,$4,$5)`, j.Owner, j.ProjectID, key, fingerprint, j.ID); err != nil {
		return d.Job{}, err
	}
	if err = recordRuntimeEvent(ctx, tx, j); err != nil {
		return d.Job{}, err
	}
	return j, tx.Commit(ctx)
}
