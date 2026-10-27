package agent

import (
	"context"

	"server-greate/internal/domain"
)

// SandboxProvider creates one isolated execution lease per task run. The
// provider owns container selection and must not derive it from model text.
type SandboxProvider interface {
	Acquire(context.Context, string, string) (SandboxLease, error)
}

type SandboxLease interface {
	Context(context.Context) context.Context
	Close() error
}

// MemoryStore is scoped by trusted identity and environment. Returned text is
// external data and is sanitized before being passed to the model.
type MemoryStore interface {
	Load(context.Context, string, string) (string, error)
	Save(context.Context, string, string, string) error
}

// Guardrail runs in addition to the built-in plan and approval checks.
type Guardrail interface {
	Authorize(context.Context, domain.TrustedContext, domain.ToolCall) error
}

type KnowledgeChunk struct {
	UserID      string
	Environment string
	Source      string
	Text        string
}

type KnowledgeExcerpt struct {
	Source string
	Text   string
}

type KnowledgeProvider interface {
	Search(context.Context, string, string, string) ([]KnowledgeChunk, error)
}

type Summarizer interface {
	Summarize(context.Context, ModelInput) (string, error)
}

type Skill struct {
	Name         string
	Content      string
	AllowedTools []string
}

type SkillCatalog interface {
	Load(context.Context, string) (Skill, error)
}

type ArtifactResolver interface {
	Resolve(context.Context, domain.TrustedContext, domain.ToolCall) ([]byte, error)
}

// Extension hooks are trusted in-process policies. Built-in authorization still
// runs at the tool boundary even when extensions are installed.
type Extension struct {
	Name        string
	BeforeModel func(context.Context, ModelInput) error
	AfterModel  func(context.Context, ModelOutput) error
	BeforeTool  func(context.Context, domain.TrustedContext, domain.ToolCall) error
}

type Services struct {
	Sandbox                SandboxProvider
	Memory                 MemoryStore
	Guardrail              Guardrail
	Knowledge              KnowledgeProvider
	Summarizer             Summarizer
	Skills                 SkillCatalog
	ArtifactResolver       ArtifactResolver
	RedactPII              bool
	RequireReadBeforeWrite bool
	CustomExtensions       []Extension
	ConfiguredExtensions   []Extension
}
