package mcptransport

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	d "server-greate/internal/domain/runtime"
)

type batchQueueInput struct {
	RulesVersion    string `json:"rulesVersion,omitempty"`
	ProjectID       string `json:"projectId"`
	InputRevisionID string `json:"inputRevisionId"`
	DeliverableID   string `json:"deliverableId"`
	IdempotencyKey  string `json:"idempotencyKey"`
	NodeID          string `json:"nodeId,omitempty"`
	BatchID         string `json:"batchId,omitempty"`
}

type batchStatusInput struct {
	ProjectID           string `json:"projectId"`
	BatchID             string `json:"batchId,omitempty"`
	SourceDeliverableID string `json:"sourceDeliverableId,omitempty"`
	NodeID              string `json:"nodeId,omitempty"`
}

// registerMediaBatch exposes bulk deliverable image queueing (with pilot nodeId filtering) and batch status inspection.
func registerMediaBatch(s *mcp.Server, deps Dependencies) {
	if deps.Creative != nil {
		addTool(s, "queue_deliverable_images", "Read asset-generation for art-direction or storyboarding for shots. Pass the matching rulesVersion to queue images from a current deliverable. Pilot one node with nodeId before the rest.", false, func(ctx context.Context, owner string, in batchQueueInput) (map[string]any, error) {
			if err := validKey(in.IdempotencyKey); err != nil {
				return nil, err
			}
			if in.InputRevisionID == "" || strings.TrimSpace(in.DeliverableID) == "" {
				return nil, d.Fail("invalid", "inputRevisionId and deliverableId are required")
			}
			doc, err := deps.Creative.Get(ctx, owner, in.ProjectID, in.DeliverableID)
			if err != nil {
				return nil, err
			}
			if doc.Outdated || doc.RevisionID != in.InputRevisionID {
				return nil, d.Fail("conflict", "创作资料已过期，请先调用 carry_forward_deliverable 续期或保存当前版本")
			}
			switch doc.Kind {
			case "art-direction":
				if err := deps.requireRules(ctx, "asset-generation", in.RulesVersion); err != nil {
					return nil, err
				}
				return queueArtDirectionImages(ctx, deps, owner, in, doc.Content)
			case "storyboarding":
				if err := deps.requireRules(ctx, "storyboarding", in.RulesVersion); err != nil {
					return nil, err
				}
				return queueStoryboardingImages(ctx, deps, owner, in, doc.Content)
			default:
				return nil, d.Fail("invalid", "仅支持 art-direction 或 storyboarding 资料批量生图")
			}
		})
	}
	addTool(s, "get_batch_status", "Summarize durable image job progress by batchId or sourceDeliverableId without polling jobs one by one.", true, func(ctx context.Context, owner string, in batchStatusInput) (map[string]any, error) {
		batchID := strings.TrimSpace(in.BatchID)
		deliverableID := strings.TrimSpace(in.SourceDeliverableID)
		nodeID := strings.TrimSpace(in.NodeID)
		if batchID == "" && deliverableID == "" {
			return nil, d.Fail("invalid", "batchId or sourceDeliverableId is required")
		}
		jobs, err := deps.Runtime.Jobs(ctx, owner, in.ProjectID)
		if err != nil {
			return nil, err
		}
		summary := summarizeBatchJobs(jobs, batchID, deliverableID, nodeID)
		return summary, nil
	})
}

func queueArtDirectionImages(ctx context.Context, deps Dependencies, owner string, in batchQueueInput, content json.RawMessage) (map[string]any, error) {
	items, err := parseArtDirectionPrompts(content)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, d.Fail("invalid", "美术设定中没有可提交的 imagePrompts 或 assetPrompts")
	}
	queued := make([]d.Job, 0, len(items))
	for i, item := range items {
		key := derivedIdempotencyKey(in.IdempotencyKey, "art", fmt.Sprintf("%d:%s", i, item.AssetID))
		job, err := deps.Runtime.Generate(ctx, owner, in.ProjectID, key, d.GenerationInput{
			Mode:                d.Image,
			InputRevisionID:     in.InputRevisionID,
			SourceDeliverableID: in.DeliverableID,
			AssetID:             item.AssetID,
			AssetKind:           item.Kind,
			AssetName:           item.Name,
			Prompt:              item.Prompt,
		})
		if err != nil {
			return nil, err
		}
		queued = append(queued, safeJob(job))
	}
	return map[string]any{"kind": "art-direction", "sourceDeliverableId": in.DeliverableID, "count": len(queued), "jobs": queued}, nil
}

func queueStoryboardingImages(ctx context.Context, deps Dependencies, owner string, in batchQueueInput, content json.RawMessage) (map[string]any, error) {
	var payload struct {
		NodeBoards map[string]struct {
			Shots []struct {
				ShotID            string   `json:"shotId"`
				ImagePrompt       string   `json:"imagePrompt"`
				Subtitle          string   `json:"subtitle"`
				DurationSeconds   int      `json:"durationSeconds"`
				ReferenceAssetIDs []string `json:"referenceAssetIds"`
			} `json:"shots"`
		} `json:"nodeBoards"`
	}
	if err := json.Unmarshal(content, &payload); err != nil || len(payload.NodeBoards) == 0 {
		return nil, d.Fail("invalid", "分镜资料缺少有效的 nodeBoards")
	}
	filterNode := strings.TrimSpace(in.NodeID)
	nodeIDs := make([]string, 0, len(payload.NodeBoards))
	for nodeID := range payload.NodeBoards {
		if filterNode != "" && nodeID != filterNode {
			continue
		}
		nodeIDs = append(nodeIDs, nodeID)
	}
	sort.Strings(nodeIDs)
	if len(nodeIDs) == 0 {
		return nil, d.Fail("invalid", "指定节点不在当前分镜资料中")
	}
	batchID := strings.TrimSpace(in.BatchID)
	if batchID == "" {
		batchID = in.DeliverableID
	}
	queued := make([]d.Job, 0)
	for _, nodeID := range nodeIDs {
		for _, shot := range payload.NodeBoards[nodeID].Shots {
			if strings.TrimSpace(shot.ShotID) == "" || strings.TrimSpace(shot.ImagePrompt) == "" {
				continue
			}
			dur := shot.DurationSeconds
			if dur < 1 || dur > 10 {
				dur = 4
			}
			key := derivedIdempotencyKey(in.IdempotencyKey, "shot", nodeID+":"+shot.ShotID)
			job, err := deps.Runtime.Generate(ctx, owner, in.ProjectID, key, d.GenerationInput{
				Mode:                d.Image,
				InputRevisionID:     in.InputRevisionID,
				SourceDeliverableID: in.DeliverableID,
				NodeID:              nodeID,
				ShotID:              shot.ShotID,
				BatchID:             batchID,
				Prompt:              shot.ImagePrompt,
				Subtitle:            shot.Subtitle,
				DurationSeconds:     dur,
				ReferenceAssetIDs:   shot.ReferenceAssetIDs,
			})
			if err != nil {
				return nil, err
			}
			queued = append(queued, safeJob(job))
		}
	}
	if len(queued) == 0 {
		return nil, d.Fail("invalid", "分镜资料中没有可提交的镜头提示词")
	}
	return map[string]any{"kind": "storyboarding", "sourceDeliverableId": in.DeliverableID, "batchId": batchID, "nodeIds": nodeIDs, "count": len(queued), "jobs": queued}, nil
}

type parsedArtPrompt struct {
	AssetID string
	Kind    string
	Name    string
	Prompt  string
}

func parseArtDirectionPrompts(content json.RawMessage) ([]parsedArtPrompt, error) {
	var doc struct {
		CharacterSheets []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"characterSheets"`
		LocationSheets []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"locationSheets"`
		PropSheets []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"propSheets"`
		ImagePrompts []struct {
			AssetID   string `json:"assetId"`
			Kind      string `json:"kind"`
			AssetKind string `json:"assetKind"`
			Name      string `json:"name"`
			AssetName string `json:"assetName"`
			Prompt    string `json:"prompt"`
		} `json:"imagePrompts"`
		AssetPrompts []struct {
			AssetID   string `json:"assetId"`
			Kind      string `json:"kind"`
			AssetKind string `json:"assetKind"`
			Name      string `json:"name"`
			AssetName string `json:"assetName"`
			Prompt    string `json:"prompt"`
		} `json:"assetPrompts"`
	}
	if err := json.Unmarshal(content, &doc); err != nil {
		return nil, d.Fail("invalid", "美术设定资料格式无效")
	}
	meta := map[string]struct{ kind, name string }{}
	for _, s := range doc.CharacterSheets {
		if s.ID != "" {
			meta[s.ID] = struct{ kind, name string }{"character", s.Name}
		}
	}
	for _, s := range doc.LocationSheets {
		if s.ID != "" {
			meta[s.ID] = struct{ kind, name string }{"location", s.Name}
		}
	}
	for _, s := range doc.PropSheets {
		if s.ID != "" {
			meta[s.ID] = struct{ kind, name string }{"prop", s.Name}
		}
	}
	seen := map[string]bool{}
	var out []parsedArtPrompt
	appendEntry := func(assetID, kind, assetKind, name, assetName, prompt string) {
		assetID = strings.TrimSpace(assetID)
		prompt = strings.TrimSpace(prompt)
		if assetID == "" || prompt == "" || seen[assetID] {
			return
		}
		k := strings.TrimSpace(assetKind)
		if k == "" {
			k = strings.TrimSpace(kind)
		}
		n := strings.TrimSpace(assetName)
		if n == "" {
			n = strings.TrimSpace(name)
		}
		if fallback, ok := meta[assetID]; ok {
			if k == "" {
				k = fallback.kind
			}
			if n == "" {
				n = fallback.name
			}
		}
		if k == "" {
			k = "unclassified"
		}
		if n == "" {
			n = assetID
		}
		seen[assetID] = true
		out = append(out, parsedArtPrompt{AssetID: assetID, Kind: k, Name: n, Prompt: prompt})
	}
	for _, item := range doc.ImagePrompts {
		appendEntry(item.AssetID, item.Kind, item.AssetKind, item.Name, item.AssetName, item.Prompt)
	}
	for _, item := range doc.AssetPrompts {
		appendEntry(item.AssetID, item.Kind, item.AssetKind, item.Name, item.AssetName, item.Prompt)
	}
	return out, nil
}

func summarizeBatchJobs(jobs []d.Job, batchID, deliverableID, nodeID string) map[string]any {
	var total, succeeded, running, queued, failed, cancelled int
	items := make([]map[string]any, 0)
	for _, job := range jobs {
		if job.Kind != d.Image {
			continue
		}
		var in d.GenerationInput
		if json.Unmarshal(job.Input, &in) != nil {
			continue
		}
		if batchID != "" && in.BatchID != batchID {
			continue
		}
		if deliverableID != "" && in.SourceDeliverableID != deliverableID {
			continue
		}
		if nodeID != "" && in.NodeID != nodeID {
			continue
		}
		total++
		switch job.Status {
		case d.Succeeded:
			succeeded++
		case d.Running, d.Dispatching:
			running++
		case d.Queued:
			queued++
		case d.Failed:
			failed++
		case d.Cancelled:
			cancelled++
		}
		safe := safeJob(job)
		entry := map[string]any{
			"jobId":   safe.ID,
			"status":  safe.Status,
			"nodeId":  in.NodeID,
			"shotId":  in.ShotID,
			"assetId": in.AssetID,
			"batchId": in.BatchID,
		}
		if in.AssetKind != "" {
			entry["assetKind"] = in.AssetKind
		}
		if in.AssetName != "" {
			entry["assetName"] = in.AssetName
		}
		if safe.Error != "" {
			entry["error"] = safe.Error
		}
		items = append(items, entry)
	}
	return map[string]any{
		"total":     total,
		"succeeded": succeeded,
		"running":   running,
		"queued":    queued,
		"failed":    failed,
		"cancelled": cancelled,
		"done":      total > 0 && queued == 0 && running == 0,
		"items":     items,
	}
}

func derivedIdempotencyKey(base, scope, part string) string {
	sum := sha256.Sum256([]byte(base + "\x00" + scope + "\x00" + part))
	return scope + "-" + hex.EncodeToString(sum[:16])
}
