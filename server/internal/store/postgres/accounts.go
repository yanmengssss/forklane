package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	d "server-greate/internal/domain/account"
)

type Accounts struct{ pool *pgxpool.Pool }

// NewAccounts builds the PostgreSQL account and browser session repository.
func NewAccounts(pool *pgxpool.Pool) *Accounts { return &Accounts{pool: pool} }

// CreateAccount never overwrites an existing owner or password on repeated issuance.
func (r *Accounts) CreateAccount(ctx context.Context, a d.Account) error {
	tag, err := r.pool.Exec(ctx, `INSERT INTO fl_accounts(user_id,email,name,password_hash)
        VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, a.UserID, a.Email, a.Name, a.PasswordHash)
	if err == nil && tag.RowsAffected() == 0 {
		return d.ErrExists
	}
	return err
}

// ResetPassword atomically invalidates all sessions issued with an earlier password.
func (r *Accounts) ResetPassword(ctx context.Context, email, hash string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE fl_accounts SET password_hash=$2,password_version=password_version+1 WHERE email=$1`, email, hash)
	if err == nil && tag.RowsAffected() == 0 {
		return d.ErrNotFound
	}
	return err
}

// FindAccount retrieves credentials exclusively for password verification.
func (r *Accounts) FindAccount(ctx context.Context, email string) (d.Account, error) {
	var a d.Account
	err := r.pool.QueryRow(ctx, `SELECT user_id,email,name,password_hash,password_version FROM fl_accounts WHERE email=$1`, email).
		Scan(&a.UserID, &a.Email, &a.Name, &a.PasswordHash, &a.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		err = d.ErrNotFound
	}
	return a, err
}

// CreateSession records the verified password version and prunes expired tokens.
func (r *Accounts) CreateSession(ctx context.Context, id string, version int64, hash []byte, seconds int) error {
	tag, err := r.pool.Exec(ctx, `WITH expired AS (DELETE FROM fl_sessions WHERE expires_at<=now())
        INSERT INTO fl_sessions(token_hash,user_id,password_version,expires_at)
        SELECT $1,user_id,password_version,now()+make_interval(secs => $4)
        FROM fl_accounts WHERE user_id=$2 AND password_version=$3`, hash, id, version, seconds)
	if err == nil && tag.RowsAffected() == 0 {
		return d.ErrUnauthorized
	}
	return err
}

// SessionUser checks expiry and password rotation without loading any password hashes.
func (r *Accounts) SessionUser(ctx context.Context, hash []byte) (d.User, error) {
	var user d.User
	err := r.pool.QueryRow(ctx, `SELECT user_id,email,name FROM fl_sessions
        JOIN fl_accounts USING(user_id,password_version) WHERE token_hash=$1 AND expires_at>now()`, hash).
		Scan(&user.UserID, &user.Email, &user.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		err = d.ErrUnauthorized
	}
	return user, err
}

// DeleteSession removes just the presented session, leaving other devices signed in.
func (r *Accounts) DeleteSession(ctx context.Context, hash []byte) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM fl_sessions WHERE token_hash=$1`, hash)
	return err
}
