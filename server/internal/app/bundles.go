package app

import (
	"github.com/gin-gonic/gin"
	d "server-greate/internal/domain/bundle"
)

// exportBundle returns editable content and embedded generated media for portable backup.
func (h handlers) exportBundle(c *gin.Context) {
	if revision := c.Query("revisionId"); revision != "" {
		p, err := h.deps.Projects.Get(c.Request.Context(), owner(c), c.Param("id"))
		if err != nil {
			failure(c, err)
			return
		}
		if p.RevisionID != revision {
			respond(c, 400, gin.H{"reason": "revision_conflict"}, "作品版本已变化，请重新导出")
			return
		}
	}
	item, err := h.deps.Bundles.Export(c.Request.Context(), owner(c), c.Param("id"))
	if err != nil {
		failure(c, err)
		return
	}
	if revision := c.Query("revisionId"); revision != "" && item.RevisionID != revision {
		respond(c, 400, gin.H{"reason": "revision_conflict"}, "作品版本已变化，请重新导出")
		return
	}
	respond(c, 200, gin.H{"bundle": item}, "success")
}

// importBundle validates an uploaded project bundle before creating a separate owned project.
func (h handlers) importBundle(c *gin.Context) {
	var input struct {
		Bundle d.Bundle `json:"bundle"`
	}
	if !decode(c, &input) {
		return
	}
	p, err := h.deps.Bundles.Import(c.Request.Context(), owner(c), key(c), input.Bundle)
	if err != nil {
		failure(c, err)
		return
	}
	respond(c, 200, gin.H{"project": p}, "success")
}
