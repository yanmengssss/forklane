package media

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	d "server-greate/internal/domain/runtime"
)

var safeID = regexp.MustCompile(`^[a-f0-9]{32}$`)

type Files struct{ root string }

// NewFiles prepares persistent local storage for generated media artifacts.
func NewFiles(root string) (*Files, error) {
	if root == "" {
		root = filepath.Join(".run", "media")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(abs, 0700); err != nil {
		return nil, err
	}
	return &Files{root: abs}, nil
}

// Path returns a deterministic location for an internally generated job ID.
func (f *Files) Path(job d.Job) (string, error) {
	if !safeID.MatchString(job.ID) {
		return "", errors.New("invalid media job ID")
	}
	ext := ""
	switch job.Kind {
	case d.Image:
		ext = ".png"
	case d.Video:
		ext = ".mp4"
	default:
		return "", errors.New("job has no media file")
	}
	return filepath.Join(f.root, job.ID+ext), nil
}

// Save writes a generated file atomically before its database result is committed.
func (f *Files) Save(ctx context.Context, job d.Job, data []byte) error {
	path, err := f.Path(job)
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return errors.New("generated media is empty")
	}
	tmp, err := os.CreateTemp(f.root, job.ID+"-*.part")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if _, err = tmp.Write(data); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Open reads the completed artifact for an authorized succeeded media job.
func (f *Files) Open(job d.Job) (io.ReadSeekCloser, string, error) {
	if job.Status != d.Succeeded {
		return nil, "", errors.New("media job is not complete")
	}
	path, err := f.Path(job)
	if err != nil {
		return nil, "", err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, "", err
	}
	typeName := "image/png"
	if strings.HasSuffix(path, ".mp4") {
		typeName = "video/mp4"
	}
	return file, typeName, nil
}
