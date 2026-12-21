package bundle

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"time"

	d "server-greate/internal/domain/bundle"
	c "server-greate/internal/domain/creative"
	r "server-greate/internal/domain/runtime"
	w "server-greate/internal/domain/workspace"
)

type Projects interface {
	Get(context.Context, string, string) (w.Project, error)
}
type Creative interface {
	List(context.Context, string, string) ([]c.Deliverable, error)
}
type Media interface {
	ProjectMedia(context.Context, string, string) ([]r.Job, error)
	AssetSelections(context.Context, string, string) (map[string]string, error)
	AssetLinks(context.Context, string, string) ([]r.AssetImageLink, error)
}
type Files interface {
	Open(context.Context, r.Job) (io.ReadSeekCloser, string, error)
	Save(context.Context, r.Job, []byte) (string, error)
}
type Repository interface {
	Replay(context.Context, string, string, string) (w.Project, bool, error)
	Import(context.Context, Mutation) (w.Project, error)
}
type Mutation struct {
	Owner, Key, Hash string
	Project          w.Project
	Documents        []c.Deliverable
	Jobs             []r.Job
	Selections       map[string]string
}
type Service struct {
	projects Projects
	creative Creative
	media    Media
	files    Files
	repo     Repository
}

// New assembles portable project backup and transactional restore dependencies.
func New(projects Projects, creative Creative, media Media, files Files, repo Repository) *Service {
	return &Service{projects, creative, media, files, repo}
}

// Export freezes editable current content and its available media into a portable JSON bundle.
func (s *Service) Export(ctx context.Context, owner, pid string) (d.Bundle, error) {
	p, err := s.projects.Get(ctx, owner, pid)
	if err != nil {
		return d.Bundle{}, err
	}
	out := d.Bundle{RevisionID: p.RevisionID, Format: d.Format, Version: d.Version, ExportedAt: time.Now().UTC(), Project: d.Project{Title: p.Title, Theme: p.Theme, Style: p.Style, Mode: p.Mode, Story: p.Story, Positions: p.Positions}, Documents: []d.Document{}, Media: []d.Media{}, Warnings: []string{}}
	documents, err := s.creative.List(ctx, owner, pid)
	if err != nil {
		return out, err
	}
	if len(documents) > 200 {
		return out, w.Fail("too_large", "工程包最多包含 200 份创作资料")
	}
	for _, item := range documents {
		out.Documents = append(out.Documents, d.Document{ID: item.ID, Kind: item.Kind, Content: item.Content, Outdated: item.Outdated})
	}
	jobs, err := s.media.ProjectMedia(ctx, owner, pid)
	if err != nil {
		return out, err
	}
	links, err := s.media.AssetLinks(ctx, owner, pid)
	if err != nil {
		return out, err
	}
	assetLinks := map[string]r.AssetImageLink{}
	for _, link := range links {
		assetLinks[link.ImageJobID] = link
	}
	mediaIDs := map[string]bool{}
	var total int64
	for _, job := range jobs {
		if job.Status != r.Succeeded {
			continue
		}
		reader, _, err := s.files.Open(ctx, job)
		if err != nil {
			return out, w.Fail("missing_asset", "工程包含无法读取的媒体文件")
		}
		data, readErr := io.ReadAll(io.LimitReader(reader, d.MaxMediaBytes-total+1))
		reader.Close()
		if readErr != nil {
			return out, readErr
		}
		total += int64(len(data))
		if total > d.MaxMediaBytes {
			return out, w.Fail("too_large", "工程媒体总量超过 128 MiB")
		}
		if len(data) > 32<<20 {
			return out, w.Fail("too_large", "工程包的单个媒体文件不能超过 32 MiB")
		}
		var input r.GenerationInput
		var flags struct {
			Simulated           bool `json:"simulated"`
			UsesSimulatedImages bool `json:"usesSimulatedImages"`
			CaptionsBurned      bool `json:"captionsBurned"`
		}
		if json.Unmarshal(job.Input, &input) != nil {
			return out, w.Fail("invalid_input", "媒体关联损坏")
		}
		if link, ok := assetLinks[job.ID]; ok {
			input.AssetID = link.AssetID
			input.AssetKind = link.Kind
			input.AssetName = link.Name
			input.Prompt = link.Prompt
		}
		mediaIDs[job.ID] = true
		_ = json.Unmarshal(job.Result, &flags)
		out.Media = append(out.Media, d.Media{ID: job.ID, Kind: job.Kind, Input: input, DataBase64: base64.StdEncoding.EncodeToString(data), Simulated: flags.Simulated, UsesSimulatedImages: flags.UsesSimulatedImages, CaptionsBurned: flags.CaptionsBurned, Outdated: job.Outdated})
	}
	out.Selections, err = s.media.AssetSelections(ctx, owner, pid)
	if err != nil {
		return out, err
	}
	for _, id := range out.Selections {
		if !mediaIDs[id] {
			return out, w.Fail("missing_asset", "选用素材未包含在工程快照中，请减少历史任务或重新选用素材")
		}
	}
	var nodes map[string]struct {
		Poster string `json:"poster"`
	}
	_ = json.Unmarshal(p.Story, &nodes)
	for _, node := range nodes {
		if node.Poster != "" {
			out.Warnings = append(out.Warnings, "手动上传的外部封面保留原引用；跨账号导入后可能需要重新上传。")
			break
		}
	}
	latest, err := s.projects.Get(ctx, owner, pid)
	if err != nil {
		return out, err
	}
	if latest.RevisionID != p.RevisionID || latest.LayoutVersion != p.LayoutVersion || latest.EventCursor != p.EventCursor {
		return out, w.Fail("revision_conflict", "导出期间作品已更新，请重试")
	}
	return out, nil
}
