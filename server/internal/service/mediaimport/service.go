package mediaimport

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"

	r "server-greate/internal/domain/runtime"
	w "server-greate/internal/domain/workspace"
)

type Input struct {
	BaseRevisionID string            `json:"baseRevisionId"`
	Media          r.GenerationInput `json:"media"`
	DataBase64     string            `json:"dataBase64"`
}
type Registrar interface {
	RegisterMedia(context.Context, string, string, string, string, r.GenerationInput, json.RawMessage) (r.Job, error)
}
type Projects interface {
	Get(context.Context, string, string) (w.Project, error)
}
type Files interface {
	Save(context.Context, r.Job, []byte) (string, error)
}
type Service struct {
	projects  Projects
	registrar Registrar
	files     Files
}

// New assembles validated external media import without accepting filesystem paths from clients.
func New(projects Projects, registrar Registrar, files Files) *Service {
	return &Service{projects, registrar, files}
}

// Import validates uploaded bytes and delegates owned registration with a content-bound idempotency key.
func (s *Service) Import(ctx context.Context, owner, pid, key string, in Input) (r.Job, error) {
	if strings.TrimSpace(key) == "" || len(key) > 128 || in.BaseRevisionID == "" {
		return r.Job{}, w.Fail("invalid_input", "导入需要作品版本和有效幂等键")
	}
	if _, err := s.projects.Get(ctx, owner, pid); err != nil {
		return r.Job{}, err
	}
	data, err := DecodeFile(in.Media.Mode, in.DataBase64)
	if err != nil {
		return r.Job{}, err
	}
	in.Media.InputRevisionID = in.BaseRevisionID
	// The stable file identity is content-derived so a retry cannot overwrite an existing different upload.
	contentDigest := sha256.Sum256(data)
	metadata, _ := json.Marshal(in.Media)
	identity := sha256.Sum256([]byte(owner + "\x00" + pid + "\x00" + key + "\x00" + hex.EncodeToString(contentDigest[:]) + "\x00" + string(metadata)))
	id := hex.EncodeToString(identity[:16])
	job := r.Job{ID: id, Kind: in.Media.Mode, Owner: owner, ProjectID: pid}
	objectKey, err := s.files.Save(ctx, job, data)
	if err != nil {
		return r.Job{}, err
	}
	result, _ := json.Marshal(map[string]any{"origin": "imported", "objectKey": objectKey, "sha256": hex.EncodeToString(contentDigest[:]), "bytes": len(data), "fileUrl": "/api/v1/projects/" + pid + "/generation-runs/" + id + "/file"})
	return s.registrar.RegisterMedia(ctx, owner, pid, key, id, in.Media, result)
}
