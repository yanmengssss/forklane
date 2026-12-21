package export

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	runtime "server-greate/internal/domain/runtime"
	workspace "server-greate/internal/domain/workspace"
)

const maxMediaBytes int64 = 256 << 20

type Projects interface {
	Get(context.Context, string, string) (workspace.Project, error)
}
type Jobs interface {
	Jobs(context.Context, string, string) ([]runtime.Job, error)
}
type Artifacts interface {
	Open(context.Context, runtime.Job) (io.ReadSeekCloser, string, error)
}
type Files interface {
	Save(context.Context, string, string, string, []byte) error
	Open(context.Context, string, string, string) (io.ReadSeekCloser, error)
}
type Service struct {
	plans     Plans
	projects  Projects
	jobs      Jobs
	artifacts Artifacts
	files     Files
}
type Result struct {
	ID         string `json:"id"`
	RevisionID string `json:"revisionId"`
	Size       int    `json:"size"`
}

// New assembles the immutable single-file export use case.
func New(projects Projects, jobs Jobs, artifacts Artifacts, files Files) *Service {
	return &Service{projects: projects, jobs: jobs, artifacts: artifacts, files: files}
}

// Create freezes a valid project revision and embeds its playable media in one HTML file.
func (s *Service) Create(ctx context.Context, owner, projectID, revisionID string) (Result, error) {
	project, err := s.projects.Get(ctx, owner, projectID)
	if err != nil {
		return Result{}, err
	}
	if revisionID == "" || project.RevisionID != revisionID {
		return Result{}, workspace.Fail("conflict", "作品尚未保存或版本已变化，请保存后重试")
	}
	validation := workspace.ValidateStory(project.Story)
	if !validation.Valid || !validation.Complete {
		return Result{}, workspace.Fail("invalid_story", "剧情图尚未通过完整校验，请先修复分支和结局")
	}
	var story map[string]json.RawMessage
	if err = json.Unmarshal(project.Story, &story); err != nil {
		return Result{}, err
	}
	jobs, err := s.mediaJobs(ctx, owner, projectID)
	if err != nil {
		return Result{}, err
	}
	selected := selectMedia(jobs, revisionID, story)
	for nodeID, raw := range story {
		var scene struct {
			Poster string `json:"poster"`
		}
		if err = json.Unmarshal(raw, &scene); err != nil {
			return Result{}, err
		}
		if scene.Poster != "" && selected[nodeID][runtime.Image].ID == "" && selected[nodeID][runtime.Video].ID == "" {
			return Result{}, workspace.Fail("missing_asset", fmt.Sprintf("片段 %s 的封面尚未生成可内嵌媒体", nodeID))
		}
	}
	media := struct {
		Images map[string]string `json:"images"`
		Videos map[string]string `json:"videos"`
	}{Images: map[string]string{}, Videos: map[string]string{}}
	var total int64
	for nodeID, kinds := range selected {
		for _, kind := range []string{runtime.Image, runtime.Video} {
			job := kinds[kind]
			if job.ID == "" {
				continue
			}
			if err = ctx.Err(); err != nil {
				return Result{}, err
			}
			reader, mime, openErr := s.artifacts.Open(ctx, job)
			if openErr != nil {
				return Result{}, workspace.Fail("missing_asset", fmt.Sprintf("片段 %s 的媒体不可读取", nodeID))
			}
			remaining := maxMediaBytes - total
			data, readErr := io.ReadAll(io.LimitReader(reader, remaining+1))
			reader.Close()
			if readErr != nil {
				return Result{}, readErr
			}
			if int64(len(data)) > remaining {
				return Result{}, workspace.Fail("too_large", "媒体总量超过单文件导出上限 256 MB")
			}
			total += int64(len(data))
			uri := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
			if kind == runtime.Image {
				media.Images[nodeID] = uri
			} else {
				media.Videos[nodeID] = uri
			}
		}
	}
	id := workspace.ID()
	videos := map[string]string{}
	for node, kinds := range selected {
		videos[node] = kinds[runtime.Video].ID
	}
	html, err := s.buildPlayer(ctx, owner, project, story, media, id, videos)
	if err != nil {
		return Result{}, err
	}
	latest, err := s.projects.Get(ctx, owner, projectID)
	if err != nil {
		return Result{}, err
	}
	if latest.RevisionID != revisionID || latest.EventCursor != project.EventCursor {
		return Result{}, workspace.Fail("conflict", "导出期间作品已更新，请重试")
	}
	if err = s.files.Save(ctx, owner, projectID, id, html); err != nil {
		return Result{}, err
	}
	return Result{ID: id, RevisionID: revisionID, Size: len(html)}, nil
}

// exportTitle extracts a short display name from a project's descriptive title.
func exportTitle(title string) string {
	name, _, _ := strings.Cut(strings.TrimSpace(title), "：")
	name, _, _ = strings.Cut(name, ":")
	if name == "" {
		return "互动作品"
	}
	return name
}

// playerStory converts supported legacy edges and endings into the standalone player's shape.
func playerStory(raw json.RawMessage) (json.RawMessage, error) {
	var nodes map[string]map[string]json.RawMessage
	if err := json.Unmarshal(raw, &nodes); err != nil {
		return nil, err
	}
	for _, scene := range nodes {
		var autoNext, kind string
		_ = json.Unmarshal(scene["autoNext"], &autoNext)
		_ = json.Unmarshal(scene["type"], &kind)
		if kind == "ending" && len(scene["ending"]) == 0 {
			scene["ending"] = json.RawMessage(`true`)
		}
		var choices []map[string]json.RawMessage
		_ = json.Unmarshal(scene["choices"], &choices)
		if autoNext != "" && len(choices) == 0 {
			choices = []map[string]json.RawMessage{{"text": json.RawMessage(`"继续"`), "next": scene["autoNext"]}}
		}
		for _, choice := range choices {
			if len(choice["next"]) == 0 {
				choice["next"] = choice["targetId"]
			}
		}
		if len(choices) > 0 {
			scene["choices"], _ = json.Marshal(choices)
		}
	}
	return json.Marshal(nodes)
}

// Open authorizes an existing project before returning its frozen export file.
func (s *Service) Open(ctx context.Context, owner, projectID, exportID string) (io.ReadSeekCloser, error) {
	if _, err := s.projects.Get(ctx, owner, projectID); err != nil {
		return nil, err
	}
	return s.files.Open(ctx, owner, projectID, exportID)
}

// selectMedia chooses the newest successful image and video for each current node.
func selectMedia(jobs []runtime.Job, revisionID string, story map[string]json.RawMessage) map[string]map[string]runtime.Job {
	sort.SliceStable(jobs, func(i, j int) bool { return jobs[i].CreatedAt.After(jobs[j].CreatedAt) })
	selected := map[string]map[string]runtime.Job{}
	imagesByID := map[string]runtime.Job{}
	covers := map[string]runtime.Job{}
	for _, job := range jobs {
		if (job.InputRevisionID != revisionID && job.EffectiveRevisionID != revisionID) || job.Status != runtime.Succeeded || (job.Kind != runtime.Video && job.Kind != runtime.Image) {
			continue
		}
		var input struct {
			NodeID string `json:"nodeId"`
			ShotID string `json:"shotId"`
		}
		if json.Unmarshal(job.Input, &input) != nil || input.NodeID == "" {
			continue
		}
		if _, ok := story[input.NodeID]; !ok {
			continue
		}
		if selected[input.NodeID] == nil {
			selected[input.NodeID] = map[string]runtime.Job{}
		}
		if selected[input.NodeID][job.Kind].ID == "" {
			selected[input.NodeID][job.Kind] = job
		}
		if job.Kind == runtime.Image {
			imagesByID[job.ID] = job
			if input.ShotID == "" && covers[input.NodeID].ID == "" {
				var result struct {
					Origin string `json:"origin"`
				}
				if json.Unmarshal(job.Result, &result) == nil && result.Origin == "imported" {
					covers[input.NodeID] = job
				}
			}
		}
	}
	for nodeID, kinds := range selected {
		// Keep an explicit cover when later storyboard imports have no video frame binding.
		if cover, ok := covers[nodeID]; ok {
			kinds[runtime.Image] = cover
		}
		video := kinds[runtime.Video]
		if video.ID == "" {
			continue
		}
		var input runtime.GenerationInput
		if json.Unmarshal(video.Input, &input) != nil {
			continue
		}
		imageID := ""
		if len(input.Frames) > 0 {
			imageID = input.Frames[0].ImageJobID
		} else if len(input.ImageJobIDs) > 0 {
			imageID = input.ImageJobIDs[0]
		}
		if image := imagesByID[imageID]; image.ID != "" {
			var imageInput runtime.GenerationInput
			if json.Unmarshal(image.Input, &imageInput) == nil && imageInput.NodeID == nodeID {
				kinds[runtime.Image] = image
			}
		}
	}
	return selected
}

// referenceStory supplies the source player's poster, ending, and memory fields from a validated story.
func referenceStory(raw json.RawMessage) (json.RawMessage, map[string]string, error) {
	prepared, err := playerStory(raw)
	if err != nil {
		return nil, nil, err
	}
	var nodes map[string]map[string]json.RawMessage
	if err = json.Unmarshal(prepared, &nodes); err != nil {
		return nil, nil, err
	}
	endingNames := map[string]string{}
	for nodeID, scene := range nodes {
		scene["poster"], _ = json.Marshal(nodeID)
		var title string
		_ = json.Unmarshal(scene["title"], &title)
		if len(scene["ending"]) > 0 && string(scene["ending"]) != "null" && string(scene["ending"]) != "false" {
			scene["ending"], _ = json.Marshal(nodeID)
			endingNames[nodeID] = title
		}
		var choices []map[string]json.RawMessage
		_ = json.Unmarshal(scene["choices"], &choices)
		for _, choice := range choices {
			if len(choice["memory"]) == 0 {
				choice["memory"] = choice["text"]
			}
		}
		if len(choices) > 0 {
			scene["choices"], _ = json.Marshal(choices)
		}
	}
	out, err := json.Marshal(nodes)
	return out, endingNames, err
}

// mediaJobs prefers effective media without querying full job history twice.
func (s *Service) mediaJobs(ctx context.Context, owner, projectID string) ([]runtime.Job, error) {
	if reader, ok := s.jobs.(interface {
		ProjectMedia(context.Context, string, string) ([]runtime.Job, error)
	}); ok {
		return reader.ProjectMedia(ctx, owner, projectID)
	}
	return s.jobs.Jobs(ctx, owner, projectID)
}

// buildPlayer shares the same story, progress and display logic for inline and streamed playback.
func (s *Service) buildPlayer(ctx context.Context, owner string, project workspace.Project, story map[string]json.RawMessage, media any, id string, videos map[string]string) ([]byte, error) {
	playableStory, endingNames, err := referenceStory(project.Story)
	if err != nil {
		return nil, err
	}
	displayTitle := exportTitle(project.Title)
	config := struct {
		Transcripts map[string][]string `json:"transcripts,omitempty"`
		Afterword   *afterword          `json:"afterword,omitempty"`
		Title       string              `json:"title"`
		Heading     string              `json:"heading"`
		Eyebrow     string              `json:"eyebrow"`
		Intro       string              `json:"intro"`
		EndingCopy  string              `json:"endingCopy"`
		EndingNames map[string]string   `json:"endingNames"`
		StorageKey  string              `json:"storageKey"`
	}{Title: displayTitle, Heading: displayTitle, Eyebrow: "一段由你决定的故事", EndingCopy: "你走过的路，都留在了人生手记里。", EndingNames: endingNames, StorageKey: "forklane-export-" + id}
	config.Afterword, config.Transcripts, err = s.playerNotes(ctx, owner, project, videos)
	if err != nil {
		return nil, err
	}
	var start struct {
		Title string   `json:"title"`
		Lines []string `json:"lines"`
	}
	_ = json.Unmarshal(story["start"], &start)
	if start.Title != "" {
		config.Heading = start.Title
	}
	if len(start.Lines) > 0 {
		config.Intro = strings.Join(start.Lines[:min(2, len(start.Lines))], "\n")
		if strings.HasPrefix(strings.TrimSpace(start.Lines[0]), "△") {
			config.Heading = displayTitle
			config.Intro = start.Title
		}
	}
	if project.Theme != "" && len([]rune(project.Theme)) <= 24 {
		config.Eyebrow = project.Theme
	}
	storyJSON := []byte(playableStory)
	mediaJSON, err := json.Marshal(media)
	if err != nil {
		return nil, err
	}
	configJSON, err := json.Marshal(config)
	if err != nil {
		return nil, err
	}
	return renderHTML(storyJSON, mediaJSON, configJSON), nil
}
