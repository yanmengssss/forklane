package media

import (
	"context"
	"io"
	"strings"
	"testing"
)

type fakeFiles struct {
	bucket string
	owner  string
	key    string
}

func (f *fakeFiles) UploadToken(_ context.Context, bucket string) (UploadCredential, error) {
	f.bucket = bucket
	return UploadCredential{Token: "short-lived", UploadURL: "https://upload.example", ExpiresIn: 600}, nil
}

func (f *fakeFiles) RegisterPath(_ context.Context, key, owner string) (FilePath, error) {
	f.key, f.owner = key, owner
	return FilePath{Key: key, Path: key}, nil
}

func (f *fakeFiles) GetPath(_ context.Context, key string) (FilePath, error) {
	return FilePath{Key: key, Path: "https://cdn.example/image.png"}, nil
}

// TestOwnedImageFlow verifies that uploads use the configured bucket and cannot cross user boundaries.
func TestOwnedImageFlow(t *testing.T) {
	files := &fakeFiles{}
	svc := New(files, "yanmengsss", files)
	ticket, err := svc.UploadToken(context.Background(), "user_1", "PNG")
	if err != nil || files.bucket != "yanmengsss" || ticket.Token == "" || !validKey("user_1", ticket.Key) {
		t.Fatalf("invalid upload ticket: %+v, %v", ticket, err)
	}
	if _, err := svc.Register(context.Background(), "user_2", ticket.Key); err != ErrInvalid || files.key != "" {
		t.Fatalf("cross-user registration accepted: %v", err)
	}
	image, err := svc.Register(context.Background(), "user_1", ticket.Key)
	if err != nil || files.owner != "user_1" || image.URL == "" {
		t.Fatalf("owned registration failed: %+v, %v", image, err)
	}
	if _, err := svc.Resolve(context.Background(), "user_2", ticket.Key); err != ErrInvalid {
		t.Fatalf("cross-user resolve accepted: %v", err)
	}
}

type mockImage struct{ *strings.Reader }

// Close ends an in-memory preview.
func (mockImage) Close() error { return nil }

// OpenImage models the OSS reader after a successful registration.
func (f *fakeFiles) OpenImage(_ context.Context, key string) (io.ReadSeekCloser, string, error) {
	if f.key != key {
		return nil, "", ErrObjectMissing
	}
	return mockImage{strings.NewReader("image")}, "image/png", nil
}
