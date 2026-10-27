package media

import (
	"io"
	"strings"
	"testing"

	workspace "server-greate/internal/domain/workspace"
)

// TestExportFilesPersistAndRejectPaths verifies a saved HTML survives a new adapter instance.
func TestExportFilesPersistAndRejectPaths(t *testing.T) {
	root := t.TempDir()
	projectID, exportID := workspace.ID(), workspace.ID()
	first, err := NewExportFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	if err = first.Save(projectID, exportID, []byte("<!doctype html>")); err != nil {
		t.Fatal(err)
	}
	second, err := NewExportFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	file, err := second.Open(projectID, exportID)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil || string(data) != "<!doctype html>" {
		t.Fatalf("saved export: %q, %v", data, err)
	}
	if _, err = second.Open(projectID, "../escape"); err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Fatal("unsafe export ID was accepted")
	}
}
