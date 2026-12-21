package app

import (
	"github.com/gin-gonic/gin"
	"net/http"
	d "server-greate/internal/domain/runtime"

	"time"
)

// runtimeRoutes registers durable conversation and validation task resources.
func (h handlers) runtimeRoutes(api *gin.RouterGroup) {
	api.POST("/projects/:id/conversations", h.createConversation)
	api.GET("/projects/:id/conversations", h.conversations)
	api.GET("/projects/:id/conversations/:conversationId/messages", h.messages)
	api.POST("/projects/:id/conversations/:conversationId/messages", h.sendMessage)
	api.POST("/projects/:id/conversations/:conversationId/restorations", h.restoreConversation)
	api.GET("/projects/:id/jobs", h.jobs)
	api.GET("/projects/:id/jobs/:jobId", h.job)
	api.GET("/projects/:id/jobs/:jobId/progress", h.progress)
	api.GET("/projects/:id/jobs/:jobId/progress/stream", h.progressStream)
	api.POST("/projects/:id/jobs/:jobId/cancellations", h.cancelJob)
	api.POST("/projects/:id/generation-runs", h.generate)
	api.GET("/projects/:id/generation-runs", h.jobs)
	api.GET("/projects/:id/generation-runs/:jobId", h.job)
	api.GET("/projects/:id/generation-runs/:jobId/file", h.generationFile)
	api.POST("/projects/:id/generation-runs/:jobId/cancellations", h.cancelJob)
	api.POST("/projects/:id/generation-runs/:jobId/retries", h.retryJob)
	api.GET("/projects/:id/art-assets/selections", h.assetSelections)
	api.GET("/projects/:id/art-assets/images", h.assetLinks)
	api.PUT("/projects/:id/art-assets/images/:jobId", h.markAssetImage)
	api.DELETE("/projects/:id/art-assets/images/:jobId", h.unmarkAssetImage)
	api.POST("/projects/:id/art-assets/:assetId/versions", h.generateAssetVersion)
	api.PUT("/projects/:id/art-assets/:assetId/selection", h.selectAssetImage)
	api.POST("/projects/:id/storyboard-images/:jobId/versions", h.generateShotVersion)
}

// assetLinks lists image prompts already associated with reusable assets.
func (h handlers) assetLinks(c *gin.Context) {
	items, err := h.deps.Runtime.AssetLinks(c.Request.Context(), owner(c), c.Param("id"))
	if err != nil {
		failure(c, err)
		return
	}
	respond(c, 200, gin.H{"items": items}, "success")
}

// markAssetImage adds an existing generated image to the art asset catalog.
func (h handlers) markAssetImage(c *gin.Context) {
	var input struct {
		Kind string `json:"kind"`
		Name string `json:"name"`
	}
	if !decode(c, &input) {
		return
	}
	link, err := h.deps.Runtime.MarkAssetImage(c.Request.Context(), owner(c), c.Param("id"), c.Param("jobId"), input.Kind, input.Name)
	if err != nil {
		failure(c, err)
		return
	}
	respond(c, 200, gin.H{"asset": link}, "success")
}

// unmarkAssetImage removes an image from the art asset catalog while retaining its task.
func (h handlers) unmarkAssetImage(c *gin.Context) {
	if err := h.deps.Runtime.UnmarkAssetImage(c.Request.Context(), owner(c), c.Param("id"), c.Param("jobId")); err != nil {
		failure(c, err)
		return
	}
	respond(c, 200, gin.H{}, "success")
}

// generateShotVersion queues a replacement frame using a revised prompt.
func (h handlers) generateShotVersion(c *gin.Context) {
	var input struct {
		Prompt              string    `json:"prompt"`
		ReferenceAssetIDs   *[]string `json:"referenceAssetIds"`
		PreserveComposition bool      `json:"preserveComposition"`
	}
	if !decode(c, &input) {
		return
	}
	job, err := h.deps.Runtime.GenerateShotVersion(c.Request.Context(), owner(c), c.Param("id"), c.Param("jobId"), key(c), input.Prompt, input.ReferenceAssetIDs, input.PreserveComposition)
	if err != nil {
		failure(c, err)
		return
	}
	respond(c, 200, gin.H{"run": job, "runId": job.ID}, "success")
}

// assetSelections returns chosen art image versions for the active project revision.
func (h handlers) assetSelections(c *gin.Context) {
	items, err := h.deps.Runtime.AssetSelections(c.Request.Context(), owner(c), c.Param("id"))
	if err != nil {
		failure(c, err)
		return
	}
	respond(c, 200, gin.H{"items": items}, "success")
}

// generateAssetVersion queues a revised prompt under an existing art asset.
func (h handlers) generateAssetVersion(c *gin.Context) {
	var input struct {
		SourceImageID string `json:"sourceImageId"`
		Prompt        string `json:"prompt"`
	}
	if !decode(c, &input) {
		return
	}
	job, err := h.deps.Runtime.GenerateAssetVersion(c.Request.Context(), owner(c), c.Param("id"), c.Param("assetId"), input.SourceImageID, key(c), input.Prompt)
	if err != nil {
		failure(c, err)
		return
	}
	respond(c, 200, gin.H{"run": job, "runId": job.ID}, "success")
}

// selectAssetImage chooses an existing completed version of an art reference.
func (h handlers) selectAssetImage(c *gin.Context) {
	var input struct {
		ImageJobID string `json:"imageJobId"`
	}
	if !decode(c, &input) {
		return
	}
	if err := h.deps.Runtime.SelectAssetImage(c.Request.Context(), owner(c), c.Param("id"), c.Param("assetId"), input.ImageJobID); err != nil {
		failure(c, err)
		return
	}
	respond(c, 200, gin.H{}, "success")
}

// restoreConversation restores a project and conversation to the selected user message's checkpoint.
func (h handlers) restoreConversation(c *gin.Context) {
	var input struct {
		MessageID string `json:"messageId"`
	}
	if !decode(c, &input) {
		return
	}
	project, err := h.deps.Runtime.RestoreCheckpoint(c.Request.Context(), owner(c), c.Param("id"), c.Param("conversationId"), input.MessageID, key(c))
	if err != nil {
		failure(c, err)
		return
	}
	respond(c, 200, gin.H{"project": project}, "success")
}

// createConversation starts a persisted conversation within an owned project.
func (h handlers) createConversation(c *gin.Context) {
	v, e := h.deps.Runtime.CreateConversation(c.Request.Context(), owner(c), c.Param("id"))
	if e != nil {
		failure(c, e)
		return
	}
	respond(c, 200, gin.H{"conversation": v}, "success")
}

// conversations lists persisted conversations for page refresh recovery.
func (h handlers) conversations(c *gin.Context) {
	v, e := h.deps.Runtime.Conversations(c.Request.Context(), owner(c), c.Param("id"))
	if e != nil {
		failure(c, e)
		return
	}
	respond(c, 200, gin.H{"items": v}, "success")
}

// messages returns messages in the authorized project conversation.
func (h handlers) messages(c *gin.Context) {
	v, e := h.deps.Runtime.Messages(c.Request.Context(), owner(c), c.Param("id"), c.Param("conversationId"))
	if e != nil {
		failure(c, e)
		return
	}
	respond(c, 200, gin.H{"items": v}, "success")
}

// sendMessage queues a message for the independent Agent worker.
func (h handlers) sendMessage(c *gin.Context) {
	var input d.SendInput
	if !decode(c, &input) {
		return
	}
	v, e := h.deps.Runtime.Send(c.Request.Context(), owner(c), c.Param("id"), c.Param("conversationId"), key(c), input)
	if e != nil {
		failure(c, e)
		return
	}
	respond(c, 200, v, "success")
}

// jobs returns durable task states instead of simulated browser progress.
func (h handlers) jobs(c *gin.Context) {
	v, e := h.deps.Runtime.Jobs(c.Request.Context(), owner(c), c.Param("id"))
	if e != nil {
		failure(c, e)
		return
	}
	respond(c, 200, gin.H{"items": v}, "success")
}

// job resolves one owned durable task and its result.
func (h handlers) job(c *gin.Context) {
	v, e := h.deps.Runtime.Job(c.Request.Context(), owner(c), c.Param("id"), c.Param("jobId"))
	if e != nil {
		failure(c, e)
		return
	}
	respond(c, 200, gin.H{"job": v}, "success")
}

// progress returns the latest durable Agent milestones for a chat job.
func (h handlers) progress(c *gin.Context) {
	v, e := h.deps.Runtime.Progress(c.Request.Context(), owner(c), c.Param("id"), c.Param("jobId"))
	if e != nil {
		failure(c, e)
		return
	}
	respond(c, 200, v, "success")
}

// generate queues a validated text, image or video generation task.
func (h handlers) generate(c *gin.Context) {
	var input d.GenerationInput
	if !decode(c, &input) {
		return
	}
	v, e := h.deps.Runtime.Generate(c.Request.Context(), owner(c), c.Param("id"), key(c), input)
	if e != nil {
		failure(c, e)
		return
	}
	respond(c, 200, gin.H{"run": v, "runId": v.ID}, "success")
}

// generationFile streams authorized OSS content with video seek support.
func (h handlers) generationFile(c *gin.Context) {
	job, err := h.deps.Runtime.Job(c.Request.Context(), owner(c), c.Param("id"), c.Param("jobId"))
	if err != nil {
		failure(c, err)
		return
	}
	if h.deps.Artifacts == nil {
		respond(c, 500, gin.H{}, "媒体服务不可用")
		return
	}
	file, mediaType, err := h.deps.Artifacts.Open(c.Request.Context(), job)
	if err != nil {
		failure(c, err)
		return
	}
	defer file.Close()
	c.Header("Cache-Control", "private, no-store")
	c.Header("Content-Type", mediaType)
	name := job.ID + ".png"
	if job.Kind == d.Video {
		name = job.ID + ".mp4"
	}
	http.ServeContent(c.Writer, c.Request, name, time.Time{}, file)
}

// cancelJob requests cancellation through the runtime application service.
func (h handlers) cancelJob(c *gin.Context) {
	v, e := h.deps.Runtime.Cancel(c.Request.Context(), owner(c), c.Param("id"), c.Param("jobId"))
	if e != nil {
		failure(c, e)
		return
	}
	respond(c, 200, gin.H{"job": v}, "success")
}

// retryJob retries an eligible failed or cancelled task without duplicating a success.
func (h handlers) retryJob(c *gin.Context) {
	v, e := h.deps.Runtime.Retry(c.Request.Context(), owner(c), c.Param("id"), c.Param("jobId"))
	if e != nil {
		failure(c, e)
		return
	}
	respond(c, 200, gin.H{"job": v}, "success")
}
