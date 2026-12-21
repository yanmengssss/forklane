package mcptransport

import (
	"context"
	"encoding/json"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	d "server-greate/internal/domain/creative"
	"server-greate/internal/service/creative"
)

type deliverableInput struct {
	RulesVersion   string         `json:"rulesVersion,omitempty"`
	ProjectID      string         `json:"projectId"`
	BaseRevisionID string         `json:"baseRevisionId"`
	Kind           string         `json:"kind"`
	Content        map[string]any `json:"content"`
	IdempotencyKey string         `json:"idempotencyKey"`
}

type carryForwardInput struct {
	ProjectID      string `json:"projectId"`
	DeliverableID  string `json:"deliverableId"`
	BaseRevisionID string `json:"baseRevisionId"`
	IdempotencyKey string `json:"idempotencyKey"`
}

// registerCreative exposes independently persisted creative deliverables.
func registerCreative(s *mcp.Server, deps Dependencies) {
	addTool(s, "list_deliverables", "List creative document summaries and outdated flags; use get_deliverable to read one document's content.", true, func(ctx context.Context, owner string, in projectInput) (map[string]any, error) {
		items, err := deps.Creative.List(ctx, owner, in.ProjectID)
		return map[string]any{"items": summarizeDeliverables(items)}, err
	})
	addTool(s, "get_deliverable", "Read one owned creative document by its stable identifier.", true, func(ctx context.Context, owner string, in struct {
		ProjectID     string `json:"projectId"`
		DeliverableID string `json:"deliverableId"`
	}) (map[string]any, error) {
		item, err := deps.Creative.Get(ctx, owner, in.ProjectID, in.DeliverableID)
		return map[string]any{"deliverable": item}, err
	})
	addTool(s, "save_deliverable", "Before drafting read get_creative_rules for the same kind and pass rulesVersion. Save story-planning, screenplay, art-direction or storyboarding at baseRevisionId without editing the graph or generating media.", false, func(ctx context.Context, owner string, in deliverableInput) (map[string]any, error) {
		if err := validKey(in.IdempotencyKey); err != nil {
			return nil, err
		}
		if err := deps.requireRules(ctx, in.Kind, in.RulesVersion); err != nil {
			return nil, err
		}
		raw, _ := json.Marshal(in.Content)
		item, err := deps.Creative.Save(ctx, owner, in.ProjectID, in.IdempotencyKey, creative.SaveInput{BaseRevisionID: in.BaseRevisionID, Kind: in.Kind, Content: raw})
		return map[string]any{"deliverable": item}, err
	})
	addTool(s, "carry_forward_deliverable", "Carry an existing deliverable forward onto the latest baseRevisionId after minor story edits without regenerating its JSON content.", false, func(ctx context.Context, owner string, in carryForwardInput) (map[string]any, error) {
		if err := validKey(in.IdempotencyKey); err != nil {
			return nil, err
		}
		item, err := deps.Creative.CarryForward(ctx, owner, in.ProjectID, in.DeliverableID, in.BaseRevisionID, in.IdempotencyKey)
		return map[string]any{"deliverable": item}, err
	})
}

// summarizeDeliverables keeps normal context reads small while retaining identifiers for explicit content lookup.
func summarizeDeliverables(items []d.Deliverable) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		var content struct {
			Title string `json:"title"`
		}
		_ = json.Unmarshal(item.Content, &content)
		out = append(out, map[string]any{"id": item.ID, "kind": item.Kind, "title": content.Title, "revisionId": item.RevisionID, "source": item.Source, "createdAt": item.CreatedAt, "outdated": item.Outdated})
	}
	return out
}
