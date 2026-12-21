package postgres

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	d "server-greate/internal/domain/runtime"
)

const mediaInheritanceSQL = `WITH RECURSIVE inheritance AS (
 SELECT r.id,r.media_parent_id FROM project_revisions r JOIN projects p ON p.id=r.project_id WHERE r.id=$3 AND p.id=$1 AND p.owner_id=$2 AND p.deleted_at IS NULL
 UNION SELECT r.id,r.media_parent_id FROM project_revisions r JOIN inheritance i ON r.id=i.media_parent_id WHERE r.project_id=$1
) `

// AssetSelections returns the chosen reference image for each asset in one project revision.
func (r *Runtime) AssetSelections(ctx context.Context, owner, pid, revision string) (map[string]string, error) {
	rows, err := r.pool.Query(ctx, mediaInheritanceSQL+`, defaults AS (
  SELECT DISTINCT ON (link.asset_id) link.asset_id,link.image_job_id
  FROM fl_art_asset_images link JOIN fl_jobs image ON image.id=link.image_job_id
  WHERE link.project_id=$1 AND image.owner_id=$2 AND link.revision_id IN (SELECT id FROM inheritance) AND image.status='succeeded' AND image.visible
  ORDER BY link.asset_id,link.created_at,link.image_job_id
 ) SELECT d.asset_id,COALESCE(chosen.image_job_id,d.image_job_id) FROM defaults d
 LEFT JOIN LATERAL (
 SELECT s.image_job_id FROM fl_asset_selections s JOIN fl_art_asset_images a ON a.image_job_id=s.image_job_id AND a.asset_id=d.asset_id JOIN fl_jobs j ON j.id=a.image_job_id AND j.status='succeeded' AND j.visible
 WHERE s.project_id=$1 AND s.revision_id IN (SELECT id FROM inheritance) AND a.revision_id IN (SELECT id FROM inheritance) AND s.asset_id=d.asset_id ORDER BY (s.revision_id=$3) DESC,s.updated_at DESC LIMIT 1
 ) chosen ON true
 JOIN projects p ON p.id=$1 AND p.owner_id=$2 AND p.deleted_at IS NULL`, pid, owner, revision)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var assetID, jobID string
		if err := rows.Scan(&assetID, &jobID); err != nil {
			return nil, err
		}
		out[assetID] = jobID
	}
	return out, rows.Err()
}

// AssetLinks lists durable image-to-asset associations for one owned revision.
func (r *Runtime) AssetLinks(ctx context.Context, owner, pid, revision string) ([]d.AssetImageLink, error) {
	rows, err := r.pool.Query(ctx, mediaInheritanceSQL+`SELECT a.image_job_id,a.asset_id,a.kind,a.name,a.prompt,a.revision_id,a.revision_id<>$3 FROM fl_art_asset_images a JOIN projects p ON p.id=a.project_id JOIN fl_jobs j ON j.id=a.image_job_id AND j.visible WHERE a.project_id=$1 AND p.owner_id=$2 AND p.deleted_at IS NULL AND a.revision_id IN (SELECT id FROM inheritance) ORDER BY a.created_at DESC`, pid, owner, revision)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []d.AssetImageLink{}
	for rows.Next() {
		var item d.AssetImageLink
		if err := rows.Scan(&item.ImageJobID, &item.AssetID, &item.Kind, &item.Name, &item.Prompt, &item.RevisionID, &item.Outdated); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// AssetLink returns the persisted asset association of one owned image job.
func (r *Runtime) AssetLink(ctx context.Context, owner, pid, revision, imageID string) (d.AssetImageLink, error) {
	var item d.AssetImageLink
	err := r.pool.QueryRow(ctx, mediaInheritanceSQL+`SELECT a.image_job_id,a.asset_id,a.kind,a.name,a.prompt,a.revision_id,a.revision_id<>$3 FROM fl_art_asset_images a JOIN fl_jobs j ON j.id=a.image_job_id AND j.visible WHERE a.image_job_id=$4 AND a.project_id=$1 AND a.revision_id IN (SELECT id FROM inheritance)`, pid, owner, revision, imageID).Scan(&item.ImageJobID, &item.AssetID, &item.Kind, &item.Name, &item.Prompt, &item.RevisionID, &item.Outdated)
	return item, runtimeError(err)
}

// SetAssetLink marks an existing owned image as a reusable art reference.
func (r *Runtime) SetAssetLink(ctx context.Context, owner, pid, revision string, item d.AssetImageLink) error {
	tag, err := r.pool.Exec(ctx, `INSERT INTO fl_art_asset_images(image_job_id,project_id,revision_id,asset_id,kind,name,prompt)
SELECT $1,p.id,$4,$5,$6,$7,$8 FROM projects p JOIN fl_jobs image ON image.id=$1 AND image.project_id=p.id AND image.owner_id=p.owner_id WHERE p.id=$2 AND p.owner_id=$3 AND p.deleted_at IS NULL
ON CONFLICT(image_job_id) DO UPDATE SET kind=excluded.kind,name=excluded.name,prompt=excluded.prompt`, item.ImageJobID, pid, owner, revision, item.AssetID, item.Kind, item.Name, item.Prompt)
	if err == nil && tag.RowsAffected() == 0 {
		return d.ErrNotFound
	}
	return err
}

// RemoveAssetLink unmarks one image and clears a matching selected version.
func (r *Runtime) RemoveAssetLink(ctx context.Context, owner, pid, revision, imageID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var assetID string
	err = tx.QueryRow(ctx, `DELETE FROM fl_art_asset_images a USING projects p WHERE a.image_job_id=$1 AND a.project_id=$2 AND a.revision_id=$3 AND p.id=a.project_id AND p.owner_id=$4 AND p.deleted_at IS NULL RETURNING a.asset_id`, imageID, pid, revision, owner).Scan(&assetID)
	if errors.Is(err, pgx.ErrNoRows) {
		return d.ErrNotFound
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `DELETE FROM fl_asset_selections WHERE project_id=$1 AND revision_id=$2 AND asset_id=$3 AND image_job_id=$4`, pid, revision, assetID, imageID)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// SelectAsset atomically stores a validated reference image choice for one asset.
func (r *Runtime) SelectAsset(ctx context.Context, owner, pid, revision, assetID, jobID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	project, err := lockProject(ctx, tx, owner, pid)
	if err != nil {
		return err
	}
	if project.RevisionID != revision {
		return d.Fail("conflict", "作品版本已变化，请刷新后重试")
	}
	tag, err := tx.Exec(ctx, mediaInheritanceSQL+`INSERT INTO fl_asset_selections(project_id,revision_id,asset_id,image_job_id)
SELECT p.id,$3,$4,$5 FROM projects p WHERE p.id=$1 AND p.owner_id=$2 AND p.deleted_at IS NULL AND p.head_revision_id=$3 AND EXISTS(SELECT 1 FROM fl_art_asset_images a JOIN fl_jobs j ON j.id=a.image_job_id WHERE a.image_job_id=$5 AND a.asset_id=$4 AND a.project_id=p.id AND a.revision_id IN (SELECT id FROM inheritance) AND j.status='succeeded' AND j.visible)
ON CONFLICT(project_id,revision_id,asset_id) DO UPDATE SET image_job_id=excluded.image_job_id,updated_at=now()`, pid, owner, revision, assetID, jobID)
	if err == nil && tag.RowsAffected() == 0 {
		return d.Fail("conflict", "作品版本或资产已变化，请刷新后重试")
	}
	if err != nil {
		return err
	}
	if err = emitEvent(ctx, tx, pid, "asset.selected"); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
