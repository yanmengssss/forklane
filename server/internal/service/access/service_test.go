package access

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	d "server-greate/internal/domain/access"
)

type memoryCredentials struct{ items map[string]d.Credential }

// Create retains test credential metadata exactly as the repository would.
func (r *memoryCredentials) Create(_ context.Context, c d.Credential) error {
	r.items[c.ID] = c
	return nil
}

// List returns only the requested account's test metadata.
func (r *memoryCredentials) List(_ context.Context, owner string) ([]d.Credential, error) {
	out := []d.Credential{}
	for _, c := range r.items {
		if c.Owner == owner {
			out = append(out, c)
		}
	}
	return out, nil
}

// Lookup finds test credentials by their persisted digest.
func (r *memoryCredentials) Lookup(_ context.Context, hash string) (d.Credential, error) {
	for _, c := range r.items {
		if c.Hash == hash {
			return c, nil
		}
	}
	return d.Credential{}, d.ErrUnauthorized
}

// Revoke enforces account ownership before removing a test credential.
func (r *memoryCredentials) Revoke(_ context.Context, owner, id string) error {
	c, ok := r.items[id]
	if !ok || c.Owner != owner {
		return d.ErrNotFound
	}
	delete(r.items, id)
	return nil
}

// TestCredentialLifecycle verifies secret minimization, ownership, expiry, and revocation.
func TestCredentialLifecycle(t *testing.T) {
	ctx := context.Background()
	repo := &memoryCredentials{items: map[string]d.Credential{}}
	service := New(repo)
	now := time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	created, err := service.Create(ctx, "alice", "AI 客户端")
	if err != nil {
		t.Fatal(err)
	}
	stored := repo.items[created.Credential.ID]
	if stored.Hash == created.Token || len(stored.Hash) != 64 || strings.Contains(stored.Hash, "fl_mcp_") {
		t.Fatal("raw secret persisted")
	}
	owner, err := service.Authenticate(ctx, created.Token)
	if err != nil || owner != "alice" {
		t.Fatalf("authenticate %q %v", owner, err)
	}
	items, _ := service.List(ctx, "alice")
	raw, _ := json.Marshal(items)
	if strings.Contains(string(raw), stored.Hash) || strings.Contains(string(raw), created.Token) || strings.Contains(string(raw), "alice") {
		t.Fatal("credential metadata leaked identity or digest")
	}
	if err := service.Revoke(ctx, "bob", stored.ID); !errors.Is(err, d.ErrNotFound) {
		t.Fatalf("cross-account revoke: %v", err)
	}
	service.now = func() time.Time { return now.Add(90 * 24 * time.Hour) }
	if _, err := service.Authenticate(ctx, created.Token); !errors.Is(err, d.ErrUnauthorized) {
		t.Fatalf("expired credential: %v", err)
	}
	service.now = func() time.Time { return now }
	if err := service.Revoke(ctx, "alice", stored.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Authenticate(ctx, created.Token); !errors.Is(err, d.ErrUnauthorized) {
		t.Fatalf("revoked credential: %v", err)
	}
}
