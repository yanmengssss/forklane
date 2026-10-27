package app

import (
	"github.com/gin-gonic/gin"
	workspace "server-greate/internal/service/workspace"
	"strconv"
)

// createProject validates the request shape and delegates persistent project creation.
func (h handlers) createProject(c *gin.Context) {
	var input workspace.CreateInput
	if !decode(c, &input) {
		return
	}
	p, e := h.deps.Projects.Create(c.Request.Context(), owner(c), key(c), input)
	if e != nil {
		failure(c, e)
		return
	}
	respond(c, 200, gin.H{"project": p}, "success")
}

// listProjects lists projects belonging to the trusted local identity.
func (h handlers) listProjects(c *gin.Context) {
	items, e := h.deps.Projects.List(c.Request.Context(), owner(c))
	if e != nil {
		failure(c, e)
		return
	}
	respond(c, 200, gin.H{"items": items}, "success")
}

// getProject returns a coherent project snapshot and its version metadata.
func (h handlers) getProject(c *gin.Context) {
	p, e := h.deps.Projects.Get(c.Request.Context(), owner(c), c.Param("id"))
	if e != nil {
		failure(c, e)
		return
	}
	respond(c, 200, gin.H{"project": p}, "success")
}

// changeProject delegates an explicit replacement document guarded by its base revision.
func (h handlers) changeProject(c *gin.Context) {
	var input workspace.ChangeInput
	if !decode(c, &input) {
		return
	}
	p, e := h.deps.Projects.Change(c.Request.Context(), owner(c), c.Param("id"), key(c), input)
	if e != nil {
		failure(c, e)
		return
	}
	respond(c, 200, gin.H{"project": p}, "success")
}

// layoutProject saves layout independently of the story revision.
func (h handlers) layoutProject(c *gin.Context) {
	var input workspace.LayoutInput
	if !decode(c, &input) {
		return
	}
	p, e := h.deps.Projects.Layout(c.Request.Context(), owner(c), c.Param("id"), key(c), input)
	if e != nil {
		failure(c, e)
		return
	}
	respond(c, 200, gin.H{"project": p}, "success")
}

// deleteProject soft-deletes a project through its application service.
func (h handlers) deleteProject(c *gin.Context) {
	if e := h.deps.Projects.Delete(c.Request.Context(), owner(c), c.Param("id")); e != nil {
		failure(c, e)
		return
	}
	respond(c, 200, gin.H{}, "success")
}

// revision returns an owned historical content snapshot.
func (h handlers) revision(c *gin.Context) {
	p, e := h.deps.Projects.Revision(c.Request.Context(), owner(c), c.Param("id"), c.Param("revisionId"))
	if e != nil {
		failure(c, e)
		return
	}
	respond(c, 200, gin.H{"project": p}, "success")
}

// validateProject validates a requested immutable revision or the current head.
func (h handlers) validateProject(c *gin.Context) {
	var input struct {
		RevisionID string `json:"revisionId"`
	}
	if !decode(c, &input) {
		return
	}
	v, e := h.deps.Projects.Validate(c.Request.Context(), owner(c), c.Param("id"), input.RevisionID)
	if e != nil {
		failure(c, e)
		return
	}
	respond(c, 200, gin.H{"validation": v}, "success")
}

// events parses bounded event pagination before delegating the snapshot query.
func (h handlers) events(c *gin.Context) {
	after, e := strconv.ParseInt(c.DefaultQuery("after", "0"), 10, 64)
	if e != nil {
		respond(c, 400, gin.H{}, "after 格式错误")
		return
	}
	limit, e := strconv.Atoi(c.DefaultQuery("limit", "100"))
	if e != nil {
		respond(c, 400, gin.H{}, "limit 格式错误")
		return
	}
	page, e := h.deps.Projects.Events(c.Request.Context(), owner(c), c.Param("id"), after, limit)
	if e != nil {
		failure(c, e)
		return
	}
	respond(c, 200, page, "success")
}
