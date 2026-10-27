package skills

import (
	"context"
	"embed"
	"fmt"
	"strings"

	"server-greate/internal/agent"
)

//go:embed contract.md */SKILL.md
var files embed.FS

var names = map[string]bool{
	"story-planning":        true,
	"screenplay":            true,
	"art-direction":         true,
	"asset-generation":      true,
	"storyboarding":         true,
	"video-production":      true,
	"creative-partner":      true,
	"theme-life-simulation": true,
}

// Catalog loads the versioned creative instructions embedded in the worker binary.
type Catalog struct{}

// Load returns a named skill together with the shared handoff contract.
func (Catalog) Load(ctx context.Context, name string) (agent.Skill, error) {
	if err := ctx.Err(); err != nil {
		return agent.Skill{}, err
	}
	if !names[name] {
		return agent.Skill{}, fmt.Errorf("unknown creative skill: %s", name)
	}
	content, err := files.ReadFile(name + "/SKILL.md")
	if err != nil {
		return agent.Skill{}, err
	}
	contract, err := files.ReadFile("contract.md")
	if err != nil {
		return agent.Skill{}, err
	}
	return agent.Skill{Name: name, Content: strings.Join([]string{string(contract), string(content)}, "\n\n")}, nil
}
