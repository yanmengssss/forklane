package runtime

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"server-greate/internal/domain"
	d "server-greate/internal/domain/runtime"
	workspace "server-greate/internal/domain/workspace"
	"strings"
	"time"
	"unicode/utf8"
)

type Authorize func(context.Context, string, string) (string, error)
type Repository interface {
	Replay(context.Context, string, string, string, string, string, json.RawMessage) (d.Job, bool, error)
	RevisionStory(context.Context, d.Job) (json.RawMessage, error)
	CreateConversation(context.Context, d.Conversation) error
	Conversations(context.Context, string, string) ([]d.Conversation, error)
	Conversation(context.Context, string, string, string) (d.Conversation, error)
	Messages(context.Context, string) ([]d.Message, error)
	Enqueue(context.Context, d.Job, string, *d.Message) (d.Job, error)
	Jobs(context.Context, string, string) ([]d.Job, error)
	Job(context.Context, string, string, string) (d.Job, error)
	AgentEvents(context.Context, d.Job) ([]domain.Event, string, error)
	Transition(context.Context, string, string, string, string) (d.Job, error)
	RestoreCheckpoint(context.Context, string, string, string, string, string) (workspace.Project, error)
	AssetSelections(context.Context, string, string, string) (map[string]string, error)
	SelectAsset(context.Context, string, string, string, string, string) error
	AssetLinks(context.Context, string, string, string) ([]d.AssetImageLink, error)
	AssetLink(context.Context, string, string, string, string) (d.AssetImageLink, error)
	SetAssetLink(context.Context, string, string, string, d.AssetImageLink) error
	RemoveAssetLink(context.Context, string, string, string, string) error
}
type Service struct {
	repo         Repository
	authorize    Authorize
	imageEnabled bool
	chatEnabled  bool
}

// New assembles the service or worker with its explicit dependencies.
func New(repo Repository, authorize Authorize) *Service {
	return &Service{repo: repo, authorize: authorize, imageEnabled: true, chatEnabled: true}
}

// SetLegacyChatEnabled controls new legacy chat submissions without hiding historical conversations.
func (s *Service) SetLegacyChatEnabled(enabled bool) { s.chatEnabled = enabled }

// SetImageEnabled rejects image requests early when the API has no configured image credential.
func (s *Service) SetImageEnabled(enabled bool) { s.imageEnabled = enabled }

// ID creates a cryptographically random resource identifier.
func ID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

// CreateConversation persists a conversation belonging to an authorized project.
func (s *Service) CreateConversation(ctx context.Context, owner, pid string) (d.Conversation, error) {
	if _, e := s.authorize(ctx, owner, pid); e != nil {
		return d.Conversation{}, e
	}
	c := d.Conversation{ID: ID(), ProjectID: pid, Owner: owner, CreatedAt: time.Now().UTC()}
	return c, s.repo.CreateConversation(ctx, c)
}

// Messages loads the conversation transcript in creation order.
func (s *Service) Messages(ctx context.Context, owner, pid, cid string) ([]d.Message, error) {
	if _, e := s.authorize(ctx, owner, pid); e != nil {
		return nil, e
	}
	if _, e := s.repo.Conversation(ctx, owner, pid, cid); e != nil {
		return nil, e
	}
	return s.repo.Messages(ctx, cid)
}

// RestoreCheckpoint restores the project and active transcript to the state before an owned user message.
func (s *Service) RestoreCheckpoint(ctx context.Context, owner, pid, cid, messageID, key string) (workspace.Project, error) {
	if messageID == "" || key == "" || len(key) > 128 {
		return workspace.Project{}, d.Fail("invalid", "消息 ID 和有效的幂等键不能为空")
	}
	if _, err := s.authorize(ctx, owner, pid); err != nil {
		return workspace.Project{}, err
	}
	if _, err := s.repo.Conversation(ctx, owner, pid, cid); err != nil {
		return workspace.Project{}, err
	}
	return s.repo.RestoreCheckpoint(ctx, owner, pid, cid, messageID, key)
}

// Send validates a message and atomically enqueues its durable reply job.
func (s *Service) Send(ctx context.Context, owner, pid, cid, key string, in d.SendInput) (d.SendResult, error) {
	if !s.chatEnabled {
		return d.SendResult{}, d.Fail("invalid", "内置聊天已停用，请通过 MCP 创作")
	}
	rev, e := s.authorize(ctx, owner, pid)
	if e != nil {
		return d.SendResult{}, e
	}
	if _, e = s.repo.Conversation(ctx, owner, pid, cid); e != nil {
		return d.SendResult{}, e
	}
	in.Content = strings.TrimSpace(in.Content)
	if in.Content == "" || utf8.RuneCountInString(in.Content) > 4000 || len(in.Context) > 16384 {
		return d.SendResult{}, d.Fail("invalid", "消息不能为空且最多 4000 个字符，上下文最多 16 KiB")
	}
	if len(in.Context) == 0 {
		in.Context = json.RawMessage(`{}`)
	}
	if !json.Valid(in.Context) {
		return d.SendResult{}, d.Fail("invalid", "上下文必须是 JSON")
	}
	raw, _ := json.Marshal(in)
	if old, found, err := s.repo.Replay(ctx, owner, pid, key, d.Chat, cid, raw); err != nil {
		return d.SendResult{}, err
	} else if found {
		return s.sentMessage(ctx, cid, old)
	}
	request := raw
	resolved, err := s.resolveContext(ctx, pid, rev, in.Context)
	if err != nil {
		return d.SendResult{}, err
	}
	in.Context = resolved
	raw, _ = json.Marshal(in)
	j := newJob(owner, pid, rev, d.Chat, raw)
	j.ConversationID = cid
	j.Request = request
	m := d.Message{ID: ID(), ConversationID: cid, Role: "user", Content: in.Content, Context: in.Context, RunID: j.ID, CreatedAt: j.CreatedAt}
	j, e = s.repo.Enqueue(ctx, j, key, &m)
	if e != nil {
		return d.SendResult{}, e
	}
	return s.sentMessage(ctx, cid, j)
}

// sentMessage returns the original user message associated with an idempotent job.
func (s *Service) sentMessage(ctx context.Context, cid string, j d.Job) (d.SendResult, error) {
	items, e := s.repo.Messages(ctx, cid)
	if e != nil {
		return d.SendResult{}, e
	}
	for _, item := range items {
		if item.RunID == j.ID && item.Role == "user" {
			return d.SendResult{Message: item, RunID: j.ID}, nil
		}
	}
	return d.SendResult{}, d.ErrNotFound
}

// resolveContext replaces client context with the selected node from an immutable revision.
func (s *Service) resolveContext(ctx context.Context, pid, rev string, input json.RawMessage) (json.RawMessage, error) {
	var selected struct {
		Scope  string `json:"scope"`
		NodeID string `json:"nodeId"`
		Task   string `json:"task"`
	}
	if err := json.Unmarshal(input, &selected); err != nil {
		return nil, d.Fail("invalid", "上下文必须是对象")
	}
	if selected.Scope == "" {
		if selected.NodeID == "" {
			selected.Scope = "all"
		} else {
			selected.Scope = "node"
		}
	}
	if selected.Scope != "all" && selected.Scope != "node" || selected.Scope == "node" && selected.NodeID == "" || selected.Scope == "all" && selected.NodeID != "" {
		return nil, d.Fail("invalid", "生成范围必须是整个作品或一个有效节点")
	}
	if selected.Task != "" && selected.Task != "storyboard" && selected.Task != "video" && selected.Task != "assets" {
		return nil, d.Fail("invalid", "不支持的创作任务")
	}
	snapshot := map[string]any{"inputRevisionId": rev, "scope": selected.Scope}
	if selected.Task != "" {
		snapshot["task"] = selected.Task
	}
	if selected.NodeID != "" {
		raw, err := s.repo.RevisionStory(ctx, d.Job{ProjectID: pid, InputRevisionID: rev})
		if err != nil {
			return nil, err
		}
		var nodes map[string]json.RawMessage
		if err = json.Unmarshal(raw, &nodes); err != nil {
			return nil, err
		}
		node, ok := nodes[selected.NodeID]
		if !ok {
			return nil, d.Fail("invalid", "选中节点不属于当前作品版本")
		}
		snapshot["nodeId"] = selected.NodeID
		snapshot["scene"] = node
	}
	return json.Marshal(snapshot)
}

// Generate enqueues an explicitly supported generation mode against an immutable revision.
func (s *Service) Generate(ctx context.Context, owner, pid, key string, in d.GenerationInput) (d.Job, error) {
	rev, e := s.authorize(ctx, owner, pid)
	if e != nil {
		return d.Job{}, e
	}
	request, _ := json.Marshal(in)
	if old, found, err := s.repo.Replay(ctx, owner, pid, key, in.Mode, "", request); err != nil {
		return d.Job{}, err
	} else if found {
		return old, nil
	}
	if in.SourceDeliverableID != "" || in.SourceMediaID != "" {
		if err := s.resolveExternalReferences(ctx, owner, pid, rev, &in); err != nil {
			return d.Job{}, err
		}
	}
	if err := s.validateGeneration(ctx, owner, pid, rev, in); err != nil {
		return d.Job{}, err
	}
	if in.InputRevisionID != "" && in.InputRevisionID != rev {
		return d.Job{}, d.Fail("conflict", "输入版本已过期")
	}
	if err := s.validateCreativeSource(ctx, owner, pid, rev, in); err != nil {
		return d.Job{}, err
	}
	if in.Mode == d.Image || in.Mode == d.Video {
		if err := s.validateNodeScope(ctx, pid, rev, in); err != nil {
			return d.Job{}, err
		}
	}
	if in.SourceJobID != "" {
		parent, parentErr := s.repo.Job(ctx, owner, pid, in.SourceJobID)
		if parentErr != nil {
			return d.Job{}, parentErr
		}
		if parent.Kind != d.Chat || parent.InputRevisionID != rev {
			return d.Job{}, d.Fail("invalid", "媒体任务来源必须是当前版本的创作任务")
		}
		if strings.TrimSpace(in.AssetID) == "" {
			return d.Job{}, d.Fail("invalid", "媒体任务需要资产 ID")
		}
	}
	in.InputRevisionID = rev
	raw, _ := json.Marshal(in)
	j := newJob(owner, pid, rev, in.Mode, raw)
	j.Request = request
	return s.repo.Enqueue(ctx, j, key, nil)
}

// validateGeneration checks media inputs and ensures video sources belong to this project and revision.
func (s *Service) validateGeneration(ctx context.Context, owner, pid, rev string, in d.GenerationInput) error {
	switch in.Mode {
	case d.Validate:
		if in.Prompt != "" || len(in.ImageJobIDs) != 0 || in.SecondsPerImage != 0 {
			return d.Fail("invalid", "校验任务不接受媒体参数")
		}
	case d.Image:
		if !s.imageEnabled {
			return d.Fail("invalid", "图片模型未配置")
		}
		if strings.TrimSpace(in.Prompt) == "" || utf8.RuneCountInString(in.Prompt) > 4000 || len(in.ImageJobIDs) != 0 || in.SecondsPerImage != 0 {
			return d.Fail("invalid", "图片任务需要 1 到 4000 字的提示词")
		}
		if utf8.RuneCountInString(in.Subtitle) > 200 || in.DurationSeconds < 0 || in.DurationSeconds > 10 || in.DurationSeconds == 0 && in.Subtitle != "" {
			return d.Fail("invalid", "镜头字幕或时长无效")
		}
		if in.AssetKind != "" {
			if !d.ValidAssetKind(in.AssetKind) || strings.TrimSpace(in.AssetID) == "" || strings.TrimSpace(in.AssetName) == "" || utf8.RuneCountInString(in.AssetName) > 120 || in.SourceJobID == "" && in.SourceDeliverableID == "" && in.SourceMediaID == "" {
				return d.Fail("invalid", "资产类型、名称或来源无效")
			}
		}
		seenReferences := map[string]bool{}
		for _, id := range in.ReferenceImageJobIDs {
			if seenReferences[id] {
				return d.Fail("invalid", "参考图不能重复")
			}
			seenReferences[id] = true
			image, err := s.repo.Job(ctx, owner, pid, id)
			if err != nil {
				return err
			}
			var reference d.GenerationInput
			if json.Unmarshal(image.Input, &reference) != nil {
				return d.Fail("invalid", "参考图资料无效")
			}
			if in.PreserveComposition && in.SourceMediaID != "" && id == in.SourceMediaID {
				ancestors, ancestorErr := s.ancestorRevisions(ctx, owner, pid, rev)
				if ancestorErr != nil {
					return ancestorErr
				}
				if image.Kind != d.Image || image.Status != d.Succeeded || !ancestors[image.InputRevisionID] {
					return d.Fail("invalid", "保留构图只能基于当前版本已完成的分镜图片")
				}
				continue
			}
			link, err := s.repo.AssetLink(ctx, owner, pid, rev, id)
			if err != nil {
				return err
			}
			if _, err := s.artAssetImage(ctx, owner, pid, rev, link.AssetID, id); err != nil {
				return err
			}
		}
	case d.Video:
		if in.Prompt != "" || len(in.ImageJobIDs) < 1 || len(in.ImageJobIDs) > d.MaxVideoFrames || in.SecondsPerImage < 1 || in.SecondsPerImage > 10 {
			return d.Fail("invalid", "视频任务需要 1 到 64 张图片，每张展示 1 到 10 秒")
		}
		edited := in.Audio != nil && in.Audio.Edit != nil
		if edited {
			if err := d.ValidateEdit(in.Frames, in.Audio.Edit); err != nil {
				return err
			}
		}
		if len(in.Frames) != 0 && len(in.Frames) != len(in.ImageJobIDs) {
			return d.Fail("invalid", "视频镜头必须与图片逐一对应")
		}
		ancestors, ancestorErr := s.ancestorRevisions(ctx, owner, pid, rev)
		if ancestorErr != nil {
			return ancestorErr
		}
		seen := map[string]bool{}
		for index, id := range in.ImageJobIDs {
			if len(in.Frames) != 0 {
				frame := in.Frames[index]
				if frame.ImageJobID != id || frame.DurationSeconds < 1 || frame.DurationSeconds > 10 || utf8.RuneCountInString(frame.Subtitle) > 200 {
					return d.Fail("invalid", "视频镜头字幕或时长无效")
				}
				if frame.PauseAfterMs < 0 || frame.PauseAfterMs > 3000 || frame.Volume < 0 || frame.Volume > 200 || utf8.RuneCountInString(frame.Speaker) > 32 || len(frame.Rate) > 12 || len(frame.Pitch) > 12 {
					return d.Fail("invalid", "视频镜头配音参数无效")
				}
			}
			if seen[id] && !edited {
				return d.Fail("invalid", "视频图片不能重复")
			}
			seen[id] = true
			image, err := s.repo.Job(ctx, owner, pid, id)
			if err != nil {
				return err
			}
			if image.Kind != d.Image || image.Status != d.Succeeded || !ancestors[image.InputRevisionID] {
				return d.Fail("invalid", "视频只能使用当前版本已完成的图片任务")
			}
			if in.NodeID != "" {
				var source d.GenerationInput
				if json.Unmarshal(image.Input, &source) != nil || source.NodeID != in.NodeID || source.ShotID == "" {
					return d.Fail("invalid", "节点视频只能使用该节点已完成的分镜图片")
				}
				if len(in.Frames) != 0 && in.Frames[index].ShotID != source.ShotID {
					return d.Fail("invalid", "视频镜头 ID 与图片不一致")
				}
			}
		}
		if in.Audio != nil && (in.Audio.BgmVolume < 0 || in.Audio.BgmVolume > 100 || in.Audio.AmbienceVolume < 0 || in.Audio.AmbienceVolume > 100) {
			return d.Fail("invalid", "音频音量必须在 0 到 100 之间")
		}
	default:
		return d.Fail("invalid", "不支持的生成模式")
	}
	return nil
}

// newJob initializes a queued job without executing work in the HTTP process.
func newJob(owner, pid, rev, kind string, input json.RawMessage) d.Job {
	now := time.Now().UTC()
	return d.Job{ID: ID(), Owner: owner, ProjectID: pid, InputRevisionID: rev, Kind: kind, Status: d.Queued, Input: input, Result: json.RawMessage(`{}`), CreatedAt: now, UpdatedAt: now}
}

// Jobs lists the authorized project jobs.
func (s *Service) Jobs(ctx context.Context, owner, pid string) ([]d.Job, error) {
	if _, e := s.authorize(ctx, owner, pid); e != nil {
		return nil, e
	}
	return s.repo.Jobs(ctx, owner, pid)
}

// Job loads one job scoped to the owner and project.
func (s *Service) Job(ctx context.Context, owner, pid, id string) (d.Job, error) {
	if _, e := s.authorize(ctx, owner, pid); e != nil {
		return d.Job{}, e
	}
	return s.repo.Job(ctx, owner, pid, id)
}

// Progress loads visible Agent milestones after checking project ownership and job kind.
func (s *Service) Progress(ctx context.Context, owner, pid, id string) (d.ProgressSnapshot, error) {
	job, err := s.Job(ctx, owner, pid, id)
	if err != nil {
		return d.ProgressSnapshot{}, err
	}
	if job.Kind != d.Chat {
		return d.ProgressSnapshot{}, d.ErrNotFound
	}
	progressJob := job
	events, draft, err := s.repo.AgentEvents(ctx, progressJob)
	if job.Status == d.Cancelled && job.Epoch > 0 {
		progressJob.Epoch--
		events, draft, err = s.repo.AgentEvents(ctx, progressJob)
	}
	if err != nil {
		return d.ProgressSnapshot{}, err
	}
	items := make([]d.ProgressEvent, 0, len(events))
	for _, event := range events {
		label := progressLabel(event.Type, event.Message)
		if label != "" {
			items = append(items, d.ProgressEvent{Sequence: event.Sequence, Type: event.Type, Label: label, At: event.At})
		}
	}
	if len(items) == 0 {
		if reader, ok := s.repo.(interface {
			JobProgress(context.Context, d.Job) ([]d.ProgressEvent, error)
		}); ok {
			items, err = reader.JobProgress(ctx, progressJob)
			if err != nil {
				return d.ProgressSnapshot{}, err
			}
		}
	}
	terminalLabel := ""
	switch job.Status {
	case d.Succeeded:
		terminalLabel = "任务已完成"
	case d.Failed:
		terminalLabel = "任务执行失败"
	case d.Cancelled:
		terminalLabel = "任务已停止"
	}
	if terminalLabel != "" && (len(items) == 0 || items[len(items)-1].Label != terminalLabel) {
		sequence := uint64(1)
		if len(items) > 0 {
			sequence = items[len(items)-1].Sequence + 1
		}
		items = append(items, d.ProgressEvent{Sequence: sequence, Type: "state", Label: terminalLabel, At: job.UpdatedAt})
	}
	startedAt := job.CreatedAt
	var endedAt *time.Time
	if job.Status == d.Succeeded || job.Status == d.Failed || job.Status == d.Cancelled {
		endedAt = &job.UpdatedAt
	}
	if job.Status != d.Queued && job.Status != d.Running && job.Status != d.Cancelled {
		draft = ""
	}
	failure := ""
	if job.Status == d.Failed {
		failure = progressFailure(job.Error)
	}
	return d.ProgressSnapshot{Status: job.Status, StartedAt: startedAt, EndedAt: endedAt, Draft: draft, Failure: failure, Items: items}, nil
}

// progressFailure turns internal model errors into concise, safe failure reasons.
func progressFailure(detail string) string {
	if detail == "职责判断服务暂不可用，请重试" || detail == "职责判断服务未配置" {
		return detail
	}
	if strings.Contains(detail, "deadline exceeded") || strings.Contains(detail, "timed out") {
		return "模型响应超时"
	}
	if strings.Contains(detail, "invalid chat completion stream") || strings.Contains(detail, "stream read failed") {
		return "模型响应中断"
	}
	return "生成未完成，请重试"
}

// progressLabel maps internal Agent events to concise milestones without exposing prompts or provider errors.
func progressLabel(kind, detail string) string {
	switch kind {
	case "created":
		return "已接收任务"
	case "skill_activated":
		switch strings.TrimPrefix(detail, "Skill activated: ") {
		case "theme-life-simulation":
			return "已载入人生副本设定"
		case "story-planning":
			return "故事策划已开始"
		case "screenplay":
			return "剧本创作已开始"
		case "art-direction":
			return "美术设定已开始"
		case "storyboarding":
			return "分镜设计已开始"
		case "creative-partner":
			return "创作搭档已开始"
		}
	case "model_attempt":
		return "正在生成内容"
	case "output_invalid":
		return "内容校验未通过，正在重新生成"
	case "model_usage":
		return "模型返回内容，正在校验"
	case "state":
		if detail == "Task completed" {
			return "内容校验通过"
		}
	}
	return ""
}

// Cancel requests cancellation through the durable job state transition.
func (s *Service) Cancel(ctx context.Context, owner, pid, id string) (d.Job, error) {
	if _, e := s.authorize(ctx, owner, pid); e != nil {
		return d.Job{}, e
	}
	return s.transition(ctx, owner, pid, id, d.Cancelled)
}

// Retry requeues a failed or cancelled job with a new fencing epoch.
func (s *Service) Retry(ctx context.Context, owner, pid, id string) (d.Job, error) {
	if _, e := s.authorize(ctx, owner, pid); e != nil {
		return d.Job{}, e
	}
	return s.transition(ctx, owner, pid, id, d.Queued)
}

// Conversations lists conversations for the authorized project.
func (s *Service) Conversations(ctx context.Context, owner, pid string) ([]d.Conversation, error) {
	if _, e := s.authorize(ctx, owner, pid); e != nil {
		return nil, e
	}
	return s.repo.Conversations(ctx, owner, pid)
}

// transition validates the domain state change before the repository repeats the guard atomically.
func (s *Service) transition(ctx context.Context, owner, pid, id, target string) (d.Job, error) {
	j, e := s.repo.Job(ctx, owner, pid, id)
	if e != nil {
		return j, e
	}
	if target == d.Queued && j.Kind == d.Chat && !s.chatEnabled {
		return d.Job{}, d.Fail("invalid", "内置聊天已停用，请通过 MCP 创作")
	}
	if e = d.CheckTransition(j.Status, target); e != nil {
		return j, e
	}
	return s.repo.Transition(ctx, owner, pid, id, target)
}
