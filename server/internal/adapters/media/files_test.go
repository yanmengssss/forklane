package media

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	d "server-greate/internal/domain/runtime"
	"server-greate/internal/domain/workspace"
	storage "server-greate/internal/service/media"
	"server-greate/internal/testoss"
)

// TestOwnedVideoRanges verifies replay, stale worker isolation, and seeking without a shared volume.
func TestOwnedVideoRanges(t *testing.T) {
	ctx := t.Context()
	store := testoss.New(t)
	files, err := NewFiles(store.Client(), "bucket")
	if err != nil {
		t.Fatal(err)
	}
	job := d.Job{ID: workspace.ID(), ProjectID: workspace.ID(), Owner: "owner", Kind: d.Video, Status: d.Succeeded}
	data := bytes.Repeat([]byte("aabbccdd"), 1024)
	key, err := files.Save(ctx, job, data)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := files.Save(ctx, job, data); err != nil || key != again {
		t.Fatalf("duplicate upload: %v", err)
	}
	if other, err := files.Save(ctx, job, []byte("stale attempt")); err != nil || key == other {
		t.Fatalf("stale writer: %v", err)
	}
	job.Result, _ = json.Marshal(map[string]string{"objectKey": key})
	file, mime, err := files.Open(ctx, job)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	req := httptest.NewRequest(http.MethodGet, "/video", nil)
	req.Header.Set("Range", "bytes=7-55")
	rec := httptest.NewRecorder()
	rec.Header().Set("Content-Type", mime)
	http.ServeContent(rec, req, "video.mp4", time.Time{}, file)
	if rec.Code != 206 || !bytes.Equal(rec.Body.Bytes(), data[7:56]) {
		t.Fatalf("bad range %d", rec.Code)
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	if all, err := io.ReadAll(file); err != nil || !bytes.Equal(all, data) {
		t.Fatal("rewind failed")
	}
	job.Owner = "other"
	if _, _, err = files.Open(ctx, job); err == nil {
		t.Fatal("wrong owner accepted")
	}
	job.Owner = "owner"
	job.ProjectID = workspace.ID()
	if _, _, err = files.Open(ctx, job); err == nil {
		t.Fatal("wrong project accepted")
	}
	job.Result = json.RawMessage(`{"fileUrl":"/api/file"}`)
	if _, _, err = files.Open(ctx, job); !errors.Is(err, storage.ErrNotMigrated) {
		t.Fatalf("legacy disk object: %v", err)
	}
}

// TestAudioAndImageFailure ensures unregistered or corrupt objects are never advertised.
func TestAudioAndImageFailure(t *testing.T) {
	ctx := t.Context()
	if _, err := NewFiles(nil, ""); err == nil {
		t.Fatal("missing OSS configured")
	}
	store := testoss.New(t)
	store.Corrupt = true
	files, err := NewFiles(store.Client(), "bucket")
	if err != nil {
		t.Fatal(err)
	}
	if err = files.SaveAudio(ctx, "owner", "audio/wav", []byte("hello")); !errors.Is(err, storage.ErrIntegrity) {
		t.Fatalf("corrupt audio: %v", err)
	}
	images := storage.New(store.Client(), "bucket", files)
	key := "forklane/owner/images/" + strings.Repeat("a", 32) + ".png"
	if _, _, err = images.Open(ctx, "owner", key); !errors.Is(err, storage.ErrObjectMissing) {
		t.Fatalf("missing image: %v", err)
	}
	if _, _, err = images.Open(ctx, "other", key); !errors.Is(err, storage.ErrInvalid) {
		t.Fatalf("foreign image: %v", err)
	}
}
