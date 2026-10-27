package media

import (
	"errors"
	"io"
	"os"
	"path/filepath"

	workspace "server-greate/internal/domain/workspace"
)

type ExportFiles struct{ root string }

// NewExportFiles prepares persistent local storage for self-contained HTML exports.
func NewExportFiles(root string) (*ExportFiles, error) {
	if root == "" {
		root = filepath.Join(".run", "exports")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(abs, 0700); err != nil {
		return nil, err
	}
	return &ExportFiles{root: abs}, nil
}

// path accepts only generated identifiers and keeps exports inside their project directory.
func (f *ExportFiles) path(projectID, exportID string) (string, error) {
	if !safeID.MatchString(projectID) || !safeID.MatchString(exportID) {
		return "", workspace.Fail("not_found", "导出文件不存在")
	}
	return filepath.Join(f.root, projectID, exportID+".html"), nil
}

// Save atomically stores a completed HTML file before exposing its URL.
func (f *ExportFiles) Save(projectID, exportID string, data []byte) error {
	path, err := f.path(projectID, exportID)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "export-*.part")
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
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Open returns a stored export or a resource-not-found error.
func (f *ExportFiles) Open(projectID, exportID string) (io.ReadSeekCloser, error) {
	path, err := f.path(projectID, exportID)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, workspace.Fail("not_found", "导出文件不存在")
	}
	return file, err
}
