package media

import (
	"io"
	"server-greate/internal/testoss"
	"strings"
	"testing"

	workspace "server-greate/internal/domain/workspace"
)

// TestExportFilesPersistAndRejectPaths verifies a saved HTML survives a new adapter instance.
func TestExportFilesPersistAndRejectPaths(t *testing.T) {
	store := testoss.New(t)
	projectID, exportID := workspace.ID(), workspace.ID()
	first, err := NewExportFiles(store.Client(), "bucket")
	if err != nil {
		t.Fatal(err)
	}
	if err = first.Save(t.Context(), "owner", projectID, exportID, []byte("<!doctype html>")); err != nil {
		t.Fatal(err)
	}
	second, err := NewExportFiles(store.Client(), "bucket")
	if err != nil {
		t.Fatal(err)
	}
	file, err := second.Open(t.Context(), "owner", projectID, exportID)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil || string(data) != "<!doctype html>" {
		t.Fatalf("saved export: %q, %v", data, err)
	}
	if _, err = second.Open(t.Context(), "owner", projectID, "../escape"); err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Fatal("unsafe export ID was accepted")
	}
}
