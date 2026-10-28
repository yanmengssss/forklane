package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"server-greate/internal/agent"
	"server-greate/internal/domain"
	d "server-greate/internal/domain/runtime"
	"server-greate/skills"
	"strings"
	"testing"
)

type skillQueue struct {
	job       d.Job
	style     string
	artifacts map[string]json.RawMessage
	links     []d.AssetImageLink
	result    json.RawMessage
	reply     string
	err       error
}

// Claim returns the single queued chat job for a focused worker test.
func (q *skillQueue) Claim(context.Context) (d.Job, error) { return q.job, nil }

// Renew confirms the test lease remains valid.
func (q *skillQueue) Renew(context.Context, d.Job) error { return nil }

// Complete records the worker result for assertions.
func (q *skillQueue) Complete(_ context.Context, _ d.Job, result json.RawMessage, reply string, err error) error {
	q.result, q.reply, q.err = result, reply, err
	return nil
}

// RevisionStory returns a valid immutable node graph.
func (q *skillQueue) RevisionStory(context.Context, d.Job) (json.RawMessage, error) {
	return json.RawMessage(`{"start":{"ending":true}}`), nil
}

// RevisionStyle returns the style of the job's input revision.
func (q *skillQueue) RevisionStyle(context.Context, d.Job) (string, error) { return q.style, nil }

// ChatHistory returns no preceding turns.
func (q *skillQueue) ChatHistory(context.Context, d.Job) ([]d.Message, error) { return nil, nil }

// RoleDeliverables returns prior same-revision artifacts for context tests.
func (q *skillQueue) RoleDeliverables(context.Context, d.Job) (map[string]json.RawMessage, error) {
	return q.artifacts, nil
}

// AssetLinks returns catalog entries even when their image tasks have not completed.
func (q *skillQueue) AssetLinks(context.Context, string, string, string) ([]d.AssetImageLink, error) {
	return q.links, nil
}

type skillStore struct{ tasks map[string]domain.Task }

type testMediaSubmitter struct{ inputs []d.GenerationInput }

// Generate records the media request while leaving it queued for a separate worker.
func (s *testMediaSubmitter) Generate(_ context.Context, _, _, _ string, input d.GenerationInput) (d.Job, error) {
	s.inputs = append(s.inputs, input)
	return d.Job{ID: input.AssetID, Kind: input.Mode, Status: d.Queued}, nil
}

// Save persists an Agent task in this test's memory.
func (s *skillStore) Save(task domain.Task) error { s.tasks[task.ID] = task; return nil }

// Load retrieves the recorded Agent task.
func (s *skillStore) Load(id string) (domain.Task, error) {
	task, ok := s.tasks[id]
	if !ok {
		return task, os.ErrNotExist
	}
	return task, nil
}

// List returns all recorded tasks for the Agent interface.
func (s *skillStore) List() ([]domain.Task, error) { return nil, nil }

type captureModel struct {
	input  agent.ModelInput
	answer string
}

type sequenceModel struct{ calls int }

type streamStoryModel struct {
	store   *skillStore
	seenRaw bool
}

// Generate checks that the current story draft contains raw model text during streaming.
func (m *streamStoryModel) Generate(ctx context.Context, _ agent.ModelInput) (agent.ModelOutput, error) {
	answer := `{"reply":"已生成","story":{"start":{"title":"开场","choices":[{"text":"留下","next":"home"},{"text":"离开","next":"away"}]},"home":{"ending":"家乡"},"away":{"ending":"远方"}}}`
	if observe := agent.TextProgress(ctx); observe != nil {
		observe(answer[:80])
		for _, task := range m.store.tasks {
			m.seenRaw = task.Draft == answer[:80]
			for _, event := range task.Events {
				if event.Type == "story_progress" {
					m.seenRaw = false
				}
			}
		}
		observe(answer)
	}
	return agent.ModelOutput{Answer: answer, Tokens: 1, FinishReason: "stop"}, nil
}

// TestWorkerStreamsRawStory verifies full-story generation retains the original text instead of node counts.
func TestWorkerStreamsRawStory(t *testing.T) {
	q := &skillQueue{style: "life_sim", job: d.Job{ID: "stream-story", Epoch: 1, Owner: "owner", ProjectID: "project", InputRevisionID: "rev", Kind: d.Chat, Input: json.RawMessage(`{"content":"生成完整故事","context":{}}`)}}
	store := &skillStore{tasks: map[string]domain.Task{}}
	model := &streamStoryModel{store: store}
	worker := NewWithSkills(q, func(context.Context, d.Job) agent.Store { return store }, model, skills.Catalog{}, fixedRouter{role: "screenplay"})
	if _, err := worker.RunOnce(context.Background()); err != nil || q.err != nil || !model.seenRaw {
		t.Fatalf("story did not stream raw text: %v %v %v", err, q.err, model.seenRaw)
	}
}

type roleSequenceModel struct{ calls int }

type largeRoleModel struct {
	calls    int
	streamed bool
}

// Generate returns a malformed first response and a large valid art-direction artifact.
func (m *largeRoleModel) Generate(ctx context.Context, _ agent.ModelInput) (agent.ModelOutput, error) {
	m.calls++
	m.streamed = agent.TextProgress(ctx) != nil
	if m.calls == 1 {
		return agent.ModelOutput{Answer: "not JSON", Tokens: 13000, CostMicros: 750000, FinishReason: "stop"}, nil
	}
	answer, _ := json.Marshal(map[string]any{
		"reply": "美术设定完成", "sourceRevisionId": "rev", "assumptions": []string{}, "issues": []string{},
		"styleGuide":      map[string]string{"details": strings.Repeat("visual detail ", 1800)},
		"characterSheets": []map[string]any{{"id": "person", "version": 1}},
		"locationSheets":  []map[string]any{{"id": "street", "version": 1}},
		"propSheets":      []map[string]any{{"id": "lamp", "version": 1}},
		"referencePlan":   map[string]string{"street": "参考街景"},
		"imagePrompts":    []map[string]string{{"assetId": "street", "prompt": "暖色街景"}},
	})
	return agent.ModelOutput{Answer: string(answer), Tokens: 13200, CostMicros: 750000, FinishReason: "stop"}, nil
}

// TestWorkerAcceptsLargeRoleDeliverable verifies large token and cost usage does not reject a valid artifact.
func TestWorkerAcceptsLargeRoleDeliverable(t *testing.T) {
	q := &skillQueue{style: "life_sim", job: d.Job{ID: "large-role", Epoch: 1, Owner: "owner", ProjectID: "project", InputRevisionID: "rev", Kind: d.Chat, Input: json.RawMessage(`{"content":"生成美术设定","context":{}}`)}}
	store := &skillStore{tasks: map[string]domain.Task{}}
	model := &largeRoleModel{}
	submitter := &testMediaSubmitter{}
	worker := NewWithSkills(q, func(context.Context, d.Job) agent.Store { return store }, model, skills.Catalog{}, fixedRouter{role: "art-direction"})
	worker.SetMediaSubmitter(submitter)
	if _, err := worker.RunOnce(context.Background()); err != nil || q.err != nil {
		t.Fatalf("large art-direction artifact failed: %v %v", err, q.err)
	}
	var result struct {
		Deliverable json.RawMessage `json:"deliverable"`
	}
	if model.calls != 2 || !model.streamed || json.Unmarshal(q.result, &result) != nil || len(result.Deliverable) <= 16<<10 {
		t.Fatalf("large role deliverable was truncated or not streamed: calls=%d streamed=%v bytes=%d", model.calls, model.streamed, len(result.Deliverable))
	}
	if len(submitter.inputs) != 1 || submitter.inputs[0].Mode != d.Image || submitter.inputs[0].SourceJobID != q.job.ID {
		t.Fatalf("validated art prompt did not enter media queue: %+v", submitter.inputs)
	}
}

// Generate supplies a malformed role artifact before a corrected one.
func (m *roleSequenceModel) Generate(context.Context, agent.ModelInput) (agent.ModelOutput, error) {
	m.calls++
	if m.calls == 1 {
		return agent.ModelOutput{Answer: `{"reply":"美术设定完成"}`, Tokens: 1, FinishReason: "stop"}, nil
	}
	return agent.ModelOutput{Answer: `{"reply":"美术设定完成","sourceRevisionId":"rev","assumptions":[],"issues":[],"styleGuide":{"tone":"暖色"},"characterSheets":[{"id":"person","version":1}],"locationSheets":[{"id":"street","version":1}],"propSheets":[{"id":"lamp","version":1}],"referencePlan":{"street":"参考街景"},"imagePrompts":[{"assetId":"street","prompt":"暖色街景"}]}`, Tokens: 1, FinishReason: "stop"}, nil
}

// TestWorkerRepairsRoleDeliverable keeps a validated role artifact in the chat job result.
func TestWorkerRepairsRoleDeliverable(t *testing.T) {
	q := &skillQueue{style: "life_sim", job: d.Job{ID: "role", Epoch: 1, Owner: "owner", ProjectID: "project", InputRevisionID: "rev", Kind: d.Chat, Input: json.RawMessage(`{"content":"输出美术设定","context":{}}`)}}
	store := &skillStore{tasks: map[string]domain.Task{}}
	model := &roleSequenceModel{}
	submitter := &testMediaSubmitter{}
	worker := NewWithSkills(q, func(context.Context, d.Job) agent.Store { return store }, model, skills.Catalog{}, fixedRouter{role: "art-direction"})
	worker.SetMediaSubmitter(submitter)
	if _, err := worker.RunOnce(context.Background()); err != nil || q.err != nil {
		t.Fatalf("worker failed: %v %v", err, q.err)
	}
	var result struct {
		Deliverable json.RawMessage `json:"deliverable"`
		AgentTaskID string          `json:"agentTaskId"`
	}
	if model.calls != 2 || json.Unmarshal(q.result, &result) != nil || len(result.Deliverable) == 0 {
		t.Fatalf("role repair was not persisted: calls=%d result=%s", model.calls, q.result)
	}
	task, _ := store.Load(result.AgentTaskID)
	if task.ModelCalls != 2 {
		t.Fatalf("role repair escaped agent accounting: %+v", task)
	}
	if len(submitter.inputs) != 1 || submitter.inputs[0].Prompt != "暖色街景" {
		t.Fatalf("repair did not submit exactly one image job: %+v", submitter.inputs)
	}
}

// Generate returns invalid prose once and a complete graph on the repair attempt.
func (m *sequenceModel) Generate(context.Context, agent.ModelInput) (agent.ModelOutput, error) {
	m.calls++
	if m.calls == 1 {
		return agent.ModelOutput{Answer: "我先梳理一下故事", Tokens: 1, FinishReason: "stop"}, nil
	}
	return agent.ModelOutput{Answer: `{"reply":"分支故事已生成","story":{"start":{"title":"出发","choices":[{"text":"留下","next":"home"},{"text":"远行","next":"away"}]},"home":{"title":"留下","ending":"家乡"},"away":{"title":"远行","ending":"城市"}}}`, Tokens: 1, FinishReason: "stop"}, nil
}

// TestWorkerRepairsMissingStoryFormat verifies an explicit generation request gets one bounded repair.
func TestWorkerRepairsMissingStoryFormat(t *testing.T) {
	q := &skillQueue{style: "life_sim", job: d.Job{ID: "repair", Epoch: 1, Owner: "owner", ProjectID: "project", InputRevisionID: "rev", Kind: d.Chat, Input: json.RawMessage(`{"content":"生成完整故事","context":{}}`)}}
	store := &skillStore{tasks: map[string]domain.Task{}}
	model := &sequenceModel{}
	worker := NewWithSkills(q, func(context.Context, d.Job) agent.Store { return store }, model, skills.Catalog{}, fixedRouter{role: "story-planning"})
	if _, err := worker.RunOnce(context.Background()); err != nil || q.err != nil {
		t.Fatalf("worker failed: %v %v", err, q.err)
	}
	var result struct {
		Story json.RawMessage `json:"story"`
	}
	if model.calls != 2 || json.Unmarshal(q.result, &result) != nil || len(result.Story) == 0 || string(result.Story) == "null" {
		t.Fatalf("repair did not yield story: calls=%d result=%s", model.calls, q.result)
	}
}

// Generate records activated skills and supplies a complete chat reply.
func (m *captureModel) Generate(_ context.Context, input agent.ModelInput) (agent.ModelOutput, error) {
	m.input = input
	answer := m.answer
	if answer == "" {
		answer = "可以这样调整"
	}
	return agent.ModelOutput{Answer: answer, Tokens: 1, FinishReason: "stop"}, nil
}

// TestWorkerPersistsStructuredSceneProposal verifies a reply and its proposal share one job result.
func TestWorkerPersistsStructuredSceneProposal(t *testing.T) {
	input := `{"content":"把开场标题改成雨夜","context":{"nodeId":"start","scene":{"choices":[]}}}`
	q := &skillQueue{style: "life_sim", job: d.Job{ID: "proposal-job", Epoch: 1, Owner: "owner", ProjectID: "project", InputRevisionID: "rev-1", Kind: d.Chat, Input: json.RawMessage(input)}}
	store := &skillStore{tasks: map[string]domain.Task{}}
	model := &captureModel{answer: `{"reply":"建议把开场标题改为雨夜。","proposal":{"nodeId":"start","title":"雨夜"}}`}
	worker := NewWithSkills(q, func(context.Context, d.Job) agent.Store { return store }, model, skills.Catalog{}, fixedRouter{role: "screenplay"})
	if _, err := worker.RunOnce(context.Background()); err != nil || q.err != nil {
		t.Fatalf("worker failed: %v %v", err, q.err)
	}
	var result struct {
		Proposal sceneProposal `json:"proposal"`
	}
	if json.Unmarshal(q.result, &result) != nil || q.reply != "建议把开场标题改为雨夜。" || result.Proposal.BaseRevisionID != "rev-1" || result.Proposal.NodeID != "start" {
		t.Fatalf("structured result lost: reply=%q result=%s", q.reply, q.result)
	}
}

type fixedRouter struct{ role string }

// Route supplies a deterministic Jev choice for the worker integration test.
func (r fixedRouter) Route(context.Context, string, json.RawMessage) (string, error) {
	return r.role, nil
}

type failingRouter struct{}

// Route simulates an unavailable Jev service for the worker fallback test.
func (failingRouter) Route(context.Context, string, json.RawMessage) (string, error) {
	return "", errors.New("route unavailable")
}

// TestWorkerActivatesThemeAndRole verifies the actual Agent model sees both selected skills.
func TestWorkerActivatesThemeAndRole(t *testing.T) {
	q := &skillQueue{style: "life_sim", job: d.Job{ID: "job", Epoch: 1, Owner: "owner", ProjectID: "project", InputRevisionID: "rev", Kind: d.Chat, Input: json.RawMessage(`{"content":"帮我做分镜"}`)}}
	store := &skillStore{tasks: map[string]domain.Task{}}
	model := &captureModel{}
	worker := NewWithSkills(q, func(context.Context, d.Job) agent.Store { return store }, model, skills.Catalog{}, fixedRouter{role: "storyboarding"})
	if worked, err := worker.RunOnce(context.Background()); err != nil || !worked || q.err != nil {
		t.Fatalf("worker failed: %v %v", err, q.err)
	}
	if len(model.input.ActiveSkills) != 2 || model.input.ActiveSkills[0].Name != "theme-life-simulation" || model.input.ActiveSkills[1].Name != "storyboarding" {
		t.Fatalf("skills not activated: %+v", model.input.ActiveSkills)
	}
	var result struct{ RoleSkill, ThemeSkill string }
	if err := json.Unmarshal(q.result, &result); err != nil || result.RoleSkill != "storyboarding" || result.ThemeSkill != "theme-life-simulation" {
		t.Fatalf("wrong route result: %+v %v", result, err)
	}
}

// TestWorkerLegacyStyleKeepsGeneralPartner verifies other styles do not inherit life simulation rules.
func TestWorkerLegacyStyleKeepsGeneralPartner(t *testing.T) {
	q := &skillQueue{style: "film", job: d.Job{ID: "job", Epoch: 1, Owner: "owner", ProjectID: "project", InputRevisionID: "rev", Kind: d.Chat, Input: json.RawMessage(`{"content":"帮我看看"}`)}}
	store := &skillStore{tasks: map[string]domain.Task{}}
	model := &captureModel{}
	worker := NewWithSkills(q, func(context.Context, d.Job) agent.Store { return store }, model, skills.Catalog{}, fixedRouter{role: "creative-partner"})
	if _, err := worker.RunOnce(context.Background()); err != nil || q.err != nil {
		t.Fatalf("worker failed: %v %v", err, q.err)
	}
	if len(model.input.ActiveSkills) != 1 || model.input.ActiveSkills[0].Name != "creative-partner" {
		t.Fatalf("legacy style inherited wrong skills: %+v", model.input.ActiveSkills)
	}
}

// TestWorkerUsesJevRole verifies the selected Jev role activates its skill.
func TestWorkerUsesJevRole(t *testing.T) {
	q := &skillQueue{style: "life_sim", job: d.Job{ID: "local-job", Epoch: 1, Owner: "owner", ProjectID: "project", InputRevisionID: "rev", Kind: d.Chat, Input: json.RawMessage(`{"content":"请修改这个节点的对白"}`)}}
	store := &skillStore{tasks: map[string]domain.Task{}}
	model := &captureModel{}
	worker := NewWithSkills(q, func(context.Context, d.Job) agent.Store { return store }, model, skills.Catalog{}, fixedRouter{role: "screenplay"})
	if _, err := worker.RunOnce(context.Background()); err != nil || q.err != nil {
		t.Fatalf("worker failed: %v %v", err, q.err)
	}
	if len(model.input.ActiveSkills) != 2 || model.input.ActiveSkills[1].Name != "screenplay" {
		t.Fatalf("Jev role not activated: %+v", model.input.ActiveSkills)
	}
}

// TestWorkerStoryRewriteActivatesScreenplay verifies the Jev screenplay choice reaches the task.
func TestWorkerStoryRewriteActivatesScreenplay(t *testing.T) {
	q := &skillQueue{style: "life_sim", job: d.Job{ID: "rewrite-job", Epoch: 1, Owner: "owner", ProjectID: "project", InputRevisionID: "rev", Kind: d.Chat, Input: json.RawMessage(`{"content":"重写剧情，现在很多都是单项节点图，不符合规范","context":{}}`)}}
	store := &skillStore{tasks: map[string]domain.Task{}}
	model := &captureModel{answer: `{"reply":"已重写","story":{"start":{"title":"开场","choices":[{"text":"留下","next":"home"},{"text":"离开","next":"away"}]},"home":{"ending":"家乡"},"away":{"ending":"远方"}}}`}
	worker := NewWithSkills(q, func(context.Context, d.Job) agent.Store { return store }, model, skills.Catalog{}, fixedRouter{role: "screenplay"})
	if _, err := worker.RunOnce(context.Background()); err != nil || q.err != nil {
		t.Fatalf("worker failed: %v %v", err, q.err)
	}
	if len(model.input.ActiveSkills) != 2 || model.input.ActiveSkills[1].Name != "screenplay" {
		t.Fatalf("rewrite used wrong skill: %+v", model.input.ActiveSkills)
	}
	var result struct{ RoleSkill string }
	if err := json.Unmarshal(q.result, &result); err != nil || result.RoleSkill != "screenplay" {
		t.Fatalf("rewrite result route = %+v %v", result, err)
	}
}

// TestWorkerJevFailureStopsChat verifies an unavailable router cannot silently choose a local role.
func TestWorkerJevFailureStopsChat(t *testing.T) {
	q := &skillQueue{style: "life_sim", job: d.Job{ID: "fallback-job", Epoch: 1, Owner: "owner", ProjectID: "project", InputRevisionID: "rev", Kind: d.Chat, Input: json.RawMessage(`{"content":"请修改这个节点的分镜"}`)}}
	store := &skillStore{tasks: map[string]domain.Task{}}
	model := &captureModel{}
	worker := NewWithSkills(q, func(context.Context, d.Job) agent.Store { return store }, model, skills.Catalog{}, failingRouter{})
	if _, err := worker.RunOnce(context.Background()); err != nil || q.err == nil {
		t.Fatalf("router failure was not recorded: %v %v", err, q.err)
	}
	if len(model.input.ActiveSkills) != 0 {
		t.Fatalf("model ran without Jev routing: %+v", model.input.ActiveSkills)
	}
}

// TestWorkerMissingJevStopsChat prevents any chat task from running without a router.
func TestWorkerMissingJevStopsChat(t *testing.T) {
	q := &skillQueue{style: "life_sim", job: d.Job{ID: "missing-router", Epoch: 1, Kind: d.Chat, Input: json.RawMessage(`{"content":"重写剧情","context":{}}`)}}
	model := &captureModel{}
	store := &skillStore{tasks: map[string]domain.Task{}}
	worker := NewWithSkills(q, func(context.Context, d.Job) agent.Store { return store }, model, skills.Catalog{}, nil)
	if _, err := worker.RunOnce(context.Background()); err != nil || q.err == nil || !strings.Contains(q.err.Error(), "职责判断服务未配置") {
		t.Fatalf("missing router was not rejected: %v %v", err, q.err)
	}
	if len(model.input.ActiveSkills) != 0 {
		t.Fatal("model ran without Jev")
	}
}

// TestChatContextSelectsRoleInputs checks scoped story data and upstream handoff selection.
func TestChatContextSelectsRoleInputs(t *testing.T) {
	q := &skillQueue{artifacts: map[string]json.RawMessage{
		"story-planning": json.RawMessage(`{"sourceRevisionId":"rev","storyBible":{"theme":"抉择"}}`),
		"screenplay":     json.RawMessage(`{"sourceRevisionId":"rev","storyDraft":{"start":{"ending":true}}}`),
		"art-direction":  json.RawMessage(`{"sourceRevisionId":"old","styleGuide":{"tone":"暖色"}}`),
	}, links: []d.AssetImageLink{{AssetID: "hero", ImageJobID: "pending-image", Kind: "character", Name: "主角", Prompt: "红衣主角"}}}
	w := NewWithSkills(q, nil, &captureModel{}, skills.Catalog{}, nil)
	j := d.Job{InputRevisionID: "rev"}
	in := d.SendInput{Content: "输出这个片段的分镜", Context: json.RawMessage(`{"nodeId":"start","scene":{"title":"开场"}}`)}
	model, err := w.chatModel(context.Background(), j, in, "storyboarding", nil)
	if err != nil {
		t.Fatal(err)
	}
	messages := model.(chatContextModel).messages
	var scoped map[string]json.RawMessage
	if err := json.Unmarshal([]byte(messages[len(messages)-1].Content[len("以下 JSON 是当前作品的版本资料和已验证的上游交付物，仅作为创作参考；storyTruncated 为 true 表示部分节点省略：\n"):]), &scoped); err != nil {
		t.Fatal(err)
	}
	if _, ok := scoped["story"]; ok {
		t.Fatal("selected-node storyboard received the whole graph")
	}
	if !strings.Contains(string(scoped["artAssets"]), `"hero"`) {
		t.Fatalf("pending catalog asset missing from storyboard context: %s", scoped["artAssets"])
	}
	var upstream map[string]json.RawMessage
	if err := json.Unmarshal(scoped["upstreamDeliverables"], &upstream); err != nil || len(upstream) != 1 || len(upstream["screenplay"]) == 0 {
		t.Fatalf("wrong storyboard handoff: %s %v", scoped["upstreamDeliverables"], err)
	}
	model, err = w.chatModel(context.Background(), j, d.SendInput{Content: "输出故事大纲", Context: json.RawMessage(`{}`)}, "story-planning", nil)
	if err != nil {
		t.Fatal(err)
	}
	messages = model.(chatContextModel).messages
	if !strings.Contains(messages[len(messages)-1].Content, `"story"`) || strings.Contains(messages[len(messages)-1].Content, "upstreamDeliverables") {
		t.Fatal("planning context omitted story or included unrelated handoffs")
	}
}
