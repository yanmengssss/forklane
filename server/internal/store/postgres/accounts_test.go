package postgres

import (
	"errors"
	"os"
	"testing"

	d "server-greate/internal/domain/account"
	"server-greate/internal/service/auth"
)

// TestIssuedAccounts checks owner preservation, parallel sessions, expiry and rotation in an isolated schema.
func TestIssuedAccounts(t *testing.T) {
	ctx, r, _, projects, owner, p := runtimeFixture(t)
	migration, err := os.ReadFile("../../../migrations/012_accounts.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.pool.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	repo := NewAccounts(r.pool)
	service := auth.New(repo)
	user := d.User{UserID: owner, Email: "Writer@Example.org"}
	const password = "valid-test-password"
	if err = service.Issue(ctx, user, "short"); !errors.Is(err, d.ErrPassword) {
		t.Fatal("short password accepted")
	}
	if err = service.Issue(ctx, user, password); err != nil {
		t.Fatal(err)
	}
	if err = service.Issue(ctx, d.User{Email: "writer@example.org"}, "different"); !errors.Is(err, d.ErrExists) {
		t.Fatal("duplicate email accepted")
	}
	if err = service.Issue(ctx, d.User{UserID: owner, Email: "other@example.org"}, password); !errors.Is(err, d.ErrExists) {
		t.Fatal("duplicate owner accepted")
	}
	account, err := repo.FindAccount(ctx, "writer@example.org")
	if err != nil || account.PasswordHash == password || account.PasswordHash == "" {
		t.Fatal("missing password digest")
	}
	first, u, err := service.Login(ctx, user.Email, password)
	if err != nil || u.UserID != owner {
		t.Fatalf("login failed: %v", err)
	}
	if _, err = projects.Get(ctx, u.UserID, p.ID); err != nil {
		t.Fatal(err)
	}
	second, _, err := service.Login(ctx, user.Email, password)
	if err != nil || first.Token == second.Token {
		t.Fatalf("second login failed: %v", err)
	}
	if err = service.Logout(ctx, first.Token); err != nil {
		t.Fatal(err)
	}
	if _, err = service.User(ctx, first.Token); !errors.Is(err, d.ErrUnauthorized) {
		t.Fatal("revoked session accepted")
	}
	if u, err = service.User(ctx, second.Token); err != nil || u.UserID != owner {
		t.Fatal("other session lost")
	}
	if err = service.ResetPassword(ctx, user.Email, "updated-password"); err != nil {
		t.Fatal(err)
	}
	if _, err = service.User(ctx, second.Token); !errors.Is(err, d.ErrUnauthorized) {
		t.Fatal("stale session accepted")
	}
	if err = repo.CreateSession(ctx, owner, account.Version, make([]byte, 32), 60); !errors.Is(err, d.ErrUnauthorized) {
		t.Fatal("stale password version accepted")
	}
	if _, _, err = service.Login(ctx, user.Email, password); !errors.Is(err, d.ErrUnauthorized) {
		t.Fatal("old password accepted")
	}
	third, _, err := service.Login(ctx, user.Email, "updated-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.pool.Exec(ctx, `UPDATE fl_sessions SET expires_at=now()-interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	if _, err = service.User(ctx, third.Token); !errors.Is(err, d.ErrUnauthorized) {
		t.Fatal("expired token accepted")
	}
	if err = service.Issue(ctx, d.User{Email: "new@example.org"}, password); err != nil {
		t.Fatal(err)
	}
	_, other, err := service.Login(ctx, "new@example.org", password)
	if err != nil || other.UserID == "" || other.UserID == owner {
		t.Fatal("new owner missing")
	}
	if _, err = projects.Get(ctx, other.UserID, p.ID); err == nil {
		t.Fatal("cross-owner read")
	}
}
