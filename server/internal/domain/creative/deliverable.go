package creative

import (
	"encoding/json"
	"strings"
	"time"

	workspace "server-greate/internal/domain/workspace"
)

type Deliverable struct {
	ID         string          `json:"id"`
	ProjectID  string          `json:"projectId"`
	RevisionID string          `json:"revisionId"`
	Kind       string          `json:"kind"`
	Content    json.RawMessage `json:"content"`
	Source     string          `json:"source"`
	CreatedAt  time.Time       `json:"createdAt"`
	Outdated   bool            `json:"outdated"`
}

// ValidateContent checks the supported creative document kinds and bounded object payloads.
func ValidateContent(kind string, content json.RawMessage) error {
	switch kind {
	case "story-planning", "screenplay", "art-direction", "storyboarding":
	default:
		return workspace.Fail("invalid_input", "不支持的创作资料类型")
	}
	var object map[string]json.RawMessage
	if len(content) > 512<<10 || json.Unmarshal(content, &object) != nil || len(object) == 0 {
		return workspace.Fail("invalid_input", "创作资料必须是非空 JSON 对象且不超过 512 KiB")
	}
	if title, ok := object["title"]; ok {
		var text string
		if json.Unmarshal(title, &text) != nil || strings.TrimSpace(text) == "" {
			return workspace.Fail("invalid_input", "创作资料标题不能为空")
		}
	}
	return nil
}
