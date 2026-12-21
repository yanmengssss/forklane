package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	d "server-greate/internal/domain/runtime"
)

// ReadTimeline returns the latest owner-scoped snapshot or a zero version for an untouched node.
func (r *Runtime) ReadTimeline(ctx context.Context, owner, pid, rev, node string) (d.Timeline, error) {
	var b []byte
	var t d.Timeline
	err := r.pool.QueryRow(ctx, "SELECT content FROM fl_timelines WHERE owner_id=$1 AND project_id=$2 AND revision_id=$3 AND node_id=$4", owner, pid, rev, node).Scan(&b)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &t)
	}
	return t, err
}

// WriteTimeline protects simultaneous editors and revision changes with a locked head and version comparison.
func (r *Runtime) WriteTimeline(ctx context.Context, owner, pid, rev, node string, t d.Timeline) (int, error) {
	t.Version++
	raw, err := json.Marshal(t)
	if err != nil {
		return 0, err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	var head string
	err = tx.QueryRow(ctx, "SELECT head_revision_id FROM projects WHERE id=$1 AND owner_id=$2 AND deleted_at IS NULL FOR UPDATE", pid, owner).Scan(&head)
	if err != nil {
		return 0, runtimeError(err)
	}
	if head != rev {
		return 0, d.Fail("conflict", "剧情版本已变更，请重新打开剪辑台")
	}
	tag, err := tx.Exec(ctx, `INSERT INTO fl_timelines(owner_id,project_id,revision_id,node_id,version,content)
 SELECT $1,$2,$3,$4,$5::integer,$6 WHERE $5=1 OR EXISTS(SELECT 1 FROM fl_timelines WHERE owner_id=$1 AND project_id=$2 AND revision_id=$3 AND node_id=$4)
 ON CONFLICT(project_id,revision_id,node_id,owner_id) DO UPDATE SET version=excluded.version,content=excluded.content,updated_at=now()
 WHERE fl_timelines.version=excluded.version-1`, owner, pid, rev, node, t.Version, raw)
	if err != nil {
		return 0, err
	}
	if tag.RowsAffected() != 1 {
		return 0, d.Fail("conflict", "其他窗口已更新剪辑工程，请重新打开后核对")
	}
	return t.Version, tx.Commit(ctx)
}
