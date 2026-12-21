package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	d "server-greate/internal/domain/access"
)

type Access struct{ pool *pgxpool.Pool }

// NewAccess constructs storage for hashed MCP connection credentials.
func NewAccess(pool *pgxpool.Pool) *Access { return &Access{pool: pool} }

// Create persists credential metadata and a one-way token digest.
func (r *Access) Create(ctx context.Context, c d.Credential) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO fl_mcp_credentials(id,owner_id,name,token_hash,created_at,expires_at) VALUES($1,$2,$3,$4,$5,$6)`, c.ID, c.Owner, c.Name, c.Hash, c.CreatedAt, c.ExpiresAt)
	return err
}

// List reads account-scoped metadata without loading credential digests.
func (r *Access) List(ctx context.Context, owner string) ([]d.Credential, error) {
	rows, err := r.pool.Query(ctx, `SELECT id,name,created_at,expires_at FROM fl_mcp_credentials WHERE owner_id=$1 AND revoked_at IS NULL ORDER BY created_at DESC`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []d.Credential{}
	for rows.Next() {
		var c d.Credential
		if err := rows.Scan(&c.ID, &c.Name, &c.CreatedAt, &c.ExpiresAt); err != nil {
			return nil, err
		}
		items = append(items, c)
	}
	return items, rows.Err()
}

// Lookup resolves only an unexpired and nonrevoked token digest.
func (r *Access) Lookup(ctx context.Context, hash string) (d.Credential, error) {
	var c d.Credential
	err := r.pool.QueryRow(ctx, `SELECT owner_id,expires_at FROM fl_mcp_credentials WHERE token_hash=$1 AND revoked_at IS NULL AND expires_at>now()`, hash).Scan(&c.Owner, &c.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		err = d.ErrUnauthorized
	}
	return c, err
}

// Revoke atomically disables an account-owned credential without deleting its audit metadata.
func (r *Access) Revoke(ctx context.Context, owner, id string) error {
	result, err := r.pool.Exec(ctx, `UPDATE fl_mcp_credentials SET revoked_at=COALESCE(revoked_at,now()) WHERE owner_id=$1 AND id=$2`, owner, id)
	if err == nil && result.RowsAffected() == 0 {
		return d.ErrNotFound
	}
	return err
}
