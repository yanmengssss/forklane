package ossmigration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	d "server-greate/internal/domain/runtime"
	w "server-greate/internal/domain/workspace"
)

const pid = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
const jid = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
const eid = "cccccccccccccccccccccccccccccccc"

var png = []byte("\x89PNG\r\n\x1a\nfixture")

type fixture struct {
	job       d.Job
	key       string
	conflict  bool
	saved     int
	uploadErr error
}

// ProjectOwners returns the fake owner's active project only for a matching scope.
func (f *fixture) ProjectOwners(_ context.Context, p string) (map[string]string, error) {
	if p != "" && p != pid {
		return nil, nil
	}
	return map[string]string{pid: "writer"}, nil
}

// LegacyMediaPage models one page followed by an empty result.
func (f *fixture) LegacyMediaPage(_ context.Context, owner, p, after string) ([]d.Job, error) {
	if owner != "writer" || p != pid {
		return nil, errors.New("scope mismatch")
	}
	if after != "" || f.job.ID == "" {
		return nil, nil
	}
	return []d.Job{f.job}, nil
}

// AttachObjectKey simulates publication against the scanned snapshot.
func (f *fixture) AttachObjectKey(_ context.Context, j d.Job, key string) (bool, error) {
	if f.conflict || j.Owner != f.job.Owner || !bytes.Equal(j.Result, f.job.Result) {
		return false, nil
	}
	f.key = key
	f.job.Result = json.RawMessage(`{"objectKey":"published"}`)
	return true, nil
}

// Save records delivery to an in-memory adapter without network access.
func (f *fixture) Save(_ context.Context, j d.Job, data []byte) (string, error) {
	f.saved++
	if j.Owner != "writer" || j.ProjectID != pid || len(data) == 0 {
		return "", errors.New("invalid destination")
	}
	return "published", f.uploadErr
}

type htmlSink struct {
	data  []byte
	err   error
	calls int
}
type reader struct{ *bytes.Reader }

// Close releases the in-memory handle.
func (reader) Close() error { return nil }

// Open verifies the export ownership before simulating the remote lookup.
func (h *htmlSink) Open(_ context.Context, owner, p, id string) (io.ReadSeekCloser, error) {
	if owner != "writer" || p != pid || id != eid {
		return nil, errors.New("unexpected target")
	}
	if h.err != nil {
		return nil, h.err
	}
	if h.data == nil {
		return nil, w.Fail("not_found", "missing")
	}
	return reader{bytes.NewReader(h.data)}, nil
}

// Save records only writes made after a definitive object miss.
func (h *htmlSink) Save(_ context.Context, owner, p, id string, data []byte) error {
	h.calls++
	if owner != "writer" || p != pid || id != eid {
		return errors.New("invalid target")
	}
	h.data = bytes.Clone(data)
	return nil
}

// setup creates isolated input directories and one owned job with a matching digest.
func setup(t *testing.T) (*fixture, *htmlSink, Options) {
	t.Helper()
	input := Options{MediaDir: t.TempDir(), ExportDir: t.TempDir(), Project: pid}
	j := d.Job{ID: jid, ProjectID: pid, Owner: "writer", Kind: d.Image, Status: d.Succeeded, Result: json.RawMessage(fmt.Sprintf(`{"sha256":"%x"}`, sha256.Sum256(png)))}
	return &fixture{job: j}, &htmlSink{}, input
}

// put writes an isolated legacy artifact fixture.
func put(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

// TestPreviewApplyReplay checks local immutability and ensures dry runs never access a remote adapter.
func TestPreviewApplyReplay(t *testing.T) {
	f, h, o := setup(t)
	file := filepath.Join(o.MediaDir, jid+".png")
	export := filepath.Join(o.ExportDir, pid, eid+".html")
	put(t, file, png)
	put(t, export, []byte("<!doctype html><html>test</html>"))
	put(t, filepath.Join(o.ExportDir, eid, jid+".html"), []byte("wrong owner"))
	put(t, filepath.Join(o.ExportDir, pid, "draft.html"), []byte("draft"))
	summary, err := New(f, nil, nil).Run(t.Context(), o, nil)
	if err != nil || summary != (Summary{Ready: 2}) || f.key != "" {
		t.Fatal(summary, err)
	}
	o.Apply = true
	svc := New(f, f, h)
	summary, err = svc.Run(t.Context(), o, nil)
	if err != nil || summary != (Summary{Apply: true, Migrated: 2}) || f.key != "published" || h.calls != 1 || f.saved != 1 {
		t.Fatal(summary, err)
	}
	summary, err = svc.Run(t.Context(), o, nil)
	if err != nil || summary != (Summary{Apply: true, Skipped: 2}) || h.calls != 1 || f.saved != 1 {
		t.Fatal(summary, err)
	}
	for _, path := range []string{file, export} {
		if _, err = os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
	put(t, export, []byte("<html>different</html>"))
	summary, err = svc.Run(t.Context(), o, nil)
	if err != nil || summary.Failed != 1 || h.calls != 1 {
		t.Fatal(summary, err)
	}
	h.err = errors.New("temporary failure")
	summary, err = svc.Run(t.Context(), o, nil)
	if err != nil || summary.Failed != 1 || h.calls != 1 {
		t.Fatal(summary, err)
	}
}

// TestMediaIntegrity rejects missing, tampered and invalid objects before publication.
func TestMediaIntegrity(t *testing.T) {
	for _, tc := range []struct {
		result string
		data   []byte
		reason string
	}{
		{`{}`, nil, "source_missing"},
		{`{"sha256":""}`, png, "sha256_mismatch"},
		{`{"sha256":null}`, png, "sha256_mismatch"},
		{`{"sha256":"bad"}`, png, "sha256_mismatch"},
		{`{}`, []byte("invalid"), "invalid_media_header"},
		{`{"objectKey":"published"}`, nil, "already_migrated"},
		{`{"fileUrl":"https://cdn.example.org/image.png?signature=private"}`, nil, "external_url"},
		{`{"fileUrl":"http://cdn.example.org/image.png"}`, png, "external_url"},
		{`{"fileUrl":"/api/v1/projects/p/generation-runs/j/file"}`, nil, "source_missing"},
	} {
		f, h, o := setup(t)
		o.Apply = true
		f.job.Result = json.RawMessage(tc.result)
		if tc.data != nil {
			put(t, filepath.Join(o.MediaDir, jid+".png"), tc.data)
		}
		var last Event
		_, err := New(f, f, h).Run(t.Context(), o, func(e Event) { last = e })
		if err != nil || last.Reason != tc.reason || f.saved != 0 || f.key != "" {
			t.Fatal(last, err)
		}
	}
}

// TestVideoRecovery ensures failed verification and stale snapshots cannot publish a media key.
func TestVideoRecovery(t *testing.T) {
	f, h, o := setup(t)
	f.job.Kind = d.Video
	f.job.Result = json.RawMessage(`{}`)
	put(t, filepath.Join(o.MediaDir, jid+".mp4"), []byte("\x00\x00\x00\x0cftypisom"))
	o.Apply = true
	svc := New(f, f, h)
	f.uploadErr = errors.New("private transport details")
	var event Event
	summary, err := svc.Run(t.Context(), o, func(e Event) { event = e })
	if err != nil || summary.Failed != 1 || f.key != "" || strings.Contains(event.Reason, "private") {
		t.Fatal(summary, err)
	}
	f.uploadErr = nil
	f.conflict = true
	summary, err = svc.Run(t.Context(), o, nil)
	if err != nil || summary.Failed != 1 || f.key != "" {
		t.Fatal(summary, err)
	}
	f.conflict = false
	summary, err = svc.Run(t.Context(), o, nil)
	if err != nil || summary.Migrated != 1 || f.key == "" {
		t.Fatal(summary, err)
	}
}

// TestRejectUnexpectedScope blocks unknown projects and inconsistent database rows.
func TestRejectUnexpectedScope(t *testing.T) {
	f, h, o := setup(t)
	o.Apply = true
	svc := New(f, f, h)
	for _, project := range []string{eid, "../bad"} {
		o.Project = project
		if _, err := svc.Run(t.Context(), o, nil); err == nil {
			t.Fatal("accepted invalid project")
		}
	}
	o.Project = pid
	f.job.Owner = "other"
	if _, err := svc.Run(t.Context(), o, nil); err == nil || f.saved != 0 {
		t.Fatal("unexpected ownership accepted")
	}
}
