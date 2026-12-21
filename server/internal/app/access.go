package app

import (
	"errors"

	"github.com/gin-gonic/gin"
	d "server-greate/internal/domain/access"
)

// accessRoutes exposes credential management only to authenticated browser sessions.
func (h handlers) accessRoutes(api *gin.RouterGroup) {
	api.GET("/mcp/tokens", h.listCredentials)
	api.POST("/mcp/tokens", h.createCredential)
	api.DELETE("/mcp/tokens/:tokenId", h.revokeCredential)
}

// listCredentials returns connection metadata without their bearer secrets.
func (h handlers) listCredentials(c *gin.Context) {
	items, err := h.deps.Access.List(c.Request.Context(), owner(c))
	if err != nil {
		failure(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	respond(c, 200, gin.H{"items": items}, "success")
}

// createCredential returns a new account-bound bearer token once.
func (h handlers) createCredential(c *gin.Context) {
	var input struct {
		Name string `json:"name"`
	}
	if !decode(c, &input) {
		return
	}
	result, err := h.deps.Access.Create(c.Request.Context(), owner(c), input.Name)
	if err != nil {
		if errors.Is(err, d.ErrInvalid) {
			respond(c, 400, nil, err.Error())
		} else {
			failure(c, err)
		}
		return
	}
	c.Header("Cache-Control", "no-store")
	respond(c, 200, result, "success")
}

// revokeCredential disables only the signed-in user's selected connection.
func (h handlers) revokeCredential(c *gin.Context) {
	if err := h.deps.Access.Revoke(c.Request.Context(), owner(c), c.Param("tokenId")); err != nil {
		if errors.Is(err, d.ErrNotFound) {
			respond(c, 404, nil, err.Error())
		} else {
			failure(c, err)
		}
		return
	}
	respond(c, 200, nil, "success")
}
