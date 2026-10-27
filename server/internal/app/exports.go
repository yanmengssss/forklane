package app

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// createExport validates the requested revision and delegates single-file creation.
func (h handlers) createExport(c *gin.Context) {
	var input struct {
		RevisionID string `json:"revisionId"`
	}
	if !decode(c, &input) {
		return
	}
	if h.deps.Exports == nil {
		respond(c, 500, gin.H{}, "导出服务不可用")
		return
	}
	result, err := h.deps.Exports.Create(c.Request.Context(), owner(c), c.Param("id"), input.RevisionID)
	if err != nil {
		failure(c, err)
		return
	}
	respond(c, 200, gin.H{"export": result}, "success")
}

// exportFile streams an authorized immutable HTML for viewing or download.
func (h handlers) exportFile(c *gin.Context) {
	if h.deps.Exports == nil {
		respond(c, 500, gin.H{}, "导出服务不可用")
		return
	}
	file, err := h.deps.Exports.Open(c.Request.Context(), owner(c), c.Param("id"), c.Param("exportId"))
	if err != nil {
		failure(c, err)
		return
	}
	defer file.Close()
	c.Header("Content-Type", "text/html; charset=utf-8")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, no-store")
	if c.Query("download") == "1" {
		c.Header("Content-Disposition", `attachment; filename="forklane.html"`)
	}
	http.ServeContent(c.Writer, c.Request, "forklane.html", time.Time{}, file)
}
