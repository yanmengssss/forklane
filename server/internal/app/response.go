package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"io"
	rd "server-greate/internal/domain/runtime"
	wd "server-greate/internal/domain/workspace"
	"server-greate/internal/service/media"
)

// respond sends the agreed JSON envelope with an object payload and matching HTTP status.
func respond(c *gin.Context, status int, data any, msg string) {
	if data == nil {
		data = gin.H{}
	}
	c.JSON(status, gin.H{"code": status, "data": data, "msg": msg})
}

// failure maps expected service errors at the transport boundary without leaking internal errors.
func failure(c *gin.Context, err error) {
	switch {
	case errors.Is(err, media.ErrNotMigrated):
		respond(c, 404, gin.H{"reason": "not_migrated"}, "历史媒体尚未迁移到 OSS")
		return
	case errors.Is(err, media.ErrObjectMissing):
		respond(c, 404, gin.H{"reason": "missing_asset"}, "OSS 媒体不存在")
		return
	case errors.Is(err, media.ErrUnavailable), errors.Is(err, media.ErrIntegrity):
		respond(c, 500, gin.H{}, "OSS 存储或文件校验失败")
		return
	}
	var w *wd.Error
	if errors.As(err, &w) {
		status := 400
		if w.Reason == "not_found" {
			status = 404
		}
		respond(c, status, w, w.Message)
		return
	}
	var r *rd.Error
	if errors.As(err, &r) {
		status := 400
		if r.Reason == "not_found" {
			status = 404
		}
		respond(c, status, gin.H{"reason": r.Reason}, r.Message)
		return
	}
	respond(c, 500, gin.H{}, "服务器内部错误")
}

// decode accepts a single JSON object and rejects malformed or trailing payloads.
func decode(c *gin.Context, target any) bool {
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		respond(c, 400, gin.H{}, "请求体过大或读取失败")
		return false
	}
	body = bytes.TrimSpace(body)
	if len(body) == 0 || body[0] != '{' {
		respond(c, 400, gin.H{}, "请求体必须是 JSON 对象")
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		respond(c, 400, gin.H{}, "请求体格式不正确")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		respond(c, 400, gin.H{}, "请求体只能包含一个 JSON 对象")
		return false
	}
	if len(key(c)) > 128 {
		respond(c, 400, gin.H{}, "幂等键过长")
		return false
	}
	return true
}
