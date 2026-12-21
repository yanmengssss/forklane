package runtime

import (
	"context"
	"encoding/json"
	"strings"
	"unicode/utf8"

	creative "server-greate/internal/domain/creative"
	d "server-greate/internal/domain/runtime"
)

type creativeReader interface {
	CreativeDocument(context.Context, string, string, string) (creative.Deliverable, error)
}
type revisionReader interface {
	AncestorRevisions(context.Context, string, string, string) (map[string]bool, error)
}

// resolveExternalReferences freezes selected asset image versions for an external request.
func (s *Service) resolveExternalReferences(ctx context.Context, owner, pid, rev string, in *d.GenerationInput) error {
	references := []string{}
	if in.PreserveComposition && in.SourceMediaID != "" {
		references = append(references, in.SourceMediaID)
	}
	if len(in.ReferenceAssetIDs) == 0 {
		if len(references) > 0 {
			for _, id := range in.ReferenceImageJobIDs {
				if id != in.SourceMediaID {
					references = append(references, id)
				}
			}
			in.ReferenceImageJobIDs = references
		}
		return nil
	}
	links, err := s.repo.AssetLinks(ctx, owner, pid, rev)
	if err != nil {
		return err
	}
	known := map[string]bool{}
	for _, link := range links {
		known[link.AssetID] = true
	}
	selected, err := s.repo.AssetSelections(ctx, owner, pid, rev)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, id := range in.ReferenceAssetIDs {
		if seen[id] || !known[id] {
			return d.Fail("invalid", "参考资产无效或重复")
		}
		seen[id] = true
		if imageID := selected[id]; imageID != "" && imageID != in.SourceMediaID {
			references = append(references, imageID)
		}
	}
	in.ReferenceImageJobIDs = references
	return nil
}

// validateCreativeSource checks independent creative provenance and server-owned node scope.
func (s *Service) validateCreativeSource(ctx context.Context, owner, pid, rev string, in d.GenerationInput) error {
	if in.SourceMediaID != "" {
		return s.validateMediaSource(ctx, owner, pid, rev, in)
	}
	if in.SourceDeliverableID == "" {
		return nil
	}
	if in.SourceJobID != "" {
		return d.Fail("invalid", "创作来源只能指定一项")
	}
	reader, ok := s.repo.(creativeReader)
	if !ok {
		return d.Fail("invalid", "创作资料存储未配置")
	}
	document, err := reader.CreativeDocument(ctx, owner, pid, in.SourceDeliverableID)
	if err != nil {
		return err
	}
	if document.RevisionID != rev || document.Source == "imported-outdated" {
		return d.Fail("conflict", "创作资料已过期，请基于当前作品保存新版本")
	}
	if in.AssetKind != "" && document.Kind != "art-direction" {
		return d.Fail("invalid", "资产图片需要美术设定来源")
	}
	if in.NodeID != "" && in.Mode == d.Image {
		if document.Kind != "storyboarding" || in.ShotID == "" || in.BatchID == "" || in.DurationSeconds < 1 {
			return d.Fail("invalid", "分镜图片需要分镜资料、镜头、批次和时长")
		}
		var payload struct {
			NodeBoards map[string]struct {
				Shots []struct {
					ShotID string `json:"shotId"`
				} `json:"shots"`
			} `json:"nodeBoards"`
		}
		if json.Unmarshal(document.Content, &payload) != nil {
			return d.Fail("invalid", "分镜资料无效")
		}
		found := false
		for _, shot := range payload.NodeBoards[in.NodeID].Shots {
			if shot.ShotID == in.ShotID {
				found = true
			}
		}
		if !found {
			return d.Fail("invalid", "镜头不属于所引用分镜资料")
		}
	}
	return nil
}

// validateMediaSource permits explicit edits of an owned inherited asset or storyboard image.
func (s *Service) validateMediaSource(ctx context.Context, owner, pid, rev string, in d.GenerationInput) error {
	if in.SourceJobID != "" || in.SourceDeliverableID != "" || in.Mode != d.Image {
		return d.Fail("invalid", "媒体编辑来源无效")
	}
	source, err := s.repo.Job(ctx, owner, pid, in.SourceMediaID)
	if err != nil {
		return err
	}
	ancestors, err := s.ancestorRevisions(ctx, owner, pid, rev)
	if err != nil {
		return err
	}
	if source.Kind != d.Image || source.Status != d.Succeeded || !ancestors[source.InputRevisionID] {
		return d.Fail("invalid", "只能编辑当前作品继承的已完成图片")
	}
	var original d.GenerationInput
	if json.Unmarshal(source.Input, &original) != nil {
		return d.Fail("invalid", "原图片资料无效")
	}
	if in.NodeID != "" {
		if original.NodeID != in.NodeID || original.ShotID == "" || original.ShotID != in.ShotID || original.BatchID != in.BatchID {
			return d.Fail("invalid", "编辑图片必须保留镜头身份")
		}
	} else {
		link, err := s.repo.AssetLink(ctx, owner, pid, rev, source.ID)
		if err != nil {
			return err
		}
		if link.AssetID != in.AssetID || link.Kind != in.AssetKind {
			return d.Fail("invalid", "编辑图片必须保留资产身份")
		}
	}
	return nil
}

// validateNodeScope ensures new external media refers to an actual node in the requested snapshot.
func (s *Service) validateNodeScope(ctx context.Context, pid, rev string, in d.GenerationInput) error {
	if in.NodeID == "" {
		if in.ShotID != "" {
			return d.Fail("invalid", "镜头必须关联剧情节点")
		}
		return nil
	}
	raw, err := s.repo.RevisionStory(ctx, d.Job{ProjectID: pid, InputRevisionID: rev})
	if err != nil {
		return err
	}
	var nodes map[string]json.RawMessage
	if json.Unmarshal(raw, &nodes) != nil || len(nodes[in.NodeID]) == 0 {
		return d.Fail("invalid", "媒体关联节点不属于当前剧情")
	}
	return nil
}

// ancestorRevisions restricts media reuse to the current revision's immutable ancestry.
func (s *Service) ancestorRevisions(ctx context.Context, owner, pid, revision string) (map[string]bool, error) {
	if reader, ok := s.repo.(revisionReader); ok {
		return reader.AncestorRevisions(ctx, owner, pid, revision)
	}
	return map[string]bool{revision: true}, nil
}

// ProjectMedia returns completed media inherited by current nodes while preserving original provenance.
func (s *Service) ProjectMedia(ctx context.Context, owner, pid string) ([]d.Job, error) {
	revision, err := s.authorize(ctx, owner, pid)
	if err != nil {
		return nil, err
	}
	ancestors, err := s.ancestorRevisions(ctx, owner, pid, revision)
	if err != nil {
		return nil, err
	}
	raw, err := s.repo.RevisionStory(ctx, d.Job{ProjectID: pid, InputRevisionID: revision})
	if err != nil {
		return nil, err
	}
	var nodes map[string]json.RawMessage
	if err = json.Unmarshal(raw, &nodes); err != nil {
		return nil, err
	}
	jobs, err := s.repo.Jobs(ctx, owner, pid)
	if err != nil {
		return nil, err
	}
	items := []d.Job{}
	for _, job := range jobs {
		if !ancestors[job.InputRevisionID] || job.Status != d.Succeeded || job.Kind != d.Image && job.Kind != d.Video {
			continue
		}
		var in d.GenerationInput
		if json.Unmarshal(job.Input, &in) != nil || in.NodeID != "" && len(nodes[in.NodeID]) == 0 {
			continue
		}
		job.EffectiveRevisionID = revision
		job.Outdated = job.InputRevisionID != revision
		var provenance struct {
			ImportedOutdated bool `json:"importedOutdated"`
		}
		_ = json.Unmarshal(job.Result, &provenance)
		job.Outdated = job.Outdated || provenance.ImportedOutdated
		items = append(items, job)
	}
	return items, nil
}

// RegisterMedia registers an already verified server-stored artifact as imported instead of generated.
func (s *Service) RegisterMedia(ctx context.Context, owner, pid, key, id string, in d.GenerationInput, result json.RawMessage) (d.Job, error) {
	_, err := s.authorize(ctx, owner, pid)
	if err != nil {
		return d.Job{}, err
	}
	if key == "" || len(key) > 128 || len(id) != 32 || strings.Trim(id, "0123456789abcdef") != "" || (in.Mode != d.Image && in.Mode != d.Video) || in.InputRevisionID == "" {
		return d.Job{}, d.Fail("invalid", "导入媒体的身份、类型或版本无效")
	}
	if err = s.validateNodeScope(ctx, pid, in.InputRevisionID, in); err != nil {
		return d.Job{}, err
	}
	if in.Mode == d.Image && in.ShotID != "" && (in.DurationSeconds < 1 || in.DurationSeconds > 10) {
		return d.Job{}, d.Fail("invalid", "导入分镜需要镜头 ID 和 1–10 秒时长")
	}
	if in.AssetKind != "" && (in.AssetID == "" || in.AssetName == "" || !d.ValidAssetKind(in.AssetKind)) {
		return d.Job{}, d.Fail("invalid", "导入资产分类无效")
	}
	if in.AssetKind != "" && (in.Mode != d.Image || in.NodeID != "") || utf8.RuneCountInString(in.Subtitle) > 200 || utf8.RuneCountInString(in.Prompt) > 4000 || utf8.RuneCountInString(in.AssetName) > 120 || len(in.BatchID) > 128 || len(in.ShotID) > 128 || len(in.AssetID) > 128 {
		return d.Job{}, d.Fail("invalid", "导入媒体关联或描述无效")
	}
	// Uploaded bytes are self-contained and cannot claim unverified generation dependencies.
	in.ImageJobIDs = nil
	in.ReferenceImageJobIDs = nil
	in.ReferenceAssetIDs = nil
	in.Frames = nil
	in.SecondsPerImage = 0
	in.SourceJobID = ""
	in.SourceDeliverableID = ""
	in.SourceMediaID = ""
	if in.BatchID == "" {
		in.BatchID = "import-" + id
	}
	var metadata map[string]any
	if json.Unmarshal(result, &metadata) != nil || metadata == nil {
		return d.Job{}, d.Fail("invalid", "导入媒体元数据无效")
	}
	metadata["origin"] = "imported"
	metadata["simulated"] = false
	metadata["fileUrl"] = "/api/v1/projects/" + pid + "/generation-runs/" + id + "/file"
	data, _ := json.Marshal(in)
	registered, _ := json.Marshal(metadata)
	job := newJob(owner, pid, in.InputRevisionID, in.Mode, data)
	job.ID = id
	job.Status = d.Succeeded
	job.Result = registered
	writer, ok := s.repo.(interface {
		RegisterImportedMedia(context.Context, d.Job, string) (d.Job, error)
	})
	if !ok {
		return d.Job{}, d.Fail("invalid", "媒体登记未配置")
	}
	return writer.RegisterImportedMedia(ctx, job, key)
}
