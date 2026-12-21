package app

import (
	"github.com/gin-gonic/gin"
	"server-greate/internal/service/mediaimport"
)

// importMedia validates external media before attaching its completed record to an owned project.
func (h handlers) importMedia(c *gin.Context) {
	var input mediaimport.Input
	if !decode(c, &input) {
		return
	}
	job, err := h.deps.MediaImport.Import(c.Request.Context(), owner(c), c.Param("id"), key(c), input)
	if err != nil {
		failure(c, err)
		return
	}
	respond(c, 200, gin.H{"job": job}, "success")
}
