package access

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
	"unicode/utf8"

	d "server-greate/internal/domain/access"
)

type Repository interface {
	Create(context.Context, d.Credential) error
	List(context.Context, string) ([]d.Credential, error)
	Lookup(context.Context, string) (d.Credential, error)
	Revoke(context.Context, string, string) error
}

type Service struct {
	repo Repository
	now  func() time.Time
}

type Created struct {
	Credential d.Credential `json:"credential"`
	Token      string       `json:"token"`
}

// New constructs account-bound MCP credential operations.
func New(repo Repository) *Service { return &Service{repo: repo, now: time.Now} }

// tokenHash computes the only credential representation persisted in storage.
func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Create issues a revocable ninety-day credential and returns its secret once.
func (s *Service) Create(ctx context.Context, owner, name string) (Created, error) {
	name = strings.TrimSpace(name)
	if strings.TrimSpace(owner) == "" {
		return Created{}, d.ErrUnauthorized
	}
	if name == "" || utf8.RuneCountInString(name) > 80 {
		return Created{}, d.ErrInvalid
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return Created{}, err
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return Created{}, err
	}
	token := "fl_mcp_" + hex.EncodeToString(secret[:])
	now := s.now().UTC()
	c := d.Credential{ID: hex.EncodeToString(id[:]), Name: name, Owner: owner, Hash: tokenHash(token), CreatedAt: now, ExpiresAt: now.Add(90 * 24 * time.Hour)}
	if err := s.repo.Create(ctx, c); err != nil {
		return Created{}, err
	}
	c.Hash, c.Owner = "", ""
	return Created{Credential: c, Token: token}, nil
}

// List returns metadata for the current account's nonrevoked credentials.
func (s *Service) List(ctx context.Context, owner string) ([]d.Credential, error) {
	return s.repo.List(ctx, owner)
}

// Authenticate resolves a bearer secret to its stored account identity.
func (s *Service) Authenticate(ctx context.Context, token string) (string, error) {
	if len(token) != 71 || !strings.HasPrefix(token, "fl_mcp_") {
		return "", d.ErrUnauthorized
	}
	c, err := s.repo.Lookup(ctx, tokenHash(token))
	if err != nil {
		return "", err
	}
	if c.Owner == "" || !s.now().Before(c.ExpiresAt) {
		return "", d.ErrUnauthorized
	}
	return c.Owner, nil
}

// Revoke disables a credential only within the authenticated account.
func (s *Service) Revoke(ctx context.Context, owner, id string) error {
	return s.repo.Revoke(ctx, owner, id)
}
