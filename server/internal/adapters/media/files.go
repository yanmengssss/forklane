package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	d "server-greate/internal/domain/runtime"
	storage "server-greate/internal/service/media"
)

var safeID = regexp.MustCompile(`^[a-f0-9]{32}$`)
var safeOwner = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
var digestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

type Files struct{ *objects }

// NewFiles prepares the OSS-backed media store shared by API and worker.
func NewFiles(files storage.Files, bucket string) (*Files, error) {
	store, err := newObjects(files, bucket)
	if err != nil {
		return nil, err
	}
	return &Files{store}, nil
}

// mediaName derives the allowed object namespace solely from the authorized job.
func mediaName(job d.Job) (prefix, extension, mime string, err error) {
	if !safeOwner.MatchString(job.Owner) || !safeID.MatchString(job.ProjectID) || !safeID.MatchString(job.ID) {
		return "", "", "", errors.New("invalid media identity")
	}
	prefix = "forklane/" + job.Owner + "/projects/" + job.ProjectID + "/media/" + job.ID + "/"
	switch job.Kind {
	case d.Image:
		return prefix, ".png", "image/png", nil
	case d.Video:
		return prefix, ".mp4", "video/mp4", nil
	}
	return "", "", "", errors.New("unsupported media type")
}

// Save isolates concurrent attempts by content digest and publishes only verified objects.
func (f *Files) Save(ctx context.Context, job d.Job, data []byte) (string, error) {
	prefix, ext, mime, err := mediaName(job)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(data)
	key := prefix + hex.EncodeToString(digest[:]) + ext
	if err = f.put(ctx, job.Owner, key, mime, data, digest); err != nil {
		return "", err
	}
	return key, nil
}

// Open resolves a completed job's scoped key without trusting a caller-supplied URL.
func (f *Files) Open(ctx context.Context, job d.Job) (io.ReadSeekCloser, string, error) {
	if job.Status != d.Succeeded {
		return nil, "", d.ErrNotFound
	}
	prefix, ext, mime, err := mediaName(job)
	if err != nil {
		return nil, "", err
	}
	var result struct {
		Key string `json:"objectKey"`
		URL string `json:"fileUrl"`
	}
	if json.Unmarshal(job.Result, &result) == nil && result.Key == "" {
		// Resolve pre-migration CDN records only by their registered key, never by fetching the recorded host.
		legacy, parseErr := url.Parse(result.URL)
		if parseErr == nil && (legacy.Scheme == "https" || legacy.Scheme == "http") && legacy.Hostname() != "" {
			parts := strings.Split(strings.TrimPrefix(legacy.Path, "/"), "/")
			if len(parts) == 4 && parts[0] == "forklane" && safeOwner.MatchString(parts[1]) && parts[2] == job.Kind+"s" && parts[3] == job.ID+ext {
				file, openErr := f.open(ctx, strings.Join(parts, "/"))
				return file, mime, openErr
			}
		}
	}
	if result.Key == "" {
		return nil, "", storage.ErrNotMigrated
	}
	digest := strings.TrimSuffix(strings.TrimPrefix(result.Key, prefix), ext)
	if !digestPattern.MatchString(digest) || result.Key != prefix+digest+ext {
		return nil, "", errors.New("invalid OSS media reference")
	}
	file, err := f.open(ctx, result.Key)
	return file, mime, err
}

// SaveAudio publishes synthesized preview clips in a user-specific content namespace.
func (f *Files) SaveAudio(ctx context.Context, owner, mime string, data []byte) error {
	ext := map[string]string{"audio/mpeg": ".mp3", "audio/wav": ".wav", "audio/mp4": ".m4a"}[mime]
	if !safeOwner.MatchString(owner) || ext == "" {
		return storage.ErrInvalid
	}
	digest := sha256.Sum256(data)
	key := "forklane/" + owner + "/audio/" + hex.EncodeToString(digest[:]) + ext
	return f.put(ctx, owner, key, mime, data, digest)
}

// OpenImage checks the image type and size before serving a browser-uploaded object.
func (f *Files) OpenImage(ctx context.Context, key string) (io.ReadSeekCloser, string, error) {
	file, err := f.open(ctx, key)
	if err != nil {
		return nil, "", err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, (10<<20)+1))
	if err != nil {
		return nil, "", storage.ErrUnavailable
	}
	mime := http.DetectContentType(data)
	if len(data) > 10<<20 || (mime != "image/png" && mime != "image/jpeg" && mime != "image/gif" && mime != "image/webp") {
		return nil, "", storage.ErrInvalid
	}
	return bufferedObject{bytes.NewReader(data)}, mime, nil
}

// ReadAudio verifies the owner's object and its digest before playback or decoding.
func (f *Files) ReadAudio(ctx context.Context, owner, asset string) ([]byte, string, error) {
	if !safeOwner.MatchString(owner) || !d.ValidAudioAsset(asset) {
		return nil, "", storage.ErrInvalid
	}
	stream, err := f.open(ctx, "forklane/"+owner+"/audio/"+asset)
	if err != nil {
		return nil, "", err
	}
	defer stream.Close()
	data, err := io.ReadAll(io.LimitReader(stream, d.MaxAudioBytes+1))
	if err != nil || len(data) > d.MaxAudioBytes {
		return nil, "", storage.ErrUnavailable
	}
	mime := "audio/mpeg"
	if strings.HasSuffix(asset, ".wav") {
		mime = "audio/wav"
	}
	if storage.ClipName(data, mime) != asset {
		return nil, "", storage.ErrIntegrity
	}
	return data, mime, nil
}
