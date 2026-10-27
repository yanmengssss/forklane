package agent

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"server-greate/internal/domain"
)

type contractStore struct{ tasks map[string]domain.Task }

// Save stores a task snapshot for contract tests.
func (s *contractStore) Save(task domain.Task) error { s.tasks[task.ID] = task; return nil }

// Load finds a previously stored task snapshot.
func (s *contractStore) Load(id string) (domain.Task, error) {
	task, ok := s.tasks[id]
	if !ok {
		return task, os.ErrNotExist
	}
	return task, nil
}

// List returns the task snapshots available to recovery.
func (s *contractStore) List() ([]domain.Task, error) { return nil, nil }

type contractModel struct {
	outputs []ModelOutput
	errors  []error
	inputs  []ModelInput
}

// Generate serves one scripted response per attempted model call.
func (m *contractModel) Generate(_ context.Context, input ModelInput) (ModelOutput, error) {
	m.inputs = append(m.inputs, input)
	index := len(m.inputs) - 1
	if index < len(m.errors) && m.errors[index] != nil {
		return ModelOutput{}, m.errors[index]
	}
	return m.outputs[index], nil
}

// TestOutputContractRepairsWithinBudget checks feedback, final validation and accounting.
func TestOutputContractRepairsWithinBudget(t *testing.T) {
	store := &contractStore{tasks: map[string]domain.Task{}}
	model := &contractModel{outputs: []ModelOutput{{Answer: "wrong", Tokens: 2}, {Answer: `{"ok":true}`, Tokens: 3}}}
	a, err := New(store, model, nil, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	trusted := domain.TrustedContext{UserID: "u", Environment: "p"}
	task, err := a.Create(trusted, "produce JSON", "repair")
	if err != nil {
		t.Fatal(err)
	}
	contract := OutputContract{Name: "json", Validate: func(answer string) error {
		if answer != `{"ok":true}` {
			return errors.New("ok must be true")
		}
		return nil
	}}
	if err = a.RunWithContract(context.Background(), trusted, task.ID, contract); err != nil {
		t.Fatal(err)
	}
	result, _ := store.Load(task.ID)
	if result.ModelCalls != 2 || result.TokensUsed != 5 || result.Answer != `{"ok":true}` || !strings.Contains(model.inputs[1].Prompt, "ok must be true") {
		t.Fatalf("repair was not accounted for: %+v inputs=%+v", result, model.inputs)
	}
}

// TestOutputContractFailsClosed rejects repeated invalid outputs without saving a false success.
func TestOutputContractFailsClosed(t *testing.T) {
	store := &contractStore{tasks: map[string]domain.Task{}}
	model := &contractModel{outputs: []ModelOutput{{Answer: "bad"}, {Answer: "bad"}}}
	limits := DefaultLimits()
	limits.MaxModelAttempts = 2
	a, _ := New(store, model, nil, limits)
	trusted := domain.TrustedContext{UserID: "u", Environment: "p"}
	task, _ := a.Create(trusted, "produce", "invalid")
	contract := OutputContract{Name: "format", Validate: func(string) error { return errors.New("missing fields") }}
	if err := a.RunWithContract(context.Background(), trusted, task.ID, contract); err == nil {
		t.Fatal("invalid answer succeeded")
	}
	result, _ := store.Load(task.ID)
	if result.Status != domain.Failed || result.ModelCalls != 2 {
		t.Fatalf("invalid result should fail after bounded repair attempts: %+v", result)
	}
}

// TestRetryableModelErrorRetriesOnlyClassifiedFailures checks transport retry scope.
func TestRetryableModelErrorRetriesOnlyClassifiedFailures(t *testing.T) {
	for _, retryable := range []bool{true, false} {
		store := &contractStore{tasks: map[string]domain.Task{}}
		failure := error(errors.New("transport failed"))
		if retryable {
			failure = RetryableModelError{Err: failure}
		}
		model := &contractModel{errors: []error{failure}, outputs: []ModelOutput{{}, {Answer: "done"}}}
		a, _ := New(store, model, nil, DefaultLimits())
		trusted := domain.TrustedContext{UserID: "u", Environment: "p"}
		task, _ := a.Create(trusted, "request", "transport")
		err := a.Run(context.Background(), trusted, task.ID)
		if retryable && err != nil || !retryable && err == nil {
			t.Fatalf("retryable=%v run=%v", retryable, err)
		}
		want := 1
		if retryable {
			want = 2
		}
		result, _ := store.Load(task.ID)
		if result.ModelCalls != want {
			t.Fatalf("retryable=%v calls=%d", retryable, result.ModelCalls)
		}
	}
}

// TestReadOnlyToolRetriesOnlyDeclaredTransientErrors verifies safe tool replay.
func TestReadOnlyToolRetriesOnlyDeclaredTransientErrors(t *testing.T) {
	store := &contractStore{tasks: map[string]domain.Task{}}
	plan := &domain.Plan{Summary: "read", Calls: []domain.ToolCall{{Name: "read", Target: "node", Arguments: []byte(`{}`)}}}
	model := &contractModel{outputs: []ModelOutput{{Plan: plan, Tokens: 1}, {Answer: "done", Tokens: 1}}}
	calls := 0
	tool := Tool{Name: "read", TargetType: "node", Schema: map[string]ArgField{}, Timeout: time.Second,
		InScope: func(domain.TrustedContext, domain.ToolCall) bool { return true },
		Execute: func(context.Context, domain.ToolCall) (string, error) {
			calls++
			if calls == 1 {
				return "", ToolError{Kind: ToolRetryable, Err: errors.New("temporary")}
			}
			return "content", nil
		}}
	a, err := New(store, model, []Tool{tool}, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	trusted := domain.TrustedContext{UserID: "u", Environment: "p", AllowedTools: map[string]bool{"read": true}}
	task, _ := a.Create(trusted, "read node", "read-retry")
	if err := a.Run(context.Background(), trusted, task.ID); err != nil {
		t.Fatal(err)
	}
	result, _ := store.Load(task.ID)
	if calls != 2 || result.Status != domain.Succeeded || len(result.Actions) != 1 || result.Actions[0].State != "verified" {
		t.Fatalf("read retry failed: calls=%d task=%+v", calls, result)
	}
}
