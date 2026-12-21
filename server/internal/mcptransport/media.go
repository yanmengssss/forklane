package mcptransport

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	d "server-greate/internal/domain/runtime"
)

type jobInput struct {
	ProjectID string `json:"projectId"`
	JobID     string `json:"jobId"`
}
type imageInput struct {
	RulesVersion         string   `json:"rulesVersion,omitempty"`
	ProjectID            string   `json:"projectId"`
	InputRevisionID      string   `json:"inputRevisionId"`
	IdempotencyKey       string   `json:"idempotencyKey"`
	Prompt               string   `json:"prompt"`
	SourceDeliverableID  string   `json:"sourceDeliverableId,omitempty"`
	SourceMediaID        string   `json:"sourceMediaId,omitempty"`
	AssetID              string   `json:"assetId,omitempty"`
	AssetKind            string   `json:"assetKind,omitempty"`
	AssetName            string   `json:"assetName,omitempty"`
	NodeID               string   `json:"nodeId,omitempty"`
	ShotID               string   `json:"shotId,omitempty"`
	BatchID              string   `json:"batchId,omitempty"`
	Subtitle             string   `json:"subtitle,omitempty"`
	DurationSeconds      int      `json:"durationSeconds,omitempty"`
	PreserveComposition  bool     `json:"preserveComposition,omitempty"`
	ReferenceAssetIDs    []string `json:"referenceAssetIds,omitempty"`
	ReferenceImageJobIDs []string `json:"referenceImageJobIds,omitempty"`
}
type videoInput struct {
	RulesVersion    string         `json:"rulesVersion,omitempty"`
	ProjectID       string         `json:"projectId"`
	InputRevisionID string         `json:"inputRevisionId"`
	IdempotencyKey  string         `json:"idempotencyKey"`
	NodeID          string         `json:"nodeId"`
	ImageJobIDs     []string       `json:"imageJobIds"`
	SecondsPerImage int            `json:"secondsPerImage"`
	Frames          []d.VideoFrame `json:"frames,omitempty"`
	Audio           *d.VideoAudio  `json:"audio,omitempty"`
}
type selectionInput struct {
	ProjectID  string `json:"projectId"`
	AssetID    string `json:"assetId"`
	ImageJobID string `json:"imageJobId"`
}

// registerMedia exposes asynchronous media production without an internal conversation.
func registerMedia(s *mcp.Server, deps Dependencies) {
	addTool(s, "list_project_media", "List effective project media including inherited assets and outdated flags after story edits.", true, func(ctx context.Context, owner string, in projectInput) (map[string]any, error) {
		items, err := deps.Runtime.ProjectMedia(ctx, owner, in.ProjectID)
		for i := range items {
			items[i] = safeJob(items[i])
		}
		return map[string]any{"items": items}, err
	})
	addTool(s, "list_jobs", "List durable project jobs; success is required before using a generated file.", true, func(ctx context.Context, owner string, in projectInput) (map[string]any, error) {
		items, err := deps.Runtime.Jobs(ctx, owner, in.ProjectID)
		for i := range items {
			items[i] = safeJob(items[i])
		}
		return map[string]any{"items": items}, err
	})
	addTool(s, "get_job", "Read a durable job status; queued or running does not mean a generated file is ready.", true, func(ctx context.Context, owner string, in jobInput) (map[string]any, error) {
		job, err := deps.Runtime.Job(ctx, owner, in.ProjectID, in.JobID)
		return map[string]any{"job": safeJob(job)}, err
	})
	addTool(s, "cancel_job", "Request cancellation of an unfinished durable job.", false, func(ctx context.Context, owner string, in jobInput) (map[string]any, error) {
		job, err := deps.Runtime.Cancel(ctx, owner, in.ProjectID, in.JobID)
		return map[string]any{"job": safeJob(job)}, err
	})
	addTool(s, "retry_job", "Retry a failed or cancelled job, preserving its durable identity.", false, func(ctx context.Context, owner string, in jobInput) (map[string]any, error) {
		job, err := deps.Runtime.Retry(ctx, owner, in.ProjectID, in.JobID)
		return map[string]any{"job": safeJob(job)}, err
	})
	addTool(s, "generate_image", "Before writing prompts read asset-generation for assets or storyboarding for node images and pass rulesVersion. Queue at inputRevisionId with sourceDeliverableId for assets or shots, stable assetId/shotId and batchId. Returns a job.", false, func(ctx context.Context, owner string, in imageInput) (map[string]any, error) {
		if err := validKey(in.IdempotencyKey); err != nil {
			return nil, err
		}
		if in.InputRevisionID == "" {
			return nil, d.Fail("invalid", "inputRevisionId is required")
		}
		kind := "asset-generation"
		if in.NodeID != "" || in.ShotID != "" {
			kind = "storyboarding"
		}
		if err := deps.requireRules(ctx, kind, in.RulesVersion); err != nil {
			return nil, err
		}
		job, err := deps.Runtime.Generate(ctx, owner, in.ProjectID, in.IdempotencyKey, d.GenerationInput{Mode: d.Image, InputRevisionID: in.InputRevisionID, Prompt: in.Prompt, PreserveComposition: in.PreserveComposition, SourceDeliverableID: in.SourceDeliverableID, SourceMediaID: in.SourceMediaID, AssetID: in.AssetID, AssetKind: in.AssetKind, AssetName: in.AssetName, NodeID: in.NodeID, ShotID: in.ShotID, BatchID: in.BatchID, Subtitle: in.Subtitle, DurationSeconds: in.DurationSeconds, ReferenceAssetIDs: in.ReferenceAssetIDs, ReferenceImageJobIDs: in.ReferenceImageJobIDs})
		return map[string]any{"job": safeJob(job)}, err
	})
	addTool(s, "render_node_video", "Read video-production before planning and pass rulesVersion. Queue a still-image video from completed shots in exact order with per-frame subtitles and durations.", false, func(ctx context.Context, owner string, in videoInput) (map[string]any, error) {
		if err := validKey(in.IdempotencyKey); err != nil {
			return nil, err
		}
		if in.InputRevisionID == "" || in.NodeID == "" {
			return nil, d.Fail("invalid", "inputRevisionId and nodeId are required")
		}
		if err := deps.requireRules(ctx, "video-production", in.RulesVersion); err != nil {
			return nil, err
		}
		job, err := deps.Runtime.Generate(ctx, owner, in.ProjectID, in.IdempotencyKey, d.GenerationInput{Mode: d.Video, InputRevisionID: in.InputRevisionID, NodeID: in.NodeID, ImageJobIDs: in.ImageJobIDs, SecondsPerImage: in.SecondsPerImage, Frames: in.Frames, Audio: in.Audio})
		return map[string]any{"job": safeJob(job)}, err
	})
	addTool(s, "list_assets", "List saved reusable art images and the currently selected image for each asset.", true, func(ctx context.Context, owner string, in projectInput) (map[string]any, error) {
		items, err := deps.Runtime.AssetLinks(ctx, owner, in.ProjectID)
		if err != nil {
			return nil, err
		}
		selected, err := deps.Runtime.AssetSelections(ctx, owner, in.ProjectID)
		return map[string]any{"items": items, "selections": selected}, err
	})
	addTool(s, "select_asset_version", "Select an owned completed image for a reusable art asset.", false, func(ctx context.Context, owner string, in selectionInput) (map[string]any, error) {
		err := deps.Runtime.SelectAssetImage(ctx, owner, in.ProjectID, in.AssetID, in.ImageJobID)
		return map[string]any{"assetId": in.AssetID, "imageJobId": in.ImageJobID}, err
	})
}

// safeJob omits raw internal failure details from model-visible task data.
func safeJob(job d.Job) d.Job {
	if job.Error != "" {
		job.Error = "任务执行失败，可在任务中心检查并重试"
	}
	return job
}
