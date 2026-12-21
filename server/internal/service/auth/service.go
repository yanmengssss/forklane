package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	d "server-greate/internal/domain/account"
)

const sessionSeconds = 30 * 24 * 60 * 60

type Session struct {
	Token     string `json:"-"`
	ExpiresIn int
}

type Repository interface {
	CreateAccount(context.Context, d.Account) error
	ResetPassword(context.Context, string, string) error
	FindAccount(context.Context, string) (d.Account, error)
	CreateSession(context.Context, string, int64, []byte, int) error
	SessionUser(context.Context, []byte) (d.User, error)
	DeleteSession(context.Context, []byte) error
}

type Service struct{ repo Repository }

// New connects browser authentication and administrative issuance to the same account store.
func New(repo Repository) *Service { return &Service{repo: repo} }

// Issue creates an account for an administrator, optionally preserving an existing project owner.
func (s *Service) Issue(ctx context.Context, user d.User, password string) error {
	email, err := d.NormalizeEmail(user.Email)
	if err != nil {
		return err
	}
	user.Email = email
	user.UserID = strings.TrimSpace(user.UserID)
	if user.UserID == "" {
		user.UserID = uuid.NewString()
	}
	user.Name = strings.TrimSpace(user.Name)
	if user.Name == "" {
		user.Name = email
	}
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	return s.repo.CreateAccount(ctx, d.Account{User: user, PasswordHash: hash})
}

// ResetPassword changes the password and invalidates earlier browser sessions.
func (s *Service) ResetPassword(ctx context.Context, email, password string) error {
	email, err := d.NormalizeEmail(email)
	if err != nil {
		return err
	}
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	return s.repo.ResetPassword(ctx, email, hash)
}

// hashPassword validates a new password and generates an independently salted digest.
func hashPassword(password string) (string, error) {
	if err := d.ValidatePassword(password); err != nil {
		return "", err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

// Login verifies local credentials and creates a fresh independent session for this browser.
func (s *Service) Login(ctx context.Context, email, password string) (Session, d.User, error) {
	email, err := d.NormalizeEmail(email)
	if err != nil || password == "" {
		return Session{}, d.User{}, d.ErrInvalid
	}
	if len(password) > 72 {
		return Session{}, d.User{}, d.ErrUnauthorized
	}
	account, err := s.repo.FindAccount(ctx, email)
	if errors.Is(err, d.ErrNotFound) {
		// Keep the work for unknown addresses comparable to a failed password check.
		_, _ = bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		return Session{}, d.User{}, d.ErrUnauthorized
	}
	if err != nil {
		return Session{}, d.User{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(account.PasswordHash), []byte(password)) != nil {
		return Session{}, d.User{}, d.ErrUnauthorized
	}
	var secret [32]byte
	if _, err = rand.Read(secret[:]); err != nil {
		return Session{}, d.User{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(secret[:])
	if err = s.repo.CreateSession(ctx, account.UserID, account.Version, tokenHash(token), sessionSeconds); err != nil {
		return Session{}, d.User{}, err
	}
	return Session{Token: token, ExpiresIn: sessionSeconds}, account.User, nil
}

// tokenHash produces the only session identifier stored in PostgreSQL.
func tokenHash(token string) []byte {
	hash := sha256.Sum256([]byte(token))
	return hash[:]
}

// User verifies a browser token against the current account version and expiry.
func (s *Service) User(ctx context.Context, token string) (d.User, error) {
	if len(token) != base64.RawURLEncoding.EncodedLen(32) {
		return d.User{}, d.ErrUnauthorized
	}
	return s.repo.SessionUser(ctx, tokenHash(token))
}

// Logout revokes only the session presented by the current browser.
func (s *Service) Logout(ctx context.Context, token string) error {
	return s.repo.DeleteSession(ctx, tokenHash(token))
}
