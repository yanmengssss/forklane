package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"server-greate/internal/agent"
	d "server-greate/internal/domain/runtime"
)

type memoryTestQueue struct {
	*skillQueue
	memory   ConversationMemory
	messages []d.Message
}

// ConversationMemory returns the shared summary for a worker test.
func (q *memoryTestQueue) ConversationMemory(context.Context, d.Job) (ConversationMemory, error) {
	return q.memory, nil
}

// MemoryMessages returns older completed messages selected by the worker test.
func (q *memoryTestQueue) MemoryMessages(context.Context, d.Job, string, d.Message) ([]d.Message, error) {
	return q.messages, nil
}

type memoryTestModel struct{ calls int }

// Generate returns a cited structured memory for a bounded compaction batch.
func (m *memoryTestModel) Generate(_ context.Context, input agent.ModelInput) (agent.ModelOutput, error) {
	m.calls++
	var payload struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	if err := json.Unmarshal([]byte(input.Prompt), &payload); err != nil {
		return agent.ModelOutput{}, err
	}
	answer := fmt.Sprintf(`{"requirements":[{"text":"主角不预知结局","sourceMessageId":%q,"scope":"project"}],"decisions":[],"openQuestions":[]}`, payload.Messages[0].ID)
	return agent.ModelOutput{Answer: answer}, nil
}

// TestSharedMemoryCompactsOldTurnsAndPreservesRecentWords checks the shared summary replaces covered turns.
func TestSharedMemoryCompactsOldTurnsAndPreservesRecentWords(t *testing.T) {
	history := make([]d.Message, 14)
	for i := range history {
		history[i] = d.Message{ID: fmt.Sprintf("m-%d", i), Role: "user", Content: fmt.Sprintf("message %d", i), CreatedAt: time.Unix(int64(i+1), 0), RevisionID: "rev"}
	}
	model := &memoryTestModel{}
	queue := &memoryTestQueue{skillQueue: &skillQueue{}, messages: history[:8]}
	worker := New(queue, nil, model)
	job := d.Job{InputRevisionID: "rev"}
	memory, changed, err := worker.prepareConversationMemory(context.Background(), job, history)
	if err != nil || !changed || model.calls != 1 || memory.CoveredThrough != "m-7" {
		t.Fatalf("memory not compacted: %+v, calls=%d, err=%v", memory, model.calls, err)
	}
	wrapped, err := worker.chatModelWithMemory(context.Background(), job, d.SendInput{Content: "继续", Context: json.RawMessage(`{}`)}, "screenplay", history, memory)
	if err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	for _, message := range wrapped.(chatContextModel).messages {
		text.WriteString(message.Content)
	}
	if !strings.Contains(text.String(), "主角不预知结局") || !strings.Contains(text.String(), "message 13") || strings.Contains(text.String(), "message 0") {
		t.Fatal("summary or recent-window selection was incorrect")
	}
}

// TestMemoryRejectsUncitedFactsAndStaleNodes checks provenance and revision isolation.
func TestMemoryRejectsUncitedFactsAndStaleNodes(t *testing.T) {
	bad := ConversationMemory{Requirements: []MemoryFact{{Text: "凭空添加", SourceMessageID: "missing", Scope: "project"}}}
	if validateMemory(bad, map[string]string{"source": "rev"}) == nil {
		t.Fatal("uncited fact accepted")
	}
	memory := ConversationMemory{Requirements: []MemoryFact{
		{Text: "保持暖色", SourceMessageID: "source", Scope: "project"},
		{Text: "旧节点台词", SourceMessageID: "source", Scope: "node:start", SourceRevisionID: "old"},
	}}
	filtered := memoryForRevision(memory, "new")
	if len(filtered.Requirements) != 1 || filtered.Requirements[0].Text != "保持暖色" {
		t.Fatalf("stale node memory was retained: %+v", filtered)
	}
}
