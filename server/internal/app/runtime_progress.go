package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	d "server-greate/internal/domain/runtime"
)

// progressStream sends durable Agent milestones as they appear until the job ends.
func (h handlers) progressStream(c *gin.Context) {
	projectID, jobID, userID := c.Param("id"), c.Param("jobId"), owner(c)
	snapshot, err := h.deps.Runtime.Progress(c.Request.Context(), userID, projectID, jobID)
	if err != nil {
		failure(c, err)
		return
	}
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		respond(c, 500, gin.H{}, "进度流不可用")
		return
	}
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)
	last := ""
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		encoded, marshalErr := json.Marshal(snapshot)
		if marshalErr != nil {
			return
		}
		if string(encoded) != last {
			if _, writeErr := fmt.Fprintf(c.Writer, "event: progress\ndata: %s\n\n", encoded); writeErr != nil {
				return
			}
			flusher.Flush()
			last = string(encoded)
		}
		if snapshot.Status == d.Succeeded || snapshot.Status == d.Failed || snapshot.Status == d.Cancelled {
			return
		}
		select {
		case <-c.Request.Context().Done():
			return
		case <-ticker.C:
		}
		snapshot, err = h.deps.Runtime.Progress(c.Request.Context(), userID, projectID, jobID)
		if err != nil {
			return
		}
	}
}
