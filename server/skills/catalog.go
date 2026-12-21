package skills

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"strings"

	"server-greate/internal/agent"
)

//go:embed contract.md */SKILL.md storyboarding/review.md
var files embed.FS

// StoryboardReview gives remote clients the same review worksheet as local editors.
func (c Catalog) StoryboardReview() (string, error) {
	return c.read("storyboarding/review.md")
}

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

// Catalog uses the embedded release unless the server supplies a trusted development directory.
type Catalog struct{ Source fs.FS }

// read rejects incomplete file updates instead of signing an empty version.
func (c Catalog) read(path string) (string, error) {
	source := c.Source
	if source == nil {
		source = files
	}
	data, err := fs.ReadFile(source, path)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(string(data)) == "" {
		return "", fmt.Errorf("empty creative instructions: %s", path)
	}
	return string(data), nil
}

// Role loads an allowlisted Skill without the legacy chat handoff contract.
func (c Catalog) Role(ctx context.Context, name string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !names[name] {
		return "", fmt.Errorf("unknown creative skill: %s", name)
	}
	return c.read(name + "/SKILL.md")
}

// Load returns a named skill together with the shared handoff contract.
func (c Catalog) Load(ctx context.Context, name string) (agent.Skill, error) {
	content, err := c.Role(ctx, name)
	if err != nil {
		return agent.Skill{}, err
	}
	contract, err := c.read("contract.md")
	if err != nil {
		return agent.Skill{}, err
	}
	return agent.Skill{Name: name, Content: strings.Join([]string{contract, content}, "\n\n")}, nil
}
