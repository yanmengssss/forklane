package app

import (
	"github.com/gin-gonic/gin"
	"server-greate/internal/service/workspace"
)

// revisions exposes the current user's content checkpoints for a project.
func (h handlers) revisions(c *gin.Context) {
	items, err := h.deps.Projects.Revisions(c.Request.Context(), owner(c), c.Param("id"))
	if err != nil {
		failure(c, err)
		return
	}
	respond(c, 200, gin.H{"items": items}, "success")
}

// restoreRevision restores historical content as a new version without rewinding canvas layout.
func (h handlers) restoreRevision(c *gin.Context) {
	var input workspace.RestoreInput
	if !decode(c, &input) {
		return
	}
	project, err := h.deps.Projects.Restore(c.Request.Context(), owner(c), c.Param("id"), key(c), input)
	if err != nil {
		failure(c, err)
		return
	}
	respond(c, 200, gin.H{"project": project}, "success")
}
