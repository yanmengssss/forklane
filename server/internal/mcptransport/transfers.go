package mcptransport

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	bd "server-greate/internal/domain/bundle"
	rd "server-greate/internal/domain/runtime"
	wd "server-greate/internal/domain/workspace"
	"server-greate/internal/service/mediaimport"
)

type exportInput struct {
	ProjectID  string `json:"projectId"`
	RevisionID string `json:"revisionId"`
	Format     string `json:"format"`
}
type importInput struct {
	IdempotencyKey string         `json:"idempotencyKey"`
	Bundle         map[string]any `json:"bundle"`
}
type registerInput struct {
	ProjectID      string             `json:"projectId"`
	IdempotencyKey string             `json:"idempotencyKey"`
	BaseRevisionID string             `json:"baseRevisionId"`
	Media          importedMediaInput `json:"media"`
	DataBase64     string             `json:"dataBase64"`
}

type importedMediaInput struct {
	Mode            string `json:"mode"`
	NodeID          string `json:"nodeId,omitempty"`
	ShotID          string `json:"shotId,omitempty"`
	BatchID         string `json:"batchId,omitempty"`
	AssetID         string `json:"assetId,omitempty"`
	AssetKind       string `json:"assetKind,omitempty"`
	AssetName       string `json:"assetName,omitempty"`
	Prompt          string `json:"prompt,omitempty"`
	Subtitle        string `json:"subtitle,omitempty"`
	DurationSeconds int    `json:"durationSeconds,omitempty"`
}

// registerTransfers exposes portable project transfers and uploaded media registration.
func registerTransfers(s *mcp.Server, deps Dependencies) {
	if deps.Bundles != nil {
		addTool(s, "export_project", "Export format=html as a frozen playable file, or format=bundle as an editable-project download URL generated when fetched. Fetch fileUrl using this connection's Bearer credential or a signed-in browser; it is not public.", false, func(ctx context.Context, owner string, in exportInput) (map[string]any, error) {
			if in.Format == "html" {
				if deps.Exports == nil {
					return nil, wd.Fail("unavailable", "HTML export is unavailable")
				}
				item, err := deps.Exports.Create(ctx, owner, in.ProjectID, in.RevisionID)
				return map[string]any{"export": item, "fileUrl": "/api/v1/projects/" + url.PathEscape(in.ProjectID) + "/exports/" + item.ID + "/file", "authentication": "bearer-or-browser-session"}, err
			}
			if in.Format != "bundle" {
				return nil, wd.Fail("invalid_input", "format must be html or bundle")
			}
			p, err := deps.Projects.Get(ctx, owner, in.ProjectID)
			if err != nil {
				return nil, err
			}
			if in.RevisionID == "" || p.RevisionID != in.RevisionID {
				return nil, wd.Fail("conflict", "revisionId must match the current saved revision")
			}
			return map[string]any{"fileUrl": "/api/v1/projects/" + url.PathEscape(p.ID) + "/bundle?revisionId=" + url.QueryEscape(p.RevisionID), "revisionId": p.RevisionID, "downloadRequired": true, "authentication": "bearer-or-browser-session"}, nil
		})
		addTool(s, "import_project", "Import a forklane-project bundle into a separate project. MCP requests are limited to 4 MiB; larger bundles must be POSTed to /api/v1/projects/import as {bundle:...} with Bearer and Idempotency-Key headers.", false, func(ctx context.Context, owner string, in importInput) (map[string]any, error) {
			if err := validKey(in.IdempotencyKey); err != nil {
				return nil, err
			}
			raw, _ := json.Marshal(in.Bundle)
			var input bd.Bundle
			if err := json.Unmarshal(raw, &input); err != nil {
				return nil, wd.Fail("invalid_input", "invalid project bundle")
			}
			p, err := deps.Bundles.Import(ctx, owner, in.IdempotencyKey, input)
			return map[string]any{"project": p}, err
		})
	}
	if deps.MediaImport != nil {
		addTool(s, "register_media", "Register base64 PNG/JPEG or MP4 bytes with a saved project and node/shot or art-asset association in media. MCP body limit is 4 MiB; larger files use POST /api/v1/projects/{projectId}/media-imports with Bearer and Idempotency-Key headers. Never pass a remote URL or local filesystem path as dataBase64.", false, func(ctx context.Context, owner string, in registerInput) (map[string]any, error) {
			if err := validKey(in.IdempotencyKey); err != nil {
				return nil, err
			}
			media := rd.GenerationInput{Mode: in.Media.Mode, NodeID: in.Media.NodeID, ShotID: in.Media.ShotID, BatchID: in.Media.BatchID, AssetID: in.Media.AssetID, AssetKind: in.Media.AssetKind, AssetName: in.Media.AssetName, Prompt: in.Media.Prompt, Subtitle: in.Media.Subtitle, DurationSeconds: in.Media.DurationSeconds}
			job, err := deps.MediaImport.Import(ctx, owner, in.ProjectID, in.IdempotencyKey, mediaimport.Input{BaseRevisionID: in.BaseRevisionID, Media: media, DataBase64: in.DataBase64})
			return map[string]any{"job": safeJob(job)}, err
		})
	}
	if deps.Runtime != nil && deps.Artifacts != nil {
		registerImageRead(s, deps)
	}
}

// registerImageRead returns owned image bytes as native MCP image content for visual review.
func registerImageRead(s *mcp.Server, deps Dependencies) {
	mcp.AddTool(s, &mcp.Tool{Name: "get_media_image", Description: "Inspect an owned completed image as MCP image content (maximum 16 MiB); use this to review a reference or generated shot.", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}}, func(ctx context.Context, req *mcp.CallToolRequest, in jobInput) (*mcp.CallToolResult, any, error) {
		if req.Extra == nil || req.Extra.TokenInfo == nil || req.Extra.TokenInfo.UserID == "" {
			return nil, nil, errors.New("authentication required")
		}
		job, err := deps.Runtime.Job(ctx, req.Extra.TokenInfo.UserID, in.ProjectID, in.JobID)
		if err != nil || job.Kind != rd.Image || job.Status != rd.Succeeded {
			return toolFailure("not_found", "completed image not found", nil), nil, nil
		}
		file, mime, err := deps.Artifacts.Open(ctx, job)
		if err != nil {
			return toolFailure("unavailable", "image file unavailable", nil), nil, nil
		}
		defer file.Close()
		data, err := io.ReadAll(io.LimitReader(file, (16<<20)+1))
		if err != nil || len(data) > 16<<20 {
			return toolFailure("too_large", "image exceeds preview size limit", nil), nil, nil
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.ImageContent{Data: data, MIMEType: mime}}}, nil, nil
	})
}
