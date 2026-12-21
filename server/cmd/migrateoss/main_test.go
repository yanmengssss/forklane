package main

import (
	"path/filepath"
	"testing"
)

// TestOptions keeps preview mode default and prevents an empty filter from expanding the scope.
func TestOptions(t *testing.T) {
	t.Setenv("FORKLANE_MEDIA_DIR", "old")
	t.Setenv("FORKLANE_EXPORT_DIR", "")
	o, err := options(nil)
	if err != nil || o.Apply || o.Project != "" || o.MediaDir != "old" || o.ExportDir != filepath.Join(".run", "exports") {
		t.Fatal(o, err)
	}
	if _, err = options([]string{"-apply", "-project="}); err == nil {
		t.Fatal("accepted explicit empty filter")
	}
	if _, err = options([]string{"-apply", "typo"}); err == nil {
		t.Fatal("accepted unexpected argument")
	}
	o, err = options([]string{"-apply", "-project", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "-media-dir", "media", "-export-dir", "html"})
	if err != nil || !o.Apply || o.MediaDir != "media" || o.ExportDir != "html" || o.Project != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Fatal(o, err)
	}
}
