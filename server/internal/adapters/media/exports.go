package media

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"

	workspace "server-greate/internal/domain/workspace"
	storage "server-greate/internal/service/media"
)

type ExportFiles struct{ *objects }

// NewExportFiles configures immutable exports using the same OSS service as media.
func NewExportFiles(files storage.Files, bucket string) (*ExportFiles, error) {
	store, err := newObjects(files, bucket)
	if err != nil {
		return nil, err
	}
	return &ExportFiles{store}, nil
}

// exportKey binds an immutable HTML file to an authorized owner and project.
func exportKey(owner, projectID, exportID string) (string, error) {
	if !safeOwner.MatchString(owner) || !safeID.MatchString(projectID) || !safeID.MatchString(exportID) {
		return "", workspace.Fail("not_found", "导出文件不存在")
	}
	return "forklane/" + owner + "/projects/" + projectID + "/exports/" + exportID + ".html", nil
}

// Save uploads the standalone player and checks all bytes before returning.
func (f *ExportFiles) Save(ctx context.Context, owner, projectID, exportID string, data []byte) error {
	key, err := exportKey(owner, projectID, exportID)
	if err != nil {
		return err
	}
	return f.put(ctx, owner, key, "text/html", data, sha256.Sum256(data))
}

// Open obtains a fresh URL for each authorized download.
func (f *ExportFiles) Open(ctx context.Context, owner, projectID, exportID string) (io.ReadSeekCloser, error) {
	key, err := exportKey(owner, projectID, exportID)
	if err != nil {
		return nil, err
	}
	file, err := f.open(ctx, key)
	if errors.Is(err, storage.ErrObjectMissing) {
		return nil, workspace.Fail("not_found", "导出文件不存在")
	}
	return file, err
}
