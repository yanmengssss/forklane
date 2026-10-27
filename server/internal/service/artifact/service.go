package artifact

import (
	"errors"
	"io"

	d "server-greate/internal/domain/runtime"
)

type Files interface {
	Open(d.Job) (io.ReadSeekCloser, string, error)
}
type Service struct{ files Files }

// New builds the generated artifact reader used after job authorization.
func New(files Files) *Service { return &Service{files: files} }

// Open returns only a completed image or video artifact from an authorized job.
func (s *Service) Open(job d.Job) (io.ReadSeekCloser, string, error) {
	if job.Status != d.Succeeded || (job.Kind != d.Image && job.Kind != d.Video) {
		return nil, "", d.ErrNotFound
	}
	file, mediaType, err := s.files.Open(job)
	if err != nil {
		return nil, "", errors.New("generated artifact unavailable")
	}
	return file, mediaType, nil
}
