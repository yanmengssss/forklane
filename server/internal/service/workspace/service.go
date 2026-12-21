package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"

	d "server-greate/internal/domain/workspace"
)

type CreateInput struct {
	Title     string          `json:"title"`
	Theme     string          `json:"theme"`
	Style     string          `json:"style"`
	Mode      string          `json:"mode"`
	Story     json.RawMessage `json:"story"`
	Positions json.RawMessage `json:"positions"`
}
type ChangeInput struct {
	BaseRevisionID string          `json:"baseRevisionId"`
	Story          json.RawMessage `json:"story"`
	Title          *string         `json:"title,omitempty"`
	Theme          *string         `json:"theme,omitempty"`
	Style          *string         `json:"style,omitempty"`
	Mode           *string         `json:"mode,omitempty"`
}
type LayoutInput struct {
	BaseLayoutVersion int64           `json:"baseLayoutVersion"`
	Positions         json.RawMessage `json:"positions"`
}
type Mutation struct {
	Owner, ProjectID, Key, Hash, Operation, BaseRevisionID string
	RestoreRevisionID                                      string
	BaseLayoutVersion                                      int64
	Project                                                d.Project
}
type Repository interface {
	Create(context.Context, Mutation) (d.Project, error)
	List(context.Context, string) ([]d.Project, error)
	Get(context.Context, string, string) (d.Project, error)
	Change(context.Context, Mutation) (d.Project, error)
	Layout(context.Context, Mutation) (d.Project, error)
	Delete(context.Context, string, string) error
	Revision(context.Context, string, string, string) (d.Project, error)
	Events(context.Context, string, string, int64, int) (d.EventPage, error)
}
type Service struct{ repo Repository }

// New constructs the workspace application service with its repository.
func New(repo Repository) *Service { return &Service{repo: repo} }

// hash computes the canonical request digest for idempotency.
func hash(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// validatePositions checks that canvas coordinates have the expected numeric object shape.
func validatePositions(raw json.RawMessage) error {
	var positions map[string]struct {
		X *float64 `json:"x"`
		Y *float64 `json:"y"`
	}
	if len(raw) == 0 || string(raw) == "null" {
		return d.Fail("invalid_input", "positions must be an object")
	}
	if err := json.Unmarshal(raw, &positions); err != nil {
		return d.Fail("invalid_input", "positions must contain numeric x/y coordinates")
	}
	for _, position := range positions {
		if position.X == nil || position.Y == nil {
			return d.Fail("invalid_input", "each position requires numeric x and y")
		}
	}
	return nil
}

// Create creates a project with a first immutable story revision and independent layout.
func (s *Service) Create(ctx context.Context, owner, key string, input CreateInput) (d.Project, error) {
	if strings.TrimSpace(input.Title) == "" || len(input.Title) > 500 {
		return d.Project{}, d.Fail("invalid_input", "title is required and must fit 500 bytes")
	}
	if input.Style == "" {
		input.Style = d.StyleLifeSimulation
	}
	if input.Style != d.StyleLifeSimulation {
		return d.Project{}, d.Fail("invalid_input", "only life_sim can be selected for new projects")
	}
	story, err := d.NormalizeStory(input.Story)
	if err != nil {
		return d.Project{}, err
	}
	if len(input.Positions) == 0 {
		input.Positions = json.RawMessage(`{}`)
	}
	if err = validatePositions(input.Positions); err != nil {
		return d.Project{}, err
	}
	return s.repo.Create(ctx, Mutation{Owner: owner, Key: key, Hash: hash(input), Operation: "create", Project: d.Project{ID: d.ID(), RevisionID: d.ID(), Title: input.Title, Theme: input.Theme, Style: input.Style, Mode: input.Mode, Story: story, Positions: input.Positions, LayoutVersion: 1}})
}

// List returns the current owner accessible projects.
func (s *Service) List(ctx context.Context, owner string) ([]d.Project, error) {
	return s.repo.List(ctx, owner)
}

// Get loads an active project only within the supplied owner scope.
func (s *Service) Get(ctx context.Context, owner, id string) (d.Project, error) {
	return s.repo.Get(ctx, owner, id)
}

// Change saves a new story revision with compare and swap and idempotency protection.
func (s *Service) Change(ctx context.Context, owner, id, key string, input ChangeInput) (d.Project, error) {
	if input.BaseRevisionID == "" {
		return d.Project{}, d.Fail("invalid_input", "baseRevisionId is required")
	}
	project, err := s.repo.Get(ctx, owner, id)
	if err != nil {
		return d.Project{}, err
	}
	if len(input.Story) > 0 {
		project.Story, err = d.NormalizeStory(input.Story)
		if err != nil {
			return d.Project{}, err
		}
	}
	if input.Title != nil {
		if strings.TrimSpace(*input.Title) == "" || len(*input.Title) > 500 {
			return d.Project{}, d.Fail("invalid_input", "invalid title")
		}
		project.Title = *input.Title
	}
	if input.Theme != nil {
		project.Theme = *input.Theme
	}
	if input.Style != nil {
		if *input.Style != project.Style && *input.Style != d.StyleLifeSimulation {
			return d.Project{}, d.Fail("invalid_input", "only life_sim can be selected")
		}
		project.Style = *input.Style
	}
	if input.Mode != nil {
		project.Mode = *input.Mode
	}
	project.RevisionID = d.ID()
	return s.repo.Change(ctx, Mutation{Owner: owner, ProjectID: id, Key: key, Hash: hash(input), Operation: "change", BaseRevisionID: input.BaseRevisionID, Project: project})
}

// Layout saves canvas coordinates with a separate layout compare and swap.
func (s *Service) Layout(ctx context.Context, owner, id, key string, input LayoutInput) (d.Project, error) {
	if input.BaseLayoutVersion < 1 {
		return d.Project{}, d.Fail("invalid_input", "baseLayoutVersion must be positive")
	}
	if err := validatePositions(input.Positions); err != nil {
		return d.Project{}, err
	}
	return s.repo.Layout(ctx, Mutation{Owner: owner, ProjectID: id, Key: key, Hash: hash(input), Operation: "layout", BaseLayoutVersion: input.BaseLayoutVersion, Project: d.Project{Positions: input.Positions}})
}

// Delete soft deletes an owner scoped project and records its deletion event.
func (s *Service) Delete(ctx context.Context, owner, id string) error {
	return s.repo.Delete(ctx, owner, id)
}

// Revision loads immutable story content within the project owner scope.
func (s *Service) Revision(ctx context.Context, owner, id, revision string) (d.Project, error) {
	return s.repo.Revision(ctx, owner, id, revision)
}

// Validate validates the requested story revision without modifying the project.
func (s *Service) Validate(ctx context.Context, owner, id, revision string) (d.Validation, error) {
	var p d.Project
	var err error
	if revision == "" {
		p, err = s.repo.Get(ctx, owner, id)
	} else {
		p, err = s.repo.Revision(ctx, owner, id, revision)
	}
	if err != nil {
		return d.Validation{}, err
	}
	return d.ValidateStory(p.Story), nil
}

// Events returns an ordered page of owner scoped project events.
func (s *Service) Events(ctx context.Context, owner, id string, after int64, limit int) (d.EventPage, error) {
	if after < 0 {
		return d.EventPage{}, d.Fail("invalid_input", "after must not be negative")
	}
	if limit == 0 {
		limit = 100
	}
	if limit < 1 || limit > 500 {
		return d.EventPage{}, d.Fail("invalid_input", "limit must be between 1 and 500")
	}
	return s.repo.Events(ctx, owner, id, after, limit)
}
