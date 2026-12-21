package app

import (
	"context"
	"github.com/gin-gonic/gin"
	"server-greate/internal/service/media"
)

type voiceDesigner interface {
	CosyVoiceConfigured() bool
	DesignVoice(context.Context, media.VoiceDesign) (media.DesignedVoice, error)
}

// designVoice binds one authenticated, explicit request to create a Bailian voice.
func (h handlers) designVoice(c *gin.Context) {
	svc, ok := h.deps.AudioPreview.(voiceDesigner)
	if !ok {
		failure(c, media.ErrUnavailable)
		return
	}
	var in media.VoiceDesign
	if !decode(c, &in) {
		return
	}
	out, err := svc.DesignVoice(c.Request.Context(), in)
	if err != nil {
		failure(c, err)
		return
	}
	respond(c, 200, out, "success")
}
