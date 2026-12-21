package pipeline

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"testing"

	"server-greate/internal/adapters/media"
	d "server-greate/internal/domain/runtime"
	"server-greate/internal/domain/workspace"
	"server-greate/internal/testoss"
)

// TestMediaUploadVerification exercises the actual HTTP upload, registration and read-back without a database.
func TestMediaUploadVerification(t *testing.T) {
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"verified", "registrationFailure", "corruptUpload"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			store := testoss.New(t)
			store.FailRegistration = mode == "registrationFailure"
			store.Corrupt = mode == "corruptUpload"
			files, err := media.NewFiles(store.Client(), "bucket")
			if err != nil {
				t.Fatal(err)
			}
			w, f, job := newMediaFixture(t)
			w.media.Files = files
			f.rendered = pngData.Bytes()
			job.ID, job.ProjectID = workspace.ID(), workspace.ID()
			job.Kind = d.Image
			job.Input = json.RawMessage(`{"prompt":"test"}`)
			result, _, err := w.executeMedia(ctx, job)
			f.assertClean()
			if mode != "verified" {
				if err == nil || result != nil {
					t.Fatalf("published unverified object %s", result)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			job.Status = d.Succeeded
			job.Result = result
			// A fresh adapter must be able to resolve the committed metadata without worker caches.
			reader, err := media.NewFiles(store.Client(), "bucket")
			if err != nil {
				t.Fatal(err)
			}
			object, mime, err := reader.Open(ctx, job)
			if err != nil {
				t.Fatal(err)
			}
			defer object.Close()
			data, err := io.ReadAll(object)
			if err != nil || mime != "image/png" || !bytes.Equal(data, pngData.Bytes()) {
				t.Fatalf("published image mismatch, mime=%s err=%v", mime, err)
			}
		})
	}
}
