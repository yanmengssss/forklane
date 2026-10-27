package agent_test

import (
	"context"
	"os"
	"server-greate/internal/agent"
	"server-greate/internal/domain"
	"strings"
	"testing"
)

type promptStore struct{ tasks map[string]domain.Task }

type promptModel struct{}

// Generate returns a local test answer for prompt size checks.
func (promptModel) Generate(_ context.Context, _ agent.ModelInput) (agent.ModelOutput, error) {
	return agent.ModelOutput{Answer: "Test response", Tokens: 1}, nil
}

// Save retains a task for prompt-boundary tests without database dependencies.
func (s *promptStore) Save(task domain.Task) error { s.tasks[task.ID] = task; return nil }

// Load returns a stored task or the missing-file sentinel required by Agent creation.
func (s *promptStore) Load(id string) (domain.Task, error) {
	task, ok := s.tasks[id]
	if !ok {
		return domain.Task{}, os.ErrNotExist
	}
	return task, nil
}

// List returns the task snapshots held by this test store.
func (s *promptStore) List() ([]domain.Task, error) {
	out := []domain.Task{}
	for _, task := range s.tasks {
		out = append(out, task)
	}
	return out, nil
}

// TestCreatePromptByteBoundary verifies Unicode frontend input fits while the hard byte budget remains enforced.
func TestCreatePromptByteBoundary(t *testing.T) {
	store := &promptStore{tasks: map[string]domain.Task{}}
	runtime, err := agent.New(store, promptModel{}, nil, agent.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	trusted := domain.TrustedContext{UserID: "test", Environment: "test"}
	for name, prompt := range map[string]string{"chinese": strings.Repeat("中", 4000), "four_byte": strings.Repeat("🌟", 4000), "at_limit": strings.Repeat("x", agent.MaxPromptBytes)} {
		t.Run(name, func(t *testing.T) {
			if _, err := runtime.Create(trusted, prompt, name); err != nil {
				t.Fatal(err)
			}
		})
	}
	if _, err = runtime.Create(trusted, strings.Repeat("x", agent.MaxPromptBytes+1), "overflow"); err == nil {
		t.Fatal("oversized prompt accepted")
	}
}
