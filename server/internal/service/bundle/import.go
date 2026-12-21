package bundle

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	d "server-greate/internal/domain/bundle"
	c "server-greate/internal/domain/creative"
	r "server-greate/internal/domain/runtime"
	w "server-greate/internal/domain/workspace"
	"server-greate/internal/service/mediaimport"
)

// Import validates a portable bundle and publishes its remapped content in one database transaction.
func (s *Service) Import(ctx context.Context, owner, key string, input d.Bundle) (w.Project, error) {
	if strings.TrimSpace(key) == "" || len(key) > 128 {
		return w.Project{}, w.Fail("invalid_input", "导入需要有效幂等键")
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return w.Project{}, err
	}
	digest := sha256.Sum256(raw)
	fingerprint := hex.EncodeToString(digest[:])
	if old, found, err := s.repo.Replay(ctx, owner, key, fingerprint); err != nil || found {
		return old, err
	}
	m, files, err := prepare(input)
	if err != nil {
		return w.Project{}, err
	}
	m.Owner, m.Key, m.Hash = owner, key, fingerprint
	for i := range m.Jobs {
		m.Jobs[i].Owner = owner
		objectKey, err := s.files.Save(ctx, m.Jobs[i], files[m.Jobs[i].ID])
		if err != nil {
			return w.Project{}, err
		}
		var result map[string]any
		if err = json.Unmarshal(m.Jobs[i].Result, &result); err != nil {
			return w.Project{}, err
		}
		result["objectKey"] = objectKey
		m.Jobs[i].Result, err = json.Marshal(result)
		if err != nil {
			return w.Project{}, err
		}
	}
	return s.repo.Import(ctx, m)
}

// prepare checks all references and allocates fresh identities without trusting imported ownership or paths.
func prepare(input d.Bundle) (Mutation, map[string][]byte, error) {
	bad := func(message string) (Mutation, map[string][]byte, error) {
		return Mutation{}, nil, w.Fail("invalid_input", message)
	}
	if input.Format != d.Format || input.Version != d.Version {
		return bad("不支持的工程格式或版本")
	}
	if strings.TrimSpace(input.Project.Title) == "" || len(input.Project.Title) > 500 || len(input.Documents) > 200 || len(input.Media) > 1000 {
		return bad("工程标题或内容数量无效")
	}
	story, err := w.NormalizeStory(input.Project.Story)
	if err != nil {
		return Mutation{}, nil, err
	}
	var positions map[string]struct {
		X *float64 `json:"x"`
		Y *float64 `json:"y"`
	}
	if len(input.Project.Positions) == 0 {
		input.Project.Positions = json.RawMessage(`{}`)
	}
	if json.Unmarshal(input.Project.Positions, &positions) != nil || positions == nil {
		return bad("画布坐标必须为对象")
	}
	for _, position := range positions {
		if position.X == nil || position.Y == nil {
			return bad("画布坐标无效")
		}
	}
	var nodes map[string]json.RawMessage
	_ = json.Unmarshal(story, &nodes)
	now := time.Now().UTC()
	pid, rev := w.ID(), w.ID()
	m := Mutation{Project: w.Project{ID: pid, RevisionID: rev, Title: input.Project.Title, Theme: input.Project.Theme, Style: input.Project.Style, Mode: input.Project.Mode, Story: story, Positions: input.Project.Positions, LayoutVersion: 1}, Selections: map[string]string{}}
	if m.Project.Style == "" {
		m.Project.Style = w.StyleLifeSimulation
	}
	ids := map[string]string{}
	kinds := map[string]string{}
	assetIDs := map[string]string{}
	for _, item := range input.Media {
		if item.ID == "" || ids[item.ID] != "" {
			return bad("媒体 ID 为空或重复")
		}
		ids[item.ID] = w.ID()
		kinds[item.ID] = item.Kind
		assetIDs[item.ID] = item.Input.AssetID
	}
	for _, item := range input.Documents {
		if item.ID == "" || ids[item.ID] != "" {
			return bad("资料 ID 为空或重复")
		}
		ids[item.ID] = w.ID()
		if err := c.ValidateContent(item.Kind, item.Content); err != nil {
			return Mutation{}, nil, err
		}
		source := "imported"
		if item.Outdated {
			source = "imported-outdated"
		}
		m.Documents = append(m.Documents, c.Deliverable{ID: ids[item.ID], ProjectID: pid, RevisionID: rev, Kind: item.Kind, Content: item.Content, Source: source, CreatedAt: now})
	}
	files := map[string][]byte{}
	total := 0
	for index, item := range input.Media {
		data, err := mediaimport.DecodeFile(item.Kind, item.DataBase64)
		if err != nil {
			return Mutation{}, nil, err
		}
		total += len(data)
		if total > d.MaxMediaBytes {
			return bad("工程媒体总量超过 128 MiB")
		}
		inputJSON, _ := json.Marshal(item.Input)
		var in r.GenerationInput
		_ = json.Unmarshal(inputJSON, &in)
		if in.NodeID != "" && nodes[in.NodeID] == nil {
			return bad("媒体引用不存在的剧情节点")
		}
		if in.ShotID != "" && in.NodeID == "" {
			return bad("镜头必须关联剧情节点")
		}
		if in.DurationSeconds < 0 || in.DurationSeconds > 10 || len([]rune(in.Subtitle)) > 200 {
			return bad("镜头时长或字幕无效")
		}
		if in.AssetKind != "" && (item.Kind != r.Image || in.AssetID == "" || strings.TrimSpace(in.AssetName) == "" || !r.ValidAssetKind(in.AssetKind)) {
			return bad("资产资料无效")
		}
		in.Mode = item.Kind
		in.InputRevisionID = rev
		in.SourceJobID = ""
		in.SourceMediaID = ""
		originalDocumentID := ids[in.SourceDeliverableID]
		in.SourceDeliverableID = ""
		if in.BatchID != "" {
			in.BatchID = "import/" + pid + "/" + in.BatchID
		} else if in.ShotID != "" {
			in.BatchID = "import/" + pid + "/" + in.NodeID
		}
		for i, id := range in.ImageJobIDs {
			if ids[id] == "" || kinds[id] != r.Image {
				return bad("视频引用了缺失的图片")
			}
			in.ImageJobIDs[i] = ids[id]
		}
		for i, id := range in.ReferenceImageJobIDs {
			if ids[id] == "" || kinds[id] != r.Image {
				return bad("参考图不存在")
			}
			in.ReferenceImageJobIDs[i] = ids[id]
		}
		for i, frame := range in.Frames {
			if ids[frame.ImageJobID] == "" || kinds[frame.ImageJobID] != r.Image {
				return bad("视频镜头引用无效")
			}
			in.Frames[i].ImageJobID = ids[frame.ImageJobID]
		}
		encoded, _ := json.Marshal(in)
		result, _ := json.Marshal(map[string]any{"origin": "imported", "sourceDeliverableId": originalDocumentID, "simulated": item.Simulated, "usesSimulatedImages": item.UsesSimulatedImages, "captionsBurned": item.CaptionsBurned, "importedOutdated": item.Outdated, "fileUrl": "/api/v1/projects/" + pid + "/generation-runs/" + ids[item.ID] + "/file"})
		// Preserve newest-first media ordering when assigning database creation timestamps.
		created := now.Add(-time.Duration(index) * time.Microsecond)
		m.Jobs = append(m.Jobs, r.Job{ID: ids[item.ID], ProjectID: pid, InputRevisionID: rev, Kind: item.Kind, Status: r.Succeeded, Input: encoded, Result: result, CreatedAt: created, UpdatedAt: created})
		files[ids[item.ID]] = data
	}
	for asset, id := range input.Selections {
		if ids[id] == "" || kinds[id] != r.Image || assetIDs[id] != asset {
			return bad("选用图片与资产不匹配")
		}
		m.Selections[asset] = ids[id]
	}
	return m, files, nil
}
