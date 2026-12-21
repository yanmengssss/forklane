package export

import (
	"context"
	"encoding/json"
	"strings"

	"server-greate/internal/domain/creative"
	"server-greate/internal/domain/workspace"
)

// Plans supplies owner-scoped creative documents, newest first.
type Plans interface {
	List(context.Context, string, string) ([]creative.Deliverable, error)
}

type afterword struct {
	Title   string            `json:"title"`
	Intro   string            `json:"intro"`
	Source  string            `json:"source"`
	Choices map[string]string `json:"choices"`
}

// WithPlans enables optional journal commentary from a project's active story plan.
func (s *Service) WithPlans(plans Plans) *Service {
	s.plans = plans
	return s
}

type transcript struct {
	VideoID string   `json:"videoJobId"`
	Lines   []string `json:"lines"`
}

// playerNotes only exposes current route notes and transcripts matching the selected video jobs.
func (s *Service) playerNotes(ctx context.Context, owner string, project workspace.Project, videos map[string]string) (*afterword, map[string][]string, error) {
	if s.plans == nil {
		return nil, nil, nil
	}
	documents, err := s.plans.List(ctx, owner, project.ID)
	if err != nil {
		return nil, nil, err
	}
	var notes *afterword
	lines := map[string][]string{}
	seen := map[string]bool{}
	for _, doc := range documents {
		if doc.Outdated || doc.RevisionID != project.RevisionID || seen[doc.Kind] {
			continue
		}
		seen[doc.Kind] = true
		switch doc.Kind {
		case "story-planning":
			var content struct {
				Afterword afterword `json:"afterword"`
			}
			if json.Unmarshal(doc.Content, &content) == nil && strings.TrimSpace(content.Afterword.Title) != "" {
				notes = &content.Afterword
			}
		case "screenplay":
			var content struct {
				Transcripts map[string]transcript `json:"transcripts"`
			}
			if json.Unmarshal(doc.Content, &content) != nil {
				continue
			}
			for node, track := range content.Transcripts {
				if track.VideoID != "" && videos[node] == track.VideoID && len(track.Lines) > 0 {
					lines[node] = track.Lines
				}
			}
		}
	}
	return notes, lines, nil
}
