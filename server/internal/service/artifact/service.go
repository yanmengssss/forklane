package artifact

import (
	"context"
	"io"

	d "server-greate/internal/domain/runtime"
)

type Files interface {
	Open(context.Context, d.Job) (io.ReadSeekCloser, string, error)
}
type Service struct{ files Files }

// New builds the generated artifact reader used after job authorization.
func New(files Files) *Service { return &Service{files: files} }

// Open returns only a completed image or video artifact from an authorized job.
func (s *Service) Open(ctx context.Context, job d.Job) (io.ReadSeekCloser, string, error) {
	if job.Status != d.Succeeded || (job.Kind != d.Image && job.Kind != d.Video) {
		return nil, "", d.ErrNotFound
	}
	return s.files.Open(ctx, job)
}
