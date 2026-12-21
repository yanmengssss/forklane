package creative

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	d "server-greate/internal/domain/creative"
	w "server-greate/internal/domain/workspace"
)

type SaveInput struct {
	BaseRevisionID string          `json:"baseRevisionId"`
	Kind           string          `json:"kind"`
	Content        json.RawMessage `json:"content"`
}
type Mutation struct {
	Owner, Key, Fingerprint string
	Document                d.Deliverable
}
type Repository interface {
	Save(context.Context, Mutation) (d.Deliverable, error)
	List(context.Context, string, string) ([]d.Deliverable, error)
	Get(context.Context, string, string, string) (d.Deliverable, error)
}
type Projects interface {
	Get(context.Context, string, string) (w.Project, error)
}
type Service struct {
	repo     Repository
	projects Projects
}

// New assembles versioned creative documents independently from chat execution.
func New(repo Repository, projects Projects) *Service {
	return &Service{repo: repo, projects: projects}
}

// Save persists a validated creative document with revision and retry protection.
func (s *Service) Save(ctx context.Context, owner, pid, key string, input SaveInput) (d.Deliverable, error) {
	if _, err := s.projects.Get(ctx, owner, pid); err != nil {
		return d.Deliverable{}, err
	}
	if strings.TrimSpace(key) == "" || len(key) > 128 || input.BaseRevisionID == "" {
		return d.Deliverable{}, w.Fail("invalid_input", "作品版本和有效的幂等键不能为空")
	}
	if err := d.ValidateContent(input.Kind, input.Content); err != nil {
		return d.Deliverable{}, err
	}
	var value any
	_ = json.Unmarshal(input.Content, &value)
	input.Content, _ = json.Marshal(value)
	raw, _ := json.Marshal(input)
	digest := sha256.Sum256(raw)
	document := d.Deliverable{ID: w.ID(), ProjectID: pid, RevisionID: input.BaseRevisionID, Kind: input.Kind, Content: input.Content, Source: "external", CreatedAt: time.Now().UTC()}
	return s.repo.Save(ctx, Mutation{Owner: owner, Key: key, Fingerprint: hex.EncodeToString(digest[:]), Document: document})
}

// CarryForward re-saves an existing owned deliverable onto baseRevisionId without re-sending its JSON body.
func (s *Service) CarryForward(ctx context.Context, owner, pid, deliverableID, baseRevisionID, key string) (d.Deliverable, error) {
	if strings.TrimSpace(deliverableID) == "" {
		return d.Deliverable{}, w.Fail("invalid_input", "创作资料 ID 不能为空")
	}
	existing, err := s.Get(ctx, owner, pid, deliverableID)
	if err != nil {
		return d.Deliverable{}, err
	}
	return s.Save(ctx, owner, pid, key, SaveInput{BaseRevisionID: baseRevisionID, Kind: existing.Kind, Content: existing.Content})
}

// List returns persisted and legacy creative documents with their current revision relevance.
func (s *Service) List(ctx context.Context, owner, pid string) ([]d.Deliverable, error) {
	p, err := s.projects.Get(ctx, owner, pid)
	if err != nil {
		return nil, err
	}
	items, err := s.repo.List(ctx, owner, pid)
	if err != nil {
		return nil, err
	}
	for i := range items {
		items[i].Outdated = items[i].RevisionID != p.RevisionID || items[i].Source == "imported-outdated"
	}
	return items, nil
}

// Get loads one owned immutable creative document without trusting caller ownership claims.
func (s *Service) Get(ctx context.Context, owner, pid, id string) (d.Deliverable, error) {
	p, err := s.projects.Get(ctx, owner, pid)
	if err != nil {
		return d.Deliverable{}, err
	}
	item, err := s.repo.Get(ctx, owner, pid, id)
	item.Outdated = item.RevisionID != p.RevisionID || item.Source == "imported-outdated"
	return item, err
}
