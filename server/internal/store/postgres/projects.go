package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	d "server-greate/internal/domain/workspace"
	s "server-greate/internal/service/workspace"
)

type Projects struct{ pool *pgxpool.Pool }

// NewProjects constructs the PostgreSQL workspace repository.
func NewProjects(pool *pgxpool.Pool) *Projects { return &Projects{pool: pool} }

const projectSelect = `SELECT p.id,p.title,p.theme,p.style,p.mode,r.story_document,l.positions,p.head_revision_id,l.layout_version,p.event_cursor,p.created_at,p.updated_at FROM projects p JOIN project_revisions r ON r.id=p.head_revision_id JOIN canvas_layouts l ON l.project_id=p.id`

// scanProject maps one project snapshot row and converts absent rows into domain errors.
func scanProject(row pgx.Row) (d.Project, error) {
	var p d.Project
	err := row.Scan(&p.ID, &p.Title, &p.Theme, &p.Style, &p.Mode, &p.Story, &p.Positions, &p.RevisionID, &p.LayoutVersion, &p.EventCursor, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		err = d.Fail("not_found", "project not found")
	}
	return p, err
}

// Get loads an active project only within the supplied owner scope.
func (r *Projects) Get(ctx context.Context, owner, id string) (d.Project, error) {
	return scanProject(r.pool.QueryRow(ctx, projectSelect+` WHERE p.owner_id=$1 AND p.id=$2 AND p.deleted_at IS NULL`, owner, id))
}

// List returns the current owner accessible projects.
func (r *Projects) List(ctx context.Context, owner string) ([]d.Project, error) {
	rows, err := r.pool.Query(ctx, projectSelect+` WHERE p.owner_id=$1 AND p.deleted_at IS NULL ORDER BY p.updated_at DESC LIMIT 100`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []d.Project{}
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, p)
	}
	return items, rows.Err()
}

// Revision loads immutable story content within the project owner scope.
func (r *Projects) Revision(ctx context.Context, owner, id, revision string) (d.Project, error) {
	var p d.Project
	var metadata []byte
	err := r.pool.QueryRow(ctx, `SELECT r.metadata,r.story_document,r.id,p.id,p.created_at,r.created_at FROM project_revisions r JOIN projects p ON p.id=r.project_id WHERE p.owner_id=$1 AND p.id=$2 AND r.id=$3 AND p.deleted_at IS NULL`, owner, id, revision).Scan(&metadata, &p.Story, &p.RevisionID, &p.ID, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, d.Fail("not_found", "revision not found")
	}
	if err != nil {
		return p, err
	}
	var meta map[string]string
	if err = json.Unmarshal(metadata, &meta); err != nil {
		return p, err
	}
	p.Title = meta["title"]
	p.Theme = meta["theme"]
	p.Style = meta["style"]
	p.Mode = meta["mode"]
	p.Positions = json.RawMessage(`{}`)
	return p, nil
}

// recordRevision inserts an immutable story document and its metadata in the caller transaction.
func recordRevision(ctx context.Context, tx pgx.Tx, p d.Project, parent string) error {
	meta, _ := json.Marshal(map[string]string{"title": p.Title, "theme": p.Theme, "style": p.Style, "mode": p.Mode})
	_, err := tx.Exec(ctx, `INSERT INTO project_revisions(id,project_id,parent_id,story_document,metadata) VALUES($1,$2,NULLIF($3,''),$4,$5)`, p.RevisionID, p.ID, parent, []byte(p.Story), meta)
	return err
}

// emitEvent increments the project cursor and appends an event atomically.
func emitEvent(ctx context.Context, tx pgx.Tx, id, kind string) error {
	_, err := tx.Exec(ctx, `WITH updated AS (UPDATE projects SET event_cursor=event_cursor+1,updated_at=now() WHERE id=$1 RETURNING id,event_cursor,head_revision_id) INSERT INTO project_events(project_id,sequence,type,revision_id) SELECT id,event_cursor,$2,head_revision_id FROM updated`, id, kind)
	return err
}

// lockProject locks an active owner scoped project before a transactional mutation.
func lockProject(ctx context.Context, tx pgx.Tx, owner, id string) (d.Project, error) {
	var lockedID string
	if err := tx.QueryRow(ctx, `SELECT id FROM projects WHERE owner_id=$1 AND id=$2 AND deleted_at IS NULL FOR UPDATE`, owner, id).Scan(&lockedID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return d.Project{}, d.Fail("not_found", "project not found")
		}
		return d.Project{}, err
	}
	return scanProject(tx.QueryRow(ctx, projectSelect+` WHERE p.owner_id=$1 AND p.id=$2 AND p.deleted_at IS NULL`, owner, lockedID))
}

// mutate serializes each idempotency scope and commits the result together with its event.
func (r *Projects) mutate(ctx context.Context, m s.Mutation, apply func(pgx.Tx) (d.Project, error)) (d.Project, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return d.Project{}, err
	}
	defer tx.Rollback(ctx)
	scope := m.Operation + ":" + m.ProjectID
	if m.Key != "" {
		if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, m.Owner+":"+scope+":"+m.Key); err != nil {
			return d.Project{}, err
		}
		var oldHash string
		var raw []byte
		err = tx.QueryRow(ctx, `SELECT request_hash,response FROM idempotency_records WHERE owner_id=$1 AND scope=$2 AND request_key=$3`, m.Owner, scope, m.Key).Scan(&oldHash, &raw)
		if err == nil {
			if oldHash != m.Hash {
				return d.Project{}, d.Fail("idempotency_conflict", "idempotency key was used for a different request")
			}
			var old d.Project
			if err = json.Unmarshal(raw, &old); err != nil {
				return old, err
			}
			return old, tx.Commit(ctx)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return d.Project{}, err
		}
	}
	p, err := apply(tx)
	if err != nil {
		return p, err
	}
	if m.Key != "" {
		raw, marshalErr := json.Marshal(p)
		if marshalErr != nil {
			return p, marshalErr
		}
		if _, err = tx.Exec(ctx, `INSERT INTO idempotency_records(owner_id,scope,request_key,request_hash,response) VALUES($1,$2,$3,$4,$5)`, m.Owner, scope, m.Key, m.Hash, raw); err != nil {
			return p, err
		}
	}
	return p, tx.Commit(ctx)
}

// Create creates a project with a first immutable story revision and independent layout.
func (r *Projects) Create(ctx context.Context, m s.Mutation) (d.Project, error) {
	return r.mutate(ctx, m, func(tx pgx.Tx) (d.Project, error) {
		p := m.Project
		_, err := tx.Exec(ctx, `INSERT INTO projects(id,owner_id,title,theme,style,mode,head_revision_id) VALUES($1,$2,$3,$4,$5,$6,$7)`, p.ID, m.Owner, p.Title, p.Theme, p.Style, p.Mode, p.RevisionID)
		if err != nil {
			return p, err
		}
		if err = recordRevision(ctx, tx, p, ""); err != nil {
			return p, err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO canvas_layouts(project_id,positions) VALUES($1,$2)`, p.ID, []byte(p.Positions)); err != nil {
			return p, err
		}
		if err = emitEvent(ctx, tx, p.ID, "project.created"); err != nil {
			return p, err
		}
		return lockProject(ctx, tx, m.Owner, p.ID)
	})
}

// Change saves a new story revision with compare and swap and idempotency protection.
func (r *Projects) Change(ctx context.Context, m s.Mutation) (d.Project, error) {
	return r.mutate(ctx, m, func(tx pgx.Tx) (d.Project, error) {
		current, err := lockProject(ctx, tx, m.Owner, m.ProjectID)
		if err != nil {
			return current, err
		}
		if current.RevisionID != m.BaseRevisionID {
			return current, &d.Error{Reason: "revision_conflict", Message: "project revision changed", CurrentRevisionID: current.RevisionID}
		}
		p := m.Project
		if err = recordRevision(ctx, tx, p, m.BaseRevisionID); err != nil {
			return p, err
		}
		if m.RestoreRevisionID != "" {
			if _, err = tx.Exec(ctx, `UPDATE project_revisions SET media_parent_id=$2 WHERE id=$1`, p.RevisionID, m.RestoreRevisionID); err != nil {
				return p, err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE projects SET head_revision_id=$2,title=$3,theme=$4,style=$5,mode=$6 WHERE id=$1`, p.ID, p.RevisionID, p.Title, p.Theme, p.Style, p.Mode)
		if err != nil {
			return p, err
		}
		if err = emitEvent(ctx, tx, p.ID, "project.changed"); err != nil {
			return p, err
		}
		return lockProject(ctx, tx, m.Owner, p.ID)
	})
}

// Layout saves canvas coordinates with a separate layout compare and swap.
func (r *Projects) Layout(ctx context.Context, m s.Mutation) (d.Project, error) {
	return r.mutate(ctx, m, func(tx pgx.Tx) (d.Project, error) {
		current, err := lockProject(ctx, tx, m.Owner, m.ProjectID)
		if err != nil {
			return current, err
		}
		if current.LayoutVersion != m.BaseLayoutVersion {
			return current, &d.Error{Reason: "layout_conflict", Message: "canvas layout changed", CurrentLayoutVersion: current.LayoutVersion}
		}
		_, err = tx.Exec(ctx, `UPDATE canvas_layouts SET positions=$2,layout_version=layout_version+1 WHERE project_id=$1`, m.ProjectID, []byte(m.Project.Positions))
		if err != nil {
			return current, err
		}
		if err = emitEvent(ctx, tx, m.ProjectID, "layout.changed"); err != nil {
			return current, err
		}
		return lockProject(ctx, tx, m.Owner, m.ProjectID)
	})
}

// Delete soft deletes an owner scoped project and records its deletion event.
func (r *Projects) Delete(ctx context.Context, owner, id string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = lockProject(ctx, tx, owner, id); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE projects SET deleted_at=now() WHERE id=$1`, id); err != nil {
		return err
	}
	if err = emitEvent(ctx, tx, id, "project.deleted"); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Events returns an ordered page of owner scoped project events.
func (r *Projects) Events(ctx context.Context, owner, id string, after int64, limit int) (d.EventPage, error) {
	result := d.EventPage{Items: []d.Event{}, NextCursor: after}
	if _, err := r.Get(ctx, owner, id); err != nil {
		return result, err
	}
	rows, err := r.pool.Query(ctx, `SELECT sequence,type,revision_id,created_at FROM project_events WHERE project_id=$1 AND sequence>$2 ORDER BY sequence LIMIT $3`, id, after, limit+1)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var event d.Event
		if err = rows.Scan(&event.Sequence, &event.Type, &event.RevisionID, &event.CreatedAt); err != nil {
			return result, err
		}
		if len(result.Items) == limit {
			result.HasMore = true
			break
		}
		result.Items = append(result.Items, event)
		result.NextCursor = event.Sequence
	}
	return result, rows.Err()
}
