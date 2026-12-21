package runtime

import (
	"context"
	"encoding/json"
	"strings"
	"unicode/utf8"

	d "server-greate/internal/domain/runtime"
)

// AssetSelections returns the selected reference image IDs for the current revision.
func (s *Service) AssetSelections(ctx context.Context, owner, pid string) (map[string]string, error) {
	revision, err := s.authorize(ctx, owner, pid)
	if err != nil {
		return nil, err
	}
	return s.repo.AssetSelections(ctx, owner, pid, revision)
}

// AssetLinks returns saved image and prompt associations for the active revision.
func (s *Service) AssetLinks(ctx context.Context, owner, pid string) ([]d.AssetImageLink, error) {
	revision, err := s.authorize(ctx, owner, pid)
	if err != nil {
		return nil, err
	}
	return s.repo.AssetLinks(ctx, owner, pid, revision)
}

// MarkAssetImage adds a completed image to the reusable asset catalog.
func (s *Service) MarkAssetImage(ctx context.Context, owner, pid, imageID, kind, name string) (d.AssetImageLink, error) {
	kind, name = strings.TrimSpace(kind), strings.TrimSpace(name)
	if kind != "character" && kind != "location" && kind != "prop" || name == "" || utf8.RuneCountInString(name) > 120 {
		return d.AssetImageLink{}, d.Fail("invalid", "请选择人物、场景或物品并填写资产名称")
	}
	revision, err := s.authorize(ctx, owner, pid)
	if err != nil {
		return d.AssetImageLink{}, err
	}
	image, err := s.repo.Job(ctx, owner, pid, imageID)
	if err != nil {
		return d.AssetImageLink{}, err
	}
	var input d.GenerationInput
	if json.Unmarshal(image.Input, &input) != nil || image.Kind != d.Image || image.Status != d.Succeeded || image.InputRevisionID != revision || strings.TrimSpace(input.Prompt) == "" {
		return d.AssetImageLink{}, d.Fail("invalid", "只能勾选当前版本已完成的生图")
	}
	assetID := "manual/" + imageID
	if input.AssetKind != "" && input.AssetID != "" {
		assetID = input.AssetID
	}
	if existing, lookupErr := s.repo.AssetLink(ctx, owner, pid, revision, imageID); lookupErr == nil {
		assetID = existing.AssetID
	} else if lookupErr != d.ErrNotFound {
		return d.AssetImageLink{}, lookupErr
	}
	link := d.AssetImageLink{ImageJobID: imageID, AssetID: assetID, Kind: kind, Name: name, Prompt: input.Prompt}
	return link, s.repo.SetAssetLink(ctx, owner, pid, revision, link)
}

// UnmarkAssetImage removes one reference association without deleting its image job.
func (s *Service) UnmarkAssetImage(ctx context.Context, owner, pid, imageID string) error {
	revision, err := s.authorize(ctx, owner, pid)
	if err != nil {
		return err
	}
	return s.repo.RemoveAssetLink(ctx, owner, pid, revision, imageID)
}

// GenerateAssetVersion queues a new image with the identity of an existing art asset.
func (s *Service) GenerateAssetVersion(ctx context.Context, owner, pid, assetID, sourceImageID, key, prompt string) (d.Job, error) {
	if strings.TrimSpace(assetID) == "" || strings.TrimSpace(sourceImageID) == "" || strings.TrimSpace(key) == "" || len(key) > 128 {
		return d.Job{}, d.Fail("invalid", "资产、原图片和幂等键不能为空")
	}
	revision, err := s.authorize(ctx, owner, pid)
	if err != nil {
		return d.Job{}, err
	}
	source, err := s.artAssetImage(ctx, owner, pid, revision, assetID, sourceImageID)
	if err != nil {
		return d.Job{}, err
	}
	var original d.GenerationInput
	if err := json.Unmarshal(source.Input, &original); err != nil {
		return d.Job{}, d.Fail("invalid", "原图片资料无效")
	}
	link, err := s.repo.AssetLink(ctx, owner, pid, revision, sourceImageID)
	if err != nil {
		return d.Job{}, err
	}
	input := d.GenerationInput{Mode: d.Image, InputRevisionID: revision, SourceJobID: original.SourceJobID, SourceDeliverableID: original.SourceDeliverableID, AssetID: assetID, AssetKind: link.Kind, AssetName: link.Name, Prompt: prompt, ReferenceImageJobIDs: []string{sourceImageID}}
	if importedMedia(source) || source.InputRevisionID != revision || original.SourceJobID == "" && original.SourceDeliverableID == "" {
		input.SourceJobID = ""
		input.SourceDeliverableID = ""
		input.SourceMediaID = sourceImageID
	}
	return s.Generate(ctx, owner, pid, key, input)
}

// GenerateShotVersion queues a revised storyboard frame while preserving its node and timing identity.
func (s *Service) GenerateShotVersion(ctx context.Context, owner, pid, sourceImageID, key, prompt string, referenceAssetIDs *[]string, preserveComposition ...bool) (d.Job, error) {
	if strings.TrimSpace(sourceImageID) == "" || strings.TrimSpace(key) == "" || len(key) > 128 {
		return d.Job{}, d.Fail("invalid", "镜头图片和幂等键不能为空")
	}
	revision, err := s.authorize(ctx, owner, pid)
	if err != nil {
		return d.Job{}, err
	}
	source, err := s.repo.Job(ctx, owner, pid, sourceImageID)
	if err != nil {
		return d.Job{}, err
	}
	var original d.GenerationInput
	ancestors, err := s.ancestorRevisions(ctx, owner, pid, revision)
	if err != nil {
		return d.Job{}, err
	}
	if json.Unmarshal(source.Input, &original) != nil || source.Kind != d.Image || source.Status != d.Succeeded || !ancestors[source.InputRevisionID] || original.NodeID == "" || original.ShotID == "" {
		return d.Job{}, d.Fail("invalid", "只能重新生成当前版本已完成的分镜图片")
	}
	if !importedMedia(source) && original.SourceJobID != "" && source.InputRevisionID == revision {
		parent, err := s.repo.Job(ctx, owner, pid, original.SourceJobID)
		if err != nil {
			return d.Job{}, err
		}
		var result struct {
			RoleSkill string `json:"roleSkill"`
		}
		if json.Unmarshal(parent.Result, &result) != nil || parent.Kind != d.Chat || parent.Status != d.Succeeded || parent.InputRevisionID != revision || result.RoleSkill != "storyboarding" {
			return d.Job{}, d.Fail("invalid", "图片不是分镜镜头")
		}
	}
	references := original.ReferenceImageJobIDs
	assetIDs := original.ReferenceAssetIDs
	if referenceAssetIDs != nil {
		links, err := s.repo.AssetLinks(ctx, owner, pid, revision)
		if err != nil {
			return d.Job{}, err
		}
		catalogIDs := map[string]bool{}
		for _, link := range links {
			catalogIDs[link.AssetID] = true
		}
		chosen, err := s.repo.AssetSelections(ctx, owner, pid, revision)
		if err != nil {
			return d.Job{}, err
		}
		references = []string{}
		assetIDs = []string{}
		seen := map[string]bool{}
		for _, assetID := range *referenceAssetIDs {
			if strings.TrimSpace(assetID) == "" || seen[assetID] || !catalogIDs[assetID] {
				return d.Job{}, d.Fail("invalid", "关联资产无效或重复")
			}
			seen[assetID] = true
			assetIDs = append(assetIDs, assetID)
			if imageID := chosen[assetID]; imageID != "" {
				references = append(references, imageID)
			}
		}
	}
	preserve := len(preserveComposition) > 0 && preserveComposition[0]
	if preserve {
		ordered := make([]string, 0, len(references)+1)
		ordered = append(ordered, sourceImageID)
		for _, id := range references {
			if id != sourceImageID {
				ordered = append(ordered, id)
			}
		}
		references = ordered
	}
	input := d.GenerationInput{Mode: d.Image, InputRevisionID: revision, SourceJobID: original.SourceJobID, BatchID: original.BatchID, AssetID: original.AssetID, NodeID: original.NodeID, ShotID: original.ShotID, Subtitle: original.Subtitle, DurationSeconds: original.DurationSeconds, Prompt: prompt, PreserveComposition: preserve, ReferenceAssetIDs: assetIDs, ReferenceImageJobIDs: references}
	if preserve || importedMedia(source) || original.SourceJobID == "" || source.InputRevisionID != revision {
		input.SourceJobID = ""
		input.SourceDeliverableID = ""
		input.SourceMediaID = sourceImageID
	}
	return s.Generate(ctx, owner, pid, key, input)
}

// importedMedia identifies verified imported files whose historical execution sources must not govern subsequent edits.
func importedMedia(job d.Job) bool {
	var provenance struct {
		Origin string `json:"origin"`
	}
	return json.Unmarshal(job.Result, &provenance) == nil && provenance.Origin == "imported"
}

// SelectAssetImage chooses a completed art image without deleting other versions.
func (s *Service) SelectAssetImage(ctx context.Context, owner, pid, assetID, imageID string) error {
	if strings.TrimSpace(assetID) == "" || strings.TrimSpace(imageID) == "" {
		return d.Fail("invalid", "资产和图片不能为空")
	}
	revision, err := s.authorize(ctx, owner, pid)
	if err != nil {
		return err
	}
	if _, err = s.artAssetImage(ctx, owner, pid, revision, assetID, imageID); err != nil {
		return err
	}
	return s.repo.SelectAsset(ctx, owner, pid, revision, assetID, imageID)
}

// artAssetImage verifies image ownership, version, and its saved asset association.
func (s *Service) artAssetImage(ctx context.Context, owner, pid, revision, assetID, imageID string) (d.Job, error) {
	image, err := s.repo.Job(ctx, owner, pid, imageID)
	if err != nil {
		return d.Job{}, err
	}
	ancestors, err := s.ancestorRevisions(ctx, owner, pid, revision)
	if err != nil {
		return d.Job{}, err
	}
	if image.Kind != d.Image || image.Status != d.Succeeded || !ancestors[image.InputRevisionID] {
		return d.Job{}, d.Fail("invalid", "只能选择当前版本已完成的美术参考图")
	}
	link, err := s.repo.AssetLink(ctx, owner, pid, revision, imageID)
	if err != nil {
		return d.Job{}, err
	}
	if link.AssetID != assetID {
		return d.Job{}, d.Fail("invalid", "图片不属于所选资产")
	}
	return image, nil
}
