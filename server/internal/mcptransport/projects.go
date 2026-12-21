package mcptransport

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	d "server-greate/internal/domain/workspace"
	"server-greate/internal/service/workspace"
)

type projectInput struct {
	ProjectID string `json:"projectId"`
}
type contextInput struct {
	CreativeKind string `json:"creativeKind,omitempty"`
	ProjectID    string `json:"projectId"`
	NodeID       string `json:"nodeId,omitempty"`
	IncludeStory bool   `json:"includeStory,omitempty"`
}
type createInput struct {
	RulesVersion   string         `json:"rulesVersion,omitempty"`
	Title          string         `json:"title"`
	Theme          string         `json:"theme,omitempty"`
	Story          map[string]any `json:"story"`
	IdempotencyKey string         `json:"idempotencyKey"`
}
type changeInput struct {
	RulesVersion   string         `json:"rulesVersion,omitempty"`
	ProjectID      string         `json:"projectId"`
	BaseRevisionID string         `json:"baseRevisionId"`
	Story          map[string]any `json:"story,omitempty"`
	UpsertNodes    map[string]any `json:"upsertNodes,omitempty"`
	DeleteNodeIDs  []string       `json:"deleteNodeIds,omitempty"`
	Title          *string        `json:"title,omitempty"`
	Theme          *string        `json:"theme,omitempty"`
	IdempotencyKey string         `json:"idempotencyKey"`
}
type revisionInput struct {
	ProjectID  string `json:"projectId"`
	RevisionID string `json:"revisionId,omitempty"`
}
type pointInput struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}
type layoutInput struct {
	ProjectID         string                `json:"projectId"`
	BaseLayoutVersion int64                 `json:"baseLayoutVersion"`
	Positions         map[string]pointInput `json:"positions"`
	IdempotencyKey    string                `json:"idempotencyKey"`
}
type eventsInput struct {
	ProjectID string `json:"projectId"`
	After     int64  `json:"after,omitempty"`
	Limit     int    `json:"limit,omitempty"`
}
type restoreInput struct {
	ProjectID      string `json:"projectId"`
	BaseRevisionID string `json:"baseRevisionId"`
	RevisionID     string `json:"revisionId"`
	IdempotencyKey string `json:"idempotencyKey"`
}

// registerProjects exposes project snapshots, conflict-safe edits, validation, and exports.
func registerProjects(s *mcp.Server, deps Dependencies) {
	addTool(s, "list_projects", "List owned project summaries without loading every story.", true, func(ctx context.Context, owner string, _ struct{}) (map[string]any, error) {
		items, err := deps.Projects.List(ctx, owner)
		out := []map[string]any{}
		for _, p := range items {
			out = append(out, map[string]any{"id": p.ID, "title": p.Title, "theme": p.Theme, "revisionId": p.RevisionID, "updatedAt": p.UpdatedAt})
		}
		return map[string]any{"items": out}, err
	})
	addTool(s, "create_project", "Create a life_sim project. Use story={} for a draft with story-planning rules. For nonempty node-id keyed story, read get_creative_rules(kind=screenplay) before writing and pass rulesVersion.", false, func(ctx context.Context, owner string, in createInput) (map[string]any, error) {
		if err := validKey(in.IdempotencyKey); err != nil {
			return nil, err
		}
		out := map[string]any{}
		if len(in.Story) == 0 {
			if err := deps.attachRules(ctx, out, "story-planning", d.StyleLifeSimulation); err != nil {
				return nil, err
			}
		} else if err := deps.requireRules(ctx, "screenplay", in.RulesVersion); err != nil {
			return nil, err
		}
		raw, _ := json.Marshal(in.Story)
		p, err := deps.Projects.Create(ctx, owner, in.IdempotencyKey, workspace.CreateInput{Title: in.Title, Theme: in.Theme, Story: raw})
		out["project"] = p
		return out, err
	})
	addTool(s, "get_project_context", "Before creative work set creativeKind to load creativeRules.instructions and creativeRules.rulesVersion with the current revision. Choose one of: "+strings.Join(ruleKinds, ", ")+". Omit for browsing. Set includeStory=true for the full story and layout or nodeId for one node.", true, func(ctx context.Context, owner string, in contextInput) (map[string]any, error) {
		p, err := deps.Projects.Get(ctx, owner, in.ProjectID)
		if err != nil {
			return nil, err
		}
		var nodes map[string]json.RawMessage
		if err := json.Unmarshal(p.Story, &nodes); err != nil {
			return nil, err
		}
		out := map[string]any{"projectId": p.ID, "title": p.Title, "theme": p.Theme, "style": p.Style, "revisionId": p.RevisionID, "eventCursor": p.EventCursor, "layoutVersion": p.LayoutVersion}
		if in.CreativeKind != "" {
			if err := deps.attachRules(ctx, out, in.CreativeKind, p.Style); err != nil {
				return nil, err
			}
		}
		if in.NodeID != "" {
			node, ok := nodes[in.NodeID]
			if !ok {
				return nil, d.Fail("not_found", "node not found")
			}
			out["nodeId"], out["node"] = in.NodeID, node
		} else if in.IncludeStory {
			out["story"] = nodes
			out["positions"] = p.Positions
		} else {
			summaries := map[string]any{}
			for id, raw := range nodes {
				var node map[string]any
				if err := json.Unmarshal(raw, &node); err != nil {
					return nil, err
				}
				summaries[id] = map[string]any{"title": node["title"], "choices": node["choices"], "ending": node["ending"]}
			}
			out["nodes"] = summaries
		}
		if deps.Creative != nil {
			deliverables, err := deps.Creative.List(ctx, owner, p.ID)
			if err != nil {
				return nil, err
			}
			out["deliverables"] = summarizeDeliverables(deliverables)
		}
		return out, nil
	})
	addTool(s, "apply_story_changes", "Read get_project_context with creativeKind=screenplay before editing nodes and pass rulesVersion. Prefer upsertNodes (complete changed nodes) and deleteNodeIds. Alternatively supply story to replace the entire graph after reading includeStory=true. Never combine story and node patches.", false, func(ctx context.Context, owner string, in changeInput) (map[string]any, error) {
		if err := validKey(in.IdempotencyKey); err != nil {
			return nil, err
		}
		if in.Story != nil || len(in.UpsertNodes) > 0 || len(in.DeleteNodeIDs) > 0 {
			if err := deps.requireRules(ctx, "screenplay", in.RulesVersion); err != nil {
				return nil, err
			}
		}
		var p d.Project
		var err error
		if in.Story != nil {
			if len(in.UpsertNodes) > 0 || len(in.DeleteNodeIDs) > 0 {
				return nil, d.Fail("invalid_input", "story cannot be combined with node patches")
			}
			raw, _ := json.Marshal(in.Story)
			p, err = deps.Projects.Change(ctx, owner, in.ProjectID, in.IdempotencyKey, workspace.ChangeInput{BaseRevisionID: in.BaseRevisionID, Story: raw, Title: in.Title, Theme: in.Theme})
		} else {
			nodes := map[string]json.RawMessage{}
			for id, node := range in.UpsertNodes {
				nodes[id], err = json.Marshal(node)
				if err != nil {
					return nil, err
				}
			}
			p, err = deps.Projects.Patch(ctx, owner, in.ProjectID, in.IdempotencyKey, workspace.PatchInput{BaseRevisionID: in.BaseRevisionID, UpsertNodes: nodes, DeleteNodeIDs: in.DeleteNodeIDs, Title: in.Title, Theme: in.Theme})
		}
		return map[string]any{"project": p}, err
	})
	addTool(s, "validate_project", "Validate a saved story revision and report structural issues before media generation or export.", true, func(ctx context.Context, owner string, in revisionInput) (map[string]any, error) {
		v, err := deps.Projects.Validate(ctx, owner, in.ProjectID, in.RevisionID)
		return map[string]any{"validation": v}, err
	})
	addTool(s, "list_revisions", "List saved content revisions available for recovery.", true, func(ctx context.Context, owner string, in projectInput) (map[string]any, error) {
		v, err := deps.Projects.Revisions(ctx, owner, in.ProjectID)
		return map[string]any{"items": v}, err
	})
	addTool(s, "restore_revision", "Restore a previous story as a new revision, checking baseRevisionId and preserving canvas positions.", false, func(ctx context.Context, owner string, in restoreInput) (map[string]any, error) {
		if err := validKey(in.IdempotencyKey); err != nil {
			return nil, err
		}
		p, err := deps.Projects.Restore(ctx, owner, in.ProjectID, in.IdempotencyKey, workspace.RestoreInput{BaseRevisionID: in.BaseRevisionID, RevisionID: in.RevisionID})
		return map[string]any{"project": p}, err
	})
	addTool(s, "get_revision", "Read the full story snapshot of one saved historical revision.", true, func(ctx context.Context, owner string, in revisionInput) (map[string]any, error) {
		p, err := deps.Projects.Revision(ctx, owner, in.ProjectID, in.RevisionID)
		return map[string]any{"project": p}, err
	})
	addTool(s, "update_layout", "Update canvas node positions independently of story content, checking baseLayoutVersion. positions is an object keyed by node id.", false, func(ctx context.Context, owner string, in layoutInput) (map[string]any, error) {
		if err := validKey(in.IdempotencyKey); err != nil {
			return nil, err
		}
		positions, err := json.Marshal(in.Positions)
		if err != nil {
			return nil, d.Fail("invalid_input", "positions must contain numeric coordinates")
		}
		p, err := deps.Projects.Layout(ctx, owner, in.ProjectID, in.IdempotencyKey, workspace.LayoutInput{BaseLayoutVersion: in.BaseLayoutVersion, Positions: positions})
		return map[string]any{"project": p}, err
	})
	addTool(s, "delete_project", "Delete an owned project (soft delete). Irreversible from the MCP side; confirm intent first.", false, func(ctx context.Context, owner string, in projectInput) (map[string]any, error) {
		return map[string]any{"deleted": in.ProjectID}, deps.Projects.Delete(ctx, owner, in.ProjectID)
	})
	addTool(s, "list_project_events", "Read project change events after a cursor (use eventCursor from get_project_context) to detect edits made elsewhere.", true, func(ctx context.Context, owner string, in eventsInput) (map[string]any, error) {
		if in.Limit <= 0 {
			in.Limit = 100
		}
		page, err := deps.Projects.Events(ctx, owner, in.ProjectID, in.After, in.Limit)
		return map[string]any{"events": page}, err
	})
	if deps.Exports != nil {
		addTool(s, "get_production_status", "Inspect current shot batches, missing or stale and simulated videos, and selected media IDs. Returns a session-authenticated playUrl when all nodes have current videos. Metadata does not certify audiovisual quality.", true, func(ctx context.Context, owner string, in revisionInput) (map[string]any, error) {
			report, err := deps.Exports.ProductionStatus(ctx, owner, in.ProjectID, in.RevisionID)
			return map[string]any{"production": report}, err
		})
		addTool(s, "export_html", "Freeze a validated current revision into a standalone playable HTML; fileUrl is opened in an authenticated Forklane browser.", false, func(ctx context.Context, owner string, in revisionInput) (map[string]any, error) {
			v, err := deps.Exports.Create(ctx, owner, in.ProjectID, in.RevisionID)
			return map[string]any{"export": v, "fileUrl": "/api/v1/projects/" + in.ProjectID + "/exports/" + v.ID + "/file"}, err
		})
	}
	addTool(s, "get_creative_rules", "Read and apply this stage's instructions before drafting. Pass the returned rulesVersion on creative writes. kind: "+strings.Join(ruleKinds, ", ")+".", true, func(ctx context.Context, _ string, in struct {
		Kind string `json:"kind"`
	}) (map[string]any, error) {
		return deps.creativeRules(ctx, in.Kind)
	})
}
