package app

import (
	"github.com/gin-gonic/gin"
	d "server-greate/internal/domain/runtime"
)

// timeline reads or replaces the authenticated editor's versioned node draft.
func (h handlers) timeline(c *gin.Context) {
	var update *d.Timeline
	if c.Request.Method == "PUT" {
		update = &d.Timeline{}
		if !decode(c, update) {
			return
		}
	}
	t, err := h.deps.Runtime.Timeline(c.Request.Context(), owner(c), c.Param("id"), c.Param("revisionId"), c.Param("nodeId"), update)
	if err != nil {
		failure(c, err)
		return
	}
	if update != nil {
		respond(c, 200, gin.H{"version": t.Version}, "success")
		return
	}
	respond(c, 200, t, "success")
}
