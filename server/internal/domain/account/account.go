package account

import (
	"errors"
	"net/mail"
	"strings"
	"unicode/utf8"
)

var (
	ErrInvalid      = errors.New("请输入有效的邮箱和密码")
	ErrPassword     = errors.New("密码至少 8 个字符，最多 72 字节")
	ErrUnauthorized = errors.New("invalid credentials or session")
	ErrExists       = errors.New("邮箱或用户 ID 已存在")
	ErrNotFound     = errors.New("账号不存在")
)

type User struct {
	UserID string `json:"userId"`
	Name   string `json:"name"`
	Email  string `json:"email"`
}

type Account struct {
	User
	PasswordHash string `json:"-"`
	Version      int64  `json:"-"`
}

// NormalizeEmail returns the unique login key and rejects display-name addresses.
func NormalizeEmail(input string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(input))
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > 254 {
		return "", ErrInvalid
	}
	return email, nil
}

// ValidatePassword applies the issuance policy and bcrypt's byte limit without trimming the secret.
func ValidatePassword(password string) error {
	if !utf8.ValidString(password) || utf8.RuneCountInString(password) < 8 || len(password) > 72 || strings.TrimSpace(password) == "" || strings.ContainsAny(password, "\r\n") {
		return ErrPassword
	}
	return nil
}
