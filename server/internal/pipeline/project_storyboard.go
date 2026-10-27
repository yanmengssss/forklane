package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sort"

	"golang.org/x/sync/errgroup"

	d "server-greate/internal/domain/runtime"
)

type nodeStoryboardOutcome struct {
	board json.RawMessage
	jobs  []d.Job
}

// completeProjectStoryboard generates and checks one model-authored board per story node under one user request.
func (w *Worker) completeProjectStoryboard(ctx context.Context, parent d.Job, input d.SendInput) (json.RawMessage, string, error) {
	rawStory, err := w.queue.RevisionStory(ctx, parent)
	if err != nil {
		return nil, "", err
	}
	var story map[string]json.RawMessage
	if err = json.Unmarshal(rawStory, &story); err != nil {
		return nil, "", err
	}
	if len(story) == 0 {
		return nil, "", fmt.Errorf("current revision has no story nodes")
	}
	ids := make([]string, 0, len(story))
	for id := range story {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	w.recordStoryboardStep(ctx, parent, "stage", fmt.Sprintf("开始为全部 %d 个剧情节点制作分镜", len(ids)))
	outcomes := make([]nodeStoryboardOutcome, len(ids))
	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(3)
	for index, id := range ids {
		group.Go(func() error {
			if err := groupCtx.Err(); err != nil {
				return err
			}
			name := storyboardNodeName(id, story[id])
			w.recordStoryboardStep(groupCtx, parent, "node_started", fmt.Sprintf("正在设计《%s》的分镜", name))
			outcome, nodeErr := w.storyboardNode(groupCtx, parent, id, story[id])
			if nodeErr != nil {
				if groupCtx.Err() == nil {
					w.recordStoryboardStep(ctx, parent, "node_failed", fmt.Sprintf("《%s》分镜未完成", name))
				}
				return fmt.Errorf("storyboard node %s: %w", id, nodeErr)
			}
			outcomes[index] = outcome
			w.recordStoryboardStep(groupCtx, parent, "node_completed", fmt.Sprintf("《%s》分镜完成，已提交 %d 张镜头图", name, len(outcome.jobs)))
			return nil
		})
	}
	if err = group.Wait(); err != nil {
		return nil, "", err
	}
	w.recordStoryboardStep(ctx, parent, "stage", fmt.Sprintf("全部 %d 个节点分镜完成", len(ids)))
	boards := make(map[string]json.RawMessage, len(ids))
	mediaJobs := make([]d.Job, 0)
	for index, id := range ids {
		boards[id] = outcomes[index].board
		mediaJobs = append(mediaJobs, outcomes[index].jobs...)
	}
	reply := fmt.Sprintf("已为全部 %d 个剧情节点完成分镜，并提交 %d 个镜头的生图任务。", len(ids), len(mediaJobs))
	deliverable, err := json.Marshal(map[string]any{
		"reply": reply, "sourceRevisionId": parent.InputRevisionID,
		"assumptions": []string{}, "issues": []string{}, "nodeBoards": boards,
		"assetReferences": map[string]any{"source": "per-node-storyboard"}, "audioCues": []string{},
	})
	if err != nil {
		return nil, "", err
	}
	if err = validateMediaScope(string(deliverable), "storyboarding", scopedMediaRequest(input), story); err != nil {
		return nil, "", err
	}
	result, err := json.Marshal(map[string]any{
		"provider": "per-node-agent", "reply": reply, "deliverable": json.RawMessage(deliverable),
		"mediaJobs": mediaJobs, "inputRevisionId": parent.InputRevisionID, "roleSkill": "storyboarding",
	})
	return result, reply, err
}

// storyboardNodeName resolves a short scene title for progress labels without trusting its full content.
func storyboardNodeName(id string, raw json.RawMessage) string {
	var scene struct {
		Title string `json:"title"`
	}
	if json.Unmarshal(raw, &scene) != nil || scene.Title == "" {
		return id
	}
	name := []rune(scene.Title)
	if len(name) > 32 {
		name = name[:32]
	}
	return string(name)
}

// recordStoryboardStep persists a parent-task milestone without interrupting creative work on telemetry failure.
func (w *Worker) recordStoryboardStep(ctx context.Context, job d.Job, kind, label string) {
	if recorder, ok := w.queue.(interface {
		AppendProgress(context.Context, d.Job, string, string) error
	}); ok {
		if err := recorder.AppendProgress(ctx, job, kind, label); err != nil && ctx.Err() == nil {
			log.Printf("storyboard progress failed for job %s: %v", job.ID, err)
		}
	}
}

// storyboardNode asks the model to storyboard one scene and returns its validated board and queued images.
func (w *Worker) storyboardNode(ctx context.Context, parent d.Job, id string, scene json.RawMessage) (nodeStoryboardOutcome, error) {
	childContext, err := json.Marshal(map[string]any{
		"task": "storyboard-node", "scope": "node", "nodeId": id,
		"scene": scene, "inputRevisionId": parent.InputRevisionID,
	})
	if err != nil {
		return nodeStoryboardOutcome{}, err
	}
	childInput := d.SendInput{
		Content: fmt.Sprintf("请为当前剧本的节点 %s 制作分镜，依据该节点的剧情节奏决定镜头数量与内容，为每镜提供有叙事作用的画面和可直接生图的提示词。", id),
		Context: childContext,
	}
	childRaw, err := json.Marshal(childInput)
	if err != nil {
		return nodeStoryboardOutcome{}, err
	}
	child := parent
	child.Input = childRaw
	result, _, err := w.chat(ctx, child)
	if err != nil {
		return nodeStoryboardOutcome{}, err
	}
	var output struct {
		Deliverable json.RawMessage `json:"deliverable"`
		MediaJobs   []d.Job         `json:"mediaJobs"`
	}
	if err = json.Unmarshal(result, &output); err != nil {
		return nodeStoryboardOutcome{}, err
	}
	var artifact struct {
		NodeBoards map[string]json.RawMessage `json:"nodeBoards"`
	}
	if err = json.Unmarshal(output.Deliverable, &artifact); err != nil {
		return nodeStoryboardOutcome{}, err
	}
	board, ok := artifact.NodeBoards[id]
	if !ok {
		return nodeStoryboardOutcome{}, fmt.Errorf("board is absent from the model deliverable")
	}
	return nodeStoryboardOutcome{board: board, jobs: output.MediaJobs}, nil
}
