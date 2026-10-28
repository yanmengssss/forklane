package pipeline

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"server-greate/internal/agent"
	"server-greate/internal/domain"
	d "server-greate/internal/domain/runtime"
)

// MediaSubmitter queues an authorized media job without waiting for generation.
type MediaSubmitter interface {
	Generate(context.Context, string, string, string, d.GenerationInput) (d.Job, error)
}

type imagePrompt struct {
	AssetID           string   `json:"assetId"`
	Kind              string   `json:"kind,omitempty"`
	Name              string   `json:"name,omitempty"`
	Prompt            string   `json:"prompt"`
	NodeID            string   `json:"nodeId,omitempty"`
	ShotID            string   `json:"shotId,omitempty"`
	Subtitle          string   `json:"subtitle,omitempty"`
	DurationSeconds   int      `json:"durationSeconds,omitempty"`
	ReferenceAssetIDs []string `json:"referenceAssetIds,omitempty"`
}

type videoPlan struct {
	AssetID         string         `json:"assetId"`
	NodeID          string         `json:"nodeId,omitempty"`
	ImageJobIDs     []string       `json:"imageJobIds"`
	SecondsPerImage int            `json:"secondsPerImage"`
	Frames          []d.VideoFrame `json:"frames,omitempty"`
}

type mediaToolModel struct {
	name, projectID string
}

// Generate supplies the already selected role's single audited queue action.
func (m mediaToolModel) Generate(_ context.Context, input agent.ModelInput) (agent.ModelOutput, error) {
	if input.Phase == "plan" {
		return agent.ModelOutput{Plan: &domain.Plan{Summary: "提交已验证的媒体提示词", Calls: []domain.ToolCall{{Name: m.name, Target: m.projectID, Arguments: json.RawMessage(`{}`)}}}}, nil
	}
	return agent.ModelOutput{Answer: "媒体任务已提交", FinishReason: "stop"}, nil
}

// submitRoleMedia executes one role-scoped, audited Agent tool after its deliverable has passed validation.
func (w *Worker) submitRoleMedia(ctx context.Context, parent d.Job, role string, deliverable json.RawMessage) ([]d.Job, error) {
	if len(deliverable) == 0 || role != "art-direction" && role != "asset-generation" && role != "storyboarding" && role != "video-production" {
		return nil, nil
	}
	if w.submitter == nil {
		return nil, fmt.Errorf("creative media submitter is not configured")
	}
	toolNames := map[string]string{"art-direction": "submit_art_images", "asset-generation": "submit_asset_images", "storyboarding": "submit_storyboard_images", "video-production": "submit_node_videos"}
	name := toolNames[role]
	var outputs []d.Job
	tool := agent.Tool{
		Name: name, Change: true, TargetType: "project", Permission: "media.submit", RepeatPolicy: "never-retry",
		AuditFields: []string{"sourceJobId"}, Timeout: 5 * time.Minute, Schema: map[string]agent.ArgField{},
		InScope: func(trusted domain.TrustedContext, call domain.ToolCall) bool {
			return trusted.Environment == parent.ProjectID && call.Target == parent.ProjectID
		},
		Precheck: func(ctx context.Context, _ domain.ToolCall) error { return ctx.Err() },
		Execute: func(ctx context.Context, _ domain.ToolCall) (string, error) {
			var err error
			outputs, err = w.enqueueRoleMedia(ctx, parent, role, deliverable)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("%d media tasks queued", len(outputs)), nil
		},
		Verify: func(_ context.Context, _ domain.ToolCall) error {
			if len(outputs) == 0 {
				return fmt.Errorf("media queue accepted no tasks")
			}
			return nil
		},
	}
	store := w.stores(ctx, parent)
	limits := agent.DefaultLimits()
	limits.ToolTimeout = 5 * time.Minute
	limits.RunTimeout = 6 * time.Minute
	a, err := agent.New(store, mediaToolModel{name: name, projectID: parent.ProjectID}, []agent.Tool{tool}, limits)
	if err != nil {
		return nil, err
	}
	trusted := domain.TrustedContext{UserID: parent.Owner, Environment: parent.ProjectID, AllowedTools: map[string]bool{name: true}, Permissions: map[string]bool{"media.submit": true}}
	deliverableHash := sha256.Sum256(deliverable)
	task, err := a.Create(trusted, "提交已验证的媒体任务", fmt.Sprintf("%s-media-%d-%s", parent.ID, parent.Epoch, hex.EncodeToString(deliverableHash[:8])))
	if err != nil {
		return nil, err
	}
	if err = a.Run(ctx, trusted, task.ID); err != nil {
		return nil, err
	}
	task, err = a.Get(trusted, task.ID)
	if err != nil {
		return nil, err
	}
	if task.Status == domain.AwaitingApproval {
		// The user's explicit creation request authorizes this exact role-scoped queue submission.
		if err = a.Approve(trusted, task.ID, task.Plan.Digest); err != nil {
			return nil, err
		}
		if err = a.Run(ctx, trusted, task.ID); err != nil {
			return nil, err
		}
	}
	task, err = a.Get(trusted, task.ID)
	if err != nil {
		return nil, err
	}
	if task.Status != domain.Succeeded {
		return nil, fmt.Errorf("media submission tool did not complete: %s", task.Status)
	}
	if len(outputs) == 0 {
		// A recovered chat execution replays the same keys and receives existing queued jobs.
		return w.enqueueRoleMedia(ctx, parent, role, deliverable)
	}
	return outputs, nil
}

// enqueueRoleMedia hands verified role output to only its permitted media queue.
func (w *Worker) enqueueRoleMedia(ctx context.Context, parent d.Job, role string, deliverable json.RawMessage) ([]d.Job, error) {
	deliverableHash := sha256.Sum256(deliverable)
	batchID := parent.ID + "-" + hex.EncodeToString(deliverableHash[:8])
	if role == "storyboarding" || role == "video-production" {
		var input d.SendInput
		if json.Unmarshal(parent.Input, &input) == nil {
			scope := scopedMediaRequest(input)
			if scope.Scope != "" {
				rawStory, err := w.queue.RevisionStory(ctx, parent)
				if err != nil {
					return nil, err
				}
				var nodes map[string]json.RawMessage
				if err = json.Unmarshal(rawStory, &nodes); err != nil {
					return nil, err
				}
				if err = validateMediaScope(string(deliverable), role, scope, nodes); err != nil {
					return nil, err
				}
			}
		}
	}
	var artifact struct {
		ImagePrompts    []imagePrompt `json:"imagePrompts"`
		AssetPrompts    []imagePrompt `json:"assetPrompts"`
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
		NodeBoards map[string]struct {
			Shots []struct {
				ShotID            string   `json:"shotId"`
				ImagePrompt       string   `json:"imagePrompt"`
				Subtitle          string   `json:"subtitle"`
				DurationSeconds   int      `json:"durationSeconds"`
				ReferenceAssetIDs []string `json:"referenceAssetIds"`
			} `json:"shots"`
		} `json:"nodeBoards"`
		VideoPlans []videoPlan `json:"videoPlans"`
	}
	if err := json.Unmarshal(deliverable, &artifact); err != nil {
		return nil, err
	}
	images := artifact.ImagePrompts
	if role == "asset-generation" {
		images = artifact.AssetPrompts
	}
	if role == "art-direction" {
		metadata := map[string]imagePrompt{}
		for _, sheet := range artifact.CharacterSheets {
			metadata[sheet.ID] = imagePrompt{Kind: "character", Name: sheet.Name}
		}
		for _, sheet := range artifact.LocationSheets {
			metadata[sheet.ID] = imagePrompt{Kind: "location", Name: sheet.Name}
		}
		for _, sheet := range artifact.PropSheets {
			metadata[sheet.ID] = imagePrompt{Kind: "prop", Name: sheet.Name}
		}
		for index := range images {
			meta, found := metadata[images[index].AssetID]
			if found {
				images[index].Kind, images[index].Name = meta.Kind, meta.Name
			} else {
				images[index].Kind = "unclassified"
			}
			if strings.TrimSpace(images[index].Name) == "" {
				images[index].Name = images[index].AssetID
			}
		}
	}
	if role == "storyboarding" {
		images = nil
		keys := make([]string, 0, len(artifact.NodeBoards))
		for id := range artifact.NodeBoards {
			keys = append(keys, id)
		}
		sort.Strings(keys)
		for _, nodeID := range keys {
			for _, shot := range artifact.NodeBoards[nodeID].Shots {
				images = append(images, imagePrompt{AssetID: nodeID + "/" + shot.ShotID, NodeID: nodeID, ShotID: shot.ShotID, Prompt: shot.ImagePrompt, Subtitle: shot.Subtitle, DurationSeconds: shot.DurationSeconds, ReferenceAssetIDs: shot.ReferenceAssetIDs})
			}
		}
	}
	var outputs []d.Job
	if role == "art-direction" || role == "asset-generation" || role == "storyboarding" {
		if len(images) == 0 {
			return nil, fmt.Errorf("%s has no image prompts", role)
		}
		seen := map[string]bool{}
		selections := map[string]string{}
		catalogIDs := map[string]bool{}
		catalogKnown := false
		if role == "storyboarding" {
			if source, ok := w.queue.(interface {
				AssetSelections(context.Context, string, string, string) (map[string]string, error)
			}); ok {
				var err error
				selections, err = source.AssetSelections(ctx, parent.Owner, parent.ProjectID, parent.InputRevisionID)
				if err != nil {
					return nil, err
				}
			}
			if catalog, ok := w.queue.(interface {
				AssetLinks(context.Context, string, string, string) ([]d.AssetImageLink, error)
			}); ok {
				links, err := catalog.AssetLinks(ctx, parent.Owner, parent.ProjectID, parent.InputRevisionID)
				if err != nil {
					return nil, err
				}
				catalogKnown = true
				for _, link := range links {
					catalogIDs[link.AssetID] = true
				}
			}
		}
		for _, item := range images {
			if strings.TrimSpace(item.AssetID) == "" || strings.TrimSpace(item.Prompt) == "" || seen[item.AssetID] {
				return nil, fmt.Errorf("invalid or duplicate image asset id")
			}
			seen[item.AssetID] = true
			var referenceJobIDs []string
			for _, assetID := range item.ReferenceAssetIDs {
				if catalogKnown && !catalogIDs[assetID] {
					return outputs, fmt.Errorf("shot references unknown art asset %s", assetID)
				}
				jobID := selections[assetID]
				if !catalogKnown && jobID == "" {
					return outputs, fmt.Errorf("shot references unavailable art asset %s", assetID)
				}
				if jobID != "" {
					referenceJobIDs = append(referenceJobIDs, jobID)
				}
			}
			input := d.GenerationInput{Mode: d.Image, InputRevisionID: parent.InputRevisionID, SourceJobID: parent.ID, BatchID: batchID, AssetID: item.AssetID, AssetKind: item.Kind, AssetName: item.Name, NodeID: item.NodeID, ShotID: item.ShotID, Subtitle: item.Subtitle, DurationSeconds: item.DurationSeconds, Prompt: item.Prompt, ReferenceAssetIDs: item.ReferenceAssetIDs, ReferenceImageJobIDs: referenceJobIDs}
			job, err := w.submitter.Generate(ctx, parent.Owner, parent.ProjectID, submissionKey(parent.ID, role, item.AssetID, batchID), input)
			if err != nil {
				return outputs, err
			}
			outputs = append(outputs, job)
		}
		return outputs, nil
	}
	if len(artifact.VideoPlans) == 0 {
		return nil, fmt.Errorf("video-production has no video plans")
	}
	seen := map[string]bool{}
	for _, item := range artifact.VideoPlans {
		if strings.TrimSpace(item.AssetID) == "" || seen[item.AssetID] {
			return outputs, fmt.Errorf("invalid or duplicate video asset id")
		}
		seen[item.AssetID] = true
		input := d.GenerationInput{Mode: d.Video, InputRevisionID: parent.InputRevisionID, SourceJobID: parent.ID, BatchID: batchID, AssetID: item.AssetID, NodeID: item.NodeID, ImageJobIDs: item.ImageJobIDs, SecondsPerImage: item.SecondsPerImage, Frames: item.Frames}
		job, err := w.submitter.Generate(ctx, parent.Owner, parent.ProjectID, submissionKey(parent.ID, role, item.AssetID, batchID), input)
		if err != nil {
			return outputs, err
		}
		outputs = append(outputs, job)
	}
	return outputs, nil
}

// submissionKey is stable for the same deliverable batch while allowing revised assets on retry.
func submissionKey(parentID, role, assetID, batchID string) string {
	sum := sha256.Sum256([]byte(parentID + "\x00" + role + "\x00" + assetID + "\x00" + batchID))
	return hex.EncodeToString(sum[:16])
}
