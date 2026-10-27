package auth

import (
	"context"
	"errors"
	"strings"
)

var ErrInvalid = errors.New("email and password are required")
var ErrUnauthorized = errors.New("invalid user session")
var ErrUnavailable = errors.New("user service unavailable")

type User struct {
	UserID string `json:"userId"`
	Name   string `json:"name"`
	Email  string `json:"email"`
}
type Session struct {
	Token     string `json:"token"`
	ExpiresIn int    `json:"expiresIn"`
}
type Users interface {
	Login(context.Context, string, string) (Session, error)
	ExchangeCode(context.Context, string) (Session, error)
	User(context.Context, string) (User, error)
	Logout(context.Context, string) error
}
type Service struct{ users Users }

// New binds authentication use cases to the central user service.
func New(users Users) *Service { return &Service{users: users} }

// Login validates credentials and confirms the returned token's owner.
func (s *Service) Login(ctx context.Context, email, password string) (Session, User, error) {
	if strings.TrimSpace(email) == "" || password == "" {
		return Session{}, User{}, ErrInvalid
	}
	session, err := s.users.Login(ctx, strings.TrimSpace(email), password)
	if err != nil {
		return Session{}, User{}, err
	}
	if session.Token == "" || session.ExpiresIn <= 0 {
		return Session{}, User{}, ErrUnavailable
	}
	user, err := s.users.User(ctx, session.Token)
	return session, user, err
}

// ExchangeCode redeems a one-time central login code and confirms its user.
func (s *Service) ExchangeCode(ctx context.Context, code string) (Session, User, error) {
	if strings.TrimSpace(code) == "" {
		return Session{}, User{}, ErrInvalid
	}
	session, err := s.users.ExchangeCode(ctx, strings.TrimSpace(code))
	if err != nil {
		return Session{}, User{}, err
	}
	if session.Token == "" {
		return Session{}, User{}, ErrUnavailable
	}
	user, err := s.users.User(ctx, session.Token)
	return session, user, err
}

// User verifies the cookie token and returns its owner.
func (s *Service) User(ctx context.Context, token string) (User, error) {
	return s.users.User(ctx, token)
}

// Logout revokes the current central session.
func (s *Service) Logout(ctx context.Context, token string) error { return s.users.Logout(ctx, token) }
