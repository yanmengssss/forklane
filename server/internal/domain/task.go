package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"
)

type Status string

const (
	Created          Status = "created"
	Planning         Status = "planning"
	AwaitingApproval Status = "awaiting_approval"
	Running          Status = "running"
	Verifying        Status = "verifying"
	Succeeded        Status = "succeeded"
	Failed           Status = "failed"
	NeedsInput       Status = "needs_input"
)

var transitions = map[Status]map[Status]bool{
	Created:          {Planning: true, Failed: true},
	Planning:         {AwaitingApproval: true, Running: true, NeedsInput: true, Failed: true},
	AwaitingApproval: {Running: true, Failed: true},
	Running:          {Verifying: true, Failed: true, NeedsInput: true},
	Verifying:        {Succeeded: true, Failed: true, NeedsInput: true},
}

type TrustedContext struct {
	UserID       string          `json:"user_id"`
	Environment  string          `json:"environment"`
	AllowedTools map[string]bool `json:"-"`
	Permissions  map[string]bool `json:"-"`
}

type ToolCall struct {
	Name      string          `json:"name"`
	Target    string          `json:"target"`
	Arguments json.RawMessage `json:"arguments"`
}

type Plan struct {
	Summary string     `json:"summary"`
	Calls   []ToolCall `json:"calls"`
	Digest  string     `json:"digest"`
}

func (p *Plan) Seal(environment string) error {
	b, err := json.Marshal(struct {
		Environment string
		Summary     string
		Calls       []ToolCall
	}{environment, p.Summary, p.Calls})
	if err != nil {
		return err
	}
	h := sha256.Sum256(b)
	p.Digest = hex.EncodeToString(h[:])
	return nil
}

type Approval struct {
	UserID      string    `json:"user_id"`
	Environment string    `json:"environment"`
	PlanDigest  string    `json:"plan_digest"`
	At          time.Time `json:"at"`
}

type Action struct {
	ID                      string     `json:"id"`
	Name                    string     `json:"name"`
	Target                  string     `json:"target"`
	ArgumentsDigest         string     `json:"arguments_digest"`
	ResolvedArgumentsDigest string     `json:"resolved_arguments_digest,omitempty"`
	State                   string     `json:"state"`
	Evidence                string     `json:"evidence,omitempty"`
	Error                   string     `json:"error,omitempty"`
	ErrorKind               string     `json:"error_kind,omitempty"`
	AuditFields             []string   `json:"audit_fields,omitempty"`
	Artifacts               []Artifact `json:"artifacts,omitempty"`
	StartedAt               time.Time  `json:"started_at"`
	EndedAt                 time.Time  `json:"ended_at,omitempty"`
}

type Artifact struct {
	ID        string `json:"id"`
	MediaType string `json:"media_type"`
	Size      int64  `json:"size"`
}

type Event struct {
	Sequence uint64    `json:"sequence"`
	Type     string    `json:"type"`
	Message  string    `json:"message"`
	At       time.Time `json:"at"`
}

type Todo struct {
	ActionIndex int    `json:"action_index"`
	Name        string `json:"name"`
	Target      string `json:"target"`
	State       string `json:"state"`
}

type Task struct {
	ID            string         `json:"id"`
	UserID        string         `json:"user_id"`
	Environment   string         `json:"environment"`
	Prompt        string         `json:"prompt"`
	Title         string         `json:"title,omitempty"`
	Status        Status         `json:"status"`
	Plan          *Plan          `json:"plan,omitempty"`
	Approval      *Approval      `json:"approval,omitempty"`
	Actions       []Action       `json:"actions,omitempty"`
	Todos         []Todo         `json:"todos,omitempty"`
	PromotedTools []string       `json:"promoted_tools,omitempty"`
	ActiveSkills  []string       `json:"active_skills,omitempty"`
	SkillTools    []string       `json:"skill_tools,omitempty"`
	Events        []Event        `json:"events"`
	Answer        string         `json:"answer,omitempty"`
	Draft         string         `json:"draft,omitempty"`
	Error         string         `json:"error,omitempty"`
	ModelCalls    int            `json:"model_calls"`
	TokensUsed    int            `json:"tokens_used"`
	CostMicros    int64          `json:"cost_micros"`
	LoopCounts    map[string]int `json:"loop_counts,omitempty"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

func (t *Task) Transition(next Status, message string) error {
	if !transitions[t.Status][next] {
		return errors.New("invalid task state transition")
	}
	t.Status = next
	t.Record("state", message)
	return nil
}

func (t *Task) Record(kind, message string) {
	now := time.Now().UTC()
	t.UpdatedAt = now
	t.Events = append(t.Events, Event{Sequence: uint64(len(t.Events) + 1), Type: kind, Message: message, At: now})
}
