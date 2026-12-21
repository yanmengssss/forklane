package access

import (
	"errors"
	"time"
)

var ErrUnauthorized = errors.New("连接凭据无效或已过期")
var ErrInvalid = errors.New("连接名称不能为空且最多 80 个字符")
var ErrNotFound = errors.New("连接凭据不存在")

type Credential struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
	Owner     string    `json:"-"`
	Hash      string    `json:"-"`
}
