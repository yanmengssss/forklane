package app

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"server-greate/internal/service/media"
)

// ImageUploadToken returns a short lived OSS upload credential.
func (h handlers) imageUploadToken(c *gin.Context) {
	if h.deps.Media == nil {
		respond(c, 500, gin.H{}, "图片存储未配置")
		return
	}
	ticket, err := h.deps.Media.UploadToken(c.Request.Context(), owner(c), c.Query("ext"))
	if err != nil {
		imageFailure(c, err)
		return
	}
	respond(c, 200, gin.H{"upload": ticket}, "success")
}

// RegisterImage confirms an OSS upload and returns its resolved URL.
func (h handlers) registerImage(c *gin.Context) {
	var input struct {
		Key string `json:"key"`
	}
	if !decode(c, &input) {
		return
	}
	if h.deps.Media == nil {
		respond(c, 500, gin.H{}, "图片存储未配置")
		return
	}
	image, err := h.deps.Media.Register(c.Request.Context(), owner(c), input.Key)
	if err != nil {
		imageFailure(c, err)
		return
	}
	respond(c, 200, gin.H{"image": image}, "success")
}

// ResolveImage returns an owned image's current OSS URL.
func (h handlers) resolveImage(c *gin.Context) {
	if h.deps.Media == nil {
		respond(c, 500, gin.H{}, "图片存储未配置")
		return
	}
	image, err := h.deps.Media.Resolve(c.Request.Context(), owner(c), c.Query("key"))
	if err != nil {
		imageFailure(c, err)
		return
	}
	respond(c, 200, gin.H{"image": image}, "success")
}

// ImageFailure maps image validation and storage errors to the API envelope.
func imageFailure(c *gin.Context, err error) {
	if errors.Is(err, media.ErrInvalid) {
		respond(c, 400, gin.H{}, "图片参数不正确")
		return
	}
	if errors.Is(err, media.ErrObjectMissing) {
		failure(c, err)
		return
	}
	respond(c, 500, gin.H{}, "图片存储暂不可用")
}

// imageFile streams a verified browser upload without exposing the bucket's signed URL.
func (h handlers) imageFile(c *gin.Context) {
	if h.deps.Media == nil {
		imageFailure(c, media.ErrUnavailable)
		return
	}
	file, mime, err := h.deps.Media.Open(c.Request.Context(), owner(c), c.Query("key"))
	if err != nil {
		imageFailure(c, err)
		return
	}
	defer file.Close()
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Type", mime)
	http.ServeContent(c.Writer, c.Request, "image", time.Time{}, file)
}
