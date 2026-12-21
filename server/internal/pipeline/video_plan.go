package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	d "server-greate/internal/domain/runtime"
)

type videoShot struct {
	ID              string
	JobID           string
	Status          string
	Subtitle        string
	DurationSeconds int
}

// completeVideoTask compiles current image jobs into scoped node videos without asking a model to invent job IDs.
func (w *Worker) completeVideoTask(ctx context.Context, parent d.Job, input d.SendInput) (json.RawMessage, string, error) {
	reader, ok := w.queue.(interface {
		Jobs(context.Context, string, string) ([]d.Job, error)
	})
	if !ok {
		return nil, "", fmt.Errorf("media job list is unavailable")
	}
	rawStory, err := w.queue.RevisionStory(ctx, parent)
	if err != nil {
		return nil, "", err
	}
	var story map[string]json.RawMessage
	if err = json.Unmarshal(rawStory, &story); err != nil {
		return nil, "", err
	}
	jobs, err := reader.Jobs(ctx, parent.Owner, parent.ProjectID)
	if err != nil {
		return nil, "", err
	}
	plans, err := buildVideoPlans(scopedMediaRequest(input), story, jobs, parent.InputRevisionID)
	if err != nil {
		return nil, "", err
	}
	reply := fmt.Sprintf("已按当前版本的分镜图片提交 %d 个节点视频任务。", len(plans))
	deliverable, err := json.Marshal(map[string]any{"reply": reply, "sourceRevisionId": parent.InputRevisionID, "assumptions": []string{}, "issues": []string{}, "videoPlans": plans})
	if err != nil {
		return nil, "", err
	}
	mediaJobs, err := w.submitRoleMedia(ctx, parent, "video-production", deliverable)
	if err != nil {
		return nil, "", err
	}
	result, err := json.Marshal(map[string]any{"provider": "local", "model": "verified-media-jobs", "reply": reply, "deliverable": json.RawMessage(deliverable), "mediaJobs": mediaJobs, "inputRevisionId": parent.InputRevisionID, "roleSkill": "video-production"})
	return result, reply, err
}

// buildVideoPlans selects the latest complete shot batch for every node in the requested scope.
func buildVideoPlans(scope mediaScope, story map[string]json.RawMessage, jobs []d.Job, revisionID string) ([]videoPlan, error) {
	expected := map[string]bool{}
	if scope.Scope == "node" {
		if _, ok := story[scope.NodeID]; !ok {
			return nil, fmt.Errorf("selected node is missing from the current revision")
		}
		expected[scope.NodeID] = true
	} else if scope.Scope == "all" {
		for id := range story {
			expected[id] = true
		}
	} else {
		return nil, fmt.Errorf("video scope is invalid")
	}
	batches := map[string]string{}
	shots := map[string]map[string]videoShot{}
	for _, job := range jobs {
		if job.Kind != d.Image || job.InputRevisionID != revisionID {
			continue
		}
		var source d.GenerationInput
		if json.Unmarshal(job.Input, &source) != nil || !expected[source.NodeID] || source.ShotID == "" {
			continue
		}
		batch := source.BatchID
		if batch == "" {
			batch = source.SourceJobID
		}
		if batch == "" {
			batch = job.ID
		}
		if batches[source.NodeID] != "" && batches[source.NodeID] != batch {
			continue
		}
		batches[source.NodeID] = batch
		if shots[source.NodeID] == nil {
			shots[source.NodeID] = map[string]videoShot{}
		}
		candidate := videoShot{ID: source.ShotID, JobID: job.ID, Status: job.Status, Subtitle: source.Subtitle, DurationSeconds: source.DurationSeconds}
		previous, found := shots[source.NodeID][source.ShotID]
		if !found || previous.Status != d.Succeeded && candidate.Status == d.Succeeded {
			shots[source.NodeID][source.ShotID] = candidate
		}
	}
	ids := make([]string, 0, len(expected))
	for id := range expected {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	plans := make([]videoPlan, 0, len(ids))
	for _, id := range ids {
		items := make([]videoShot, 0, len(shots[id]))
		for _, item := range shots[id] {
			items = append(items, item)
		}
		if len(items) < 2 || len(items) > d.MaxVideoFrames {
			return nil, fmt.Errorf("node %s needs 2 to 64 completed shot images", id)
		}
		sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
		imageIDs := make([]string, 0, len(items))
		frames := make([]d.VideoFrame, 0, len(items))
		seen := map[string]bool{}
		for _, item := range items {
			if item.Status != d.Succeeded {
				return nil, fmt.Errorf("node %s has unfinished shot images", id)
			}
			if seen[item.ID] {
				return nil, fmt.Errorf("node %s has duplicate shot IDs", id)
			}
			seen[item.ID] = true
			imageIDs = append(imageIDs, item.JobID)
			duration := item.DurationSeconds
			if duration < 1 || duration > 10 {
				duration = 4
			}
			frames = append(frames, d.VideoFrame{ImageJobID: item.JobID, ShotID: item.ID, Subtitle: item.Subtitle, DurationSeconds: duration})
		}
		plans = append(plans, videoPlan{AssetID: id + "/video", NodeID: id, ImageJobIDs: imageIDs, SecondsPerImage: 4, Frames: frames})
	}
	return plans, nil
}
