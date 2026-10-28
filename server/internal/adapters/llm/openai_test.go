package llm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"server-greate/internal/agent"
	"strings"
	"testing"
	"time"
)

// TestOpenAIContract verifies exact URL, credentials, model, history and usage mapping.
func TestOpenAIContract(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.RequestURI != "/custom/chat?route=a%2Fb" || r.Method != "POST" || r.Header.Get("Authorization") != "Bearer test-secret" {
			t.Errorf("request contract mismatch")
		}
		var input struct {
			Model    string              `json:"model"`
			Messages []agent.ChatMessage `json:"messages"`
			Stream   bool                `json:"stream"`
		}
		if json.NewDecoder(r.Body).Decode(&input) != nil || input.Model != "test-model" || input.Stream {
			t.Error("invalid payload")
		}
		if len(input.Messages) != 4 || input.Messages[1].Content != "记住列车" || input.Messages[2].Role != "assistant" || input.Messages[3].Content != "继续" {
			t.Errorf("history not retained: %+v", input.Messages)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"choices":[{"message":{"content":"列车驶入夜色"},"finish_reason":"stop"}],"usage":{"total_tokens":42}}`))
	}))
	defer server.Close()
	model := NewOpenAI(server.URL+"/custom/chat?route=a%2Fb", "test-model", "test-secret", time.Second)
	result, err := model.Generate(context.Background(), agent.ModelInput{Prompt: "继续", Conversation: []agent.ChatMessage{{Role: "user", Content: "记住列车"}, {Role: "assistant", Content: "记住了"}}})
	if err != nil || result.Answer != "列车驶入夜色" || result.Tokens != 42 {
		t.Fatalf("unexpected result: %+v %v", result, err)
	}
}

// TestOpenAITextStreaming verifies that complete plain-text deltas reach the observer in order.
func TestOpenAITextStreaming(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Stream bool `json:"stream"`
		}
		if json.NewDecoder(r.Body).Decode(&input) != nil || !input.Stream {
			t.Error("streaming request not sent")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"前半\"}}]}\n\n"))
		w.(http.Flusher).Flush()
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"后半\"},\"finish_reason\":\"stop\"}]}\n\n"))
		w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()
	var updates []string
	ctx := agent.WithTextProgress(context.Background(), func(answer string) { updates = append(updates, answer) })
	result, err := NewOpenAI(server.URL, "test", "key", time.Second).Generate(ctx, agent.ModelInput{Prompt: "继续"})
	if err != nil || result.Answer != "前半后半" || len(updates) < 3 || updates[1] != "前半" || updates[2] != "前半后半" {
		t.Fatalf("stream result: %+v %v, updates=%q", result, err, updates)
	}
}

// TestOpenAIStoryStreamingRetainsLongAnswers verifies structured drafts can exceed the plain-text preview size.
func TestOpenAIStoryStreamingRetainsLongAnswers(t *testing.T) {
	answer := strings.Repeat("剧情", 10<<10)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		chunk, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": answer}, "finish_reason": "stop"}}})
		w.Write([]byte("data: "))
		w.Write(chunk)
		w.Write([]byte("\n\ndata: [DONE]\n\n"))
	}))
	defer server.Close()
	updates := 0
	ctx := agent.WithTextProgress(context.Background(), func(string) { updates++ })
	result, err := NewOpenAI(server.URL, "test", "key", time.Second).Generate(ctx, agent.ModelInput{Prompt: "生成剧情"})
	if err != nil || result.Answer != answer || updates < 2 {
		t.Fatalf("long stream failed: length=%d updates=%d err=%v", len(result.Answer), updates, err)
	}
}

// TestOpenAIEmptyStreamRetry distinguishes transient empty completions from permanent stops.
func TestOpenAIEmptyStreamRetry(t *testing.T) {
	for _, tc := range []struct {
		name, stream string
		retryable    bool
	}{
		{"empty stop", "data: {\"choices\":[{\"delta\":{\"content\":\"\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n", true},
		{"missing finish", "data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\ndata: [DONE]\n\n", true},
		{"content filter", "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"content_filter\"}]}\n\ndata: [DONE]\n\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := readStream(strings.NewReader(tc.stream), func(string) {})
			var retryable agent.RetryableModelError
			if err == nil || errors.As(err, &retryable) != tc.retryable {
				t.Fatalf("stream retry classification: %v", err)
			}
		})
	}
}

// TestOpenAIRetryClassification separates transient statuses from permanent client failures.
func TestOpenAIRetryClassification(t *testing.T) {
	for _, status := range []int{401, 429, 503} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) }))
		_, err := NewOpenAI(server.URL, "test", "secret", time.Second).Generate(context.Background(), agent.ModelInput{Prompt: "hello"})
		server.Close()
		var retryable agent.RetryableModelError
		if errors.As(err, &retryable) != (status != 401) {
			t.Fatalf("status %d classified incorrectly: %v", status, err)
		}
	}
}

// TestOpenAIIncludesActiveSkills verifies activated instructions reach the actual chat request.
func TestOpenAIIncludesActiveSkills(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Messages []agent.ChatMessage `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil || len(input.Messages) != 4 || !strings.Contains(input.Messages[1].Content, "人生副本规则") || !strings.Contains(input.Messages[2].Content, "分镜规则") {
			t.Errorf("active skills not sent: %+v %v", input, err)
		}
		w.Write([]byte(`{"choices":[{"message":{"content":"建议先拍手部动作"},"finish_reason":"stop"}]}`))
	}))
	defer server.Close()
	_, err := NewOpenAI(server.URL, "test", "key", time.Second).Generate(context.Background(), agent.ModelInput{Prompt: "继续", ActiveSkills: []agent.Skill{{Name: "theme-life-simulation", Content: "人生副本规则"}, {Name: "storyboarding", Content: "分镜规则"}}})
	if err != nil {
		t.Fatal(err)
	}
}

// TestOpenAIFailures rejects incomplete answers and never copies provider errors or credentials into errors.
func TestOpenAIFailures(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
	}{
		{"unauthorized", 401, `{"error":"test-secret"}`},
		{"rate_limit", 429, `test-secret`},
		{"invalid_json", 200, `test-secret`},
		{"empty", 200, `{"choices":[]}`},
		{"truncated", 200, `{"choices":[{"message":{"content":"partial"},"finish_reason":"length"}]}`},
		{"tool_call", 200, `{"choices":[{"message":{"content":""},"finish_reason":"tool_calls"}]}`},
		{"oversize", 200, strings.Repeat("x", (1<<20)+1)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.status); w.Write([]byte(tc.body)) }))
			defer server.Close()
			_, err := NewOpenAI(server.URL, "test", "test-secret", time.Second).Generate(context.Background(), agent.ModelInput{Prompt: "hello"})
			if err == nil || strings.Contains(err.Error(), "test-secret") {
				t.Fatalf("unsafe or missing error: %v", err)
			}
		})
	}
}

// TestOpenAIRedirectAndCancellation prevents redirected credential transmission and honors cancellation.
func TestOpenAIRedirectAndCancellation(t *testing.T) {
	reached := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached = true }))
	defer target.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, 307) }))
	defer origin.Close()
	model := NewOpenAI(origin.URL, "test", "secret", time.Second)
	if _, err := model.Generate(context.Background(), agent.ModelInput{}); err == nil || reached {
		t.Fatal("redirect followed")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := model.Generate(ctx, agent.ModelInput{}); err == nil {
		t.Fatal("cancellation ignored")
	}
}

// TestOpenAITimeout bounds a stalled upstream request using the configured client deadline.
func TestOpenAITimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(150 * time.Millisecond):
		}
	}))
	defer server.Close()
	_, err := NewOpenAI(server.URL, "test", "secret", 30*time.Millisecond).Generate(context.Background(), agent.ModelInput{Prompt: "hello"})
	if err == nil {
		t.Fatal("upstream timeout ignored")
	}
}
