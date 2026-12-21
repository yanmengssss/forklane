package export

import (
	"cmp"
	"context"
	"encoding/json"
	"net/url"
	"sort"

	d "server-greate/internal/domain/runtime"
	w "server-greate/internal/domain/workspace"
)

// Production reports metadata coverage without treating it as a visual or audio review.
type Production struct {
	RevisionID string                   `json:"revisionId"`
	Nodes      map[string]*NodeCoverage `json:"nodes"`
	Missing    []string                 `json:"missingVideoNodeIds"`
	Review     []string                 `json:"reviewVideoNodeIds"`
	Current    int                      `json:"currentVideos"`
	StoryReady bool                     `json:"storyReady"`
	PlayURL    string                   `json:"playUrl,omitempty"`
}

type NodeCoverage struct {
	BatchID     string `json:"batchId,omitempty"`
	Shots       int    `json:"shotCount"`
	ReviewShots int    `json:"reviewShotCount"`
	VideoID     string `json:"videoJobId,omitempty"`
	CoverID     string `json:"posterJobId,omitempty"`
	Outdated    bool   `json:"videoOutdated,omitempty"`
	Simulated   bool   `json:"videoSimulated,omitempty"`
}

type productionView struct {
	project w.Project
	nodes   map[string]json.RawMessage
	report  Production
}

// ProductionStatus resolves the exact media candidates used by the player for the authorized owner.
func (s *Service) ProductionStatus(ctx context.Context, owner, pid, revision string) (Production, error) {
	v, err := s.inspect(ctx, owner, pid, revision)
	return v.report, err
}

// Stream builds a lightweight authenticated player with one file request per scene.
func (s *Service) Stream(ctx context.Context, owner, pid, revision string) ([]byte, error) {
	v, err := s.inspect(ctx, owner, pid, revision)
	if err != nil {
		return nil, err
	}
	if v.report.PlayURL == "" {
		return nil, w.Fail("invalid_story", "剧情或视频尚未就绪，请检查缺失、过期或模拟的节点视频")
	}
	media := map[string]map[string]string{"images": {}, "videos": {}}
	prefix := "/api/v1/projects/" + url.PathEscape(pid) + "/generation-runs/"
	videos := map[string]string{}
	for id, n := range v.report.Nodes {
		videos[id] = n.VideoID
		media["videos"][id] = prefix + url.PathEscape(n.VideoID) + "/file"
		if n.CoverID != "" {
			media["images"][id] = prefix + url.PathEscape(n.CoverID) + "/file"
		}
	}
	return s.buildPlayer(ctx, owner, v.project, v.nodes, media, "stream-"+pid+"-"+v.project.RevisionID, videos)
}

// inspect rejects revision drift before returning any media from the second read.
func (s *Service) inspect(ctx context.Context, owner, pid, revision string) (productionView, error) {
	var v productionView
	p, err := s.projects.Get(ctx, owner, pid)
	if err != nil {
		return v, err
	}
	if revision != "" && revision != p.RevisionID {
		return v, w.Fail("conflict", "作品版本已变化，请刷新后重试")
	}
	if err = json.Unmarshal(p.Story, &v.nodes); err != nil {
		return v, err
	}
	jobs, err := s.mediaJobs(ctx, owner, pid)
	if err != nil {
		return v, err
	}
	last, err := s.projects.Get(ctx, owner, pid)
	if err != nil {
		return v, err
	}
	if last.RevisionID != p.RevisionID {
		return v, w.Fail("conflict", "作品版本已变化，请刷新后重试")
	}
	v.project = p
	v.report = coverage(p, v.nodes, jobs)
	return v, nil
}

// simulatedMedia includes videos rendered from simulated frames.
func simulatedMedia(job d.Job) bool {
	var result struct {
		Simulated           bool `json:"simulated"`
		UsesSimulatedImages bool `json:"usesSimulatedImages"`
	}
	_ = json.Unmarshal(job.Result, &result)
	return result.Simulated || result.UsesSimulatedImages
}

// coverage counts only the newest batch and one successful image per shot, in export selection order.
func coverage(p w.Project, nodes map[string]json.RawMessage, jobs []d.Job) Production {
	valid := w.ValidateStory(p.Story)
	r := Production{RevisionID: p.RevisionID, Nodes: map[string]*NodeCoverage{}, Missing: []string{}, Review: []string{}, StoryReady: valid.Valid && valid.Complete}
	selected := selectMedia(jobs, p.RevisionID, nodes)
	seen := map[string]map[string]bool{}
	bindings := map[string]map[string]bool{}
	edited := map[string]bool{}
	for id := range nodes {
		video := selected[id][d.Video]
		n := &NodeCoverage{VideoID: video.ID, CoverID: selected[id][d.Image].ID, Outdated: video.Outdated, Simulated: simulatedMedia(video)}
		r.Nodes[id] = n
		seen[id] = map[string]bool{}
		var in d.GenerationInput
		if json.Unmarshal(video.Input, &in) == nil && (len(in.ImageJobIDs) > 0 || len(in.Frames) > 0) {
			edited[id] = in.Audio != nil && in.Audio.Edit != nil
			bindings[id] = map[string]bool{}
			for _, key := range in.ImageJobIDs {
				bindings[id][key] = true
			}
			for _, frame := range in.Frames {
				bindings[id][frame.ImageJobID] = true
			}
		}
	}
	for _, j := range jobs {
		if j.Kind != d.Image || j.Status != d.Succeeded || cmp.Or(j.EffectiveRevisionID, j.InputRevisionID) != p.RevisionID {
			continue
		}
		var in d.GenerationInput
		if json.Unmarshal(j.Input, &in) != nil || in.ShotID == "" {
			continue
		}
		n := r.Nodes[in.NodeID]
		if n == nil {
			continue
		}
		batch := cmp.Or(in.BatchID, in.SourceJobID, j.ID)
		if n.BatchID == "" {
			n.BatchID = batch
		}
		if n.BatchID != batch || seen[in.NodeID][in.ShotID] {
			continue
		}
		seen[in.NodeID][in.ShotID] = true
		n.Shots++
		if j.Outdated || simulatedMedia(j) {
			n.ReviewShots++
		}
		// Edited videos deliberately omit shots, but every used source must still be current.
		if edited[in.NodeID] {
			delete(bindings[in.NodeID], j.ID)
		} else if refs := bindings[in.NodeID]; refs != nil && !refs[j.ID] {
			n.Outdated = true
		}
	}
	for id, n := range r.Nodes {
		if edited[id] && len(bindings[id]) != 0 {
			n.Outdated = true
		}
		switch {
		case n.VideoID == "":
			r.Missing = append(r.Missing, id)
		case n.Outdated || n.Simulated:
			r.Review = append(r.Review, id)
		default:
			r.Current++
		}
	}
	sort.Strings(r.Missing)
	sort.Strings(r.Review)
	if r.StoryReady && r.Current > 0 && r.Current == len(nodes) {
		r.PlayURL = "/api/v1/projects/" + url.PathEscape(p.ID) + "/play?revisionId=" + url.QueryEscape(p.RevisionID)
	}
	return r
}
