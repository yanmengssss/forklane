package workspace

import (
	"context"
	"strings"
	"time"

	d "server-greate/internal/domain/workspace"
)

type RevisionSummary struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"createdAt"`
}

type RestoreInput struct {
	BaseRevisionID string `json:"baseRevisionId"`
	RevisionID     string `json:"revisionId"`
}

type revisionLister interface {
	Revisions(context.Context, string, string) ([]RevisionSummary, error)
}

// Revisions lists immutable content checkpoints for an owned active project.
func (s *Service) Revisions(ctx context.Context, owner, pid string) ([]RevisionSummary, error) {
	if _, err := s.Get(ctx, owner, pid); err != nil {
		return nil, err
	}
	repo, ok := s.repo.(revisionLister)
	if !ok {
		return nil, d.Fail("unavailable", "历史版本读取不可用")
	}
	return repo.Revisions(ctx, owner, pid)
}

// Restore creates a new content revision from history while preserving the current independent layout.
func (s *Service) Restore(ctx context.Context, owner, pid, key string, input RestoreInput) (d.Project, error) {
	if input.BaseRevisionID == "" || input.RevisionID == "" || strings.TrimSpace(key) == "" || len(key) > 128 {
		return d.Project{}, d.Fail("invalid_input", "恢复需要基础版本、历史版本和有效幂等键")
	}
	if _, err := s.Get(ctx, owner, pid); err != nil {
		return d.Project{}, err
	}
	old, err := s.Revision(ctx, owner, pid, input.RevisionID)
	if err != nil {
		return d.Project{}, err
	}
	old.RevisionID = d.ID()
	return s.repo.Change(ctx, Mutation{Owner: owner, ProjectID: pid, Key: key, Hash: hash(input), Operation: "restore", BaseRevisionID: input.BaseRevisionID, RestoreRevisionID: input.RevisionID, Project: old})
}
