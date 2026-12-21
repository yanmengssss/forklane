package postgres

import (
	"context"
	s "server-greate/internal/service/workspace"
)

// Revisions returns the most recent immutable checkpoints without exposing another owner's history.
func (r *Projects) Revisions(ctx context.Context, owner, pid string) ([]s.RevisionSummary, error) {
	rows, err := r.pool.Query(ctx, `SELECT r.id,COALESCE(r.metadata->>'title',''),r.created_at FROM project_revisions r JOIN projects p ON p.id=r.project_id WHERE p.id=$1 AND p.owner_id=$2 AND p.deleted_at IS NULL ORDER BY r.created_at DESC,r.id DESC LIMIT 200`, pid, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []s.RevisionSummary{}
	for rows.Next() {
		var item s.RevisionSummary
		if err := rows.Scan(&item.ID, &item.Title, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
