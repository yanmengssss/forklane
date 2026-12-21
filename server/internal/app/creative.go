package app

import (
	"github.com/gin-gonic/gin"
	"server-greate/internal/service/creative"
)

// deliverables returns stored creative documents without coupling them to chat history.
func (h handlers) deliverables(c *gin.Context) {
	items, err := h.deps.Creative.List(c.Request.Context(), owner(c), c.Param("id"))
	if err != nil {
		failure(c, err)
		return
	}
	respond(c, 200, gin.H{"items": items}, "success")
}

// saveDeliverable persists externally authored creative content against an explicit revision.
func (h handlers) saveDeliverable(c *gin.Context) {
	var input creative.SaveInput
	if !decode(c, &input) {
		return
	}
	item, err := h.deps.Creative.Save(c.Request.Context(), owner(c), c.Param("id"), key(c), input)
	if err != nil {
		failure(c, err)
		return
	}
	respond(c, 200, gin.H{"deliverable": item}, "success")
}

// getDeliverable loads one immutable creative document in the authenticated project scope.
func (h handlers) getDeliverable(c *gin.Context) {
	item, err := h.deps.Creative.Get(c.Request.Context(), owner(c), c.Param("id"), c.Param("deliverableId"))
	if err != nil {
		failure(c, err)
		return
	}
	respond(c, 200, gin.H{"deliverable": item}, "success")
}

// projectMedia lists usable media with explicit current-version relevance.
func (h handlers) projectMedia(c *gin.Context) {
	items, err := h.deps.Runtime.ProjectMedia(c.Request.Context(), owner(c), c.Param("id"))
	if err != nil {
		failure(c, err)
		return
	}
	respond(c, 200, gin.H{"items": items}, "success")
}
