package media

import (
	"context"
	"errors"
	"io"
	"net/url"
	"regexp"
	"strings"

	d "server-greate/internal/domain/workspace"
)

var ErrObjectMissing = errors.New("OSS object not found")
var ErrNotMigrated = errors.New("media has no OSS key")
var ErrIntegrity = errors.New("OSS content verification failed")
var ErrInvalid = errors.New("invalid image key or extension")
var ErrUnavailable = errors.New("file service unavailable")
var ownerPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
var imageExtensions = map[string]bool{"jpg": true, "jpeg": true, "png": true, "gif": true, "webp": true}

type Ticket struct {
	Key       string `json:"key"`
	Token     string `json:"token"`
	UploadURL string `json:"uploadUrl"`
	ExpiresIn int    `json:"expiresIn"`
}

type Image struct {
	Key string `json:"key"`
	URL string `json:"url"`
}
type UploadCredential struct {
	Token     string `json:"token"`
	UploadURL string `json:"upload_url"`
	ExpiresIn int    `json:"expires_in"`
}
type FilePath struct {
	Key  string `json:"key"`
	Path string `json:"path"`
}
type Files interface {
	UploadToken(context.Context, string) (UploadCredential, error)
	RegisterPath(context.Context, string, string) (FilePath, error)
	GetPath(context.Context, string) (FilePath, error)
}

type ImageReader interface {
	OpenImage(context.Context, string) (io.ReadSeekCloser, string, error)
}

type Service struct {
	reader ImageReader
	files  Files
	bucket string
}

// New constructs image upload use cases backed by BaseServer.
func New(files Files, bucket string, reader ImageReader) *Service {
	return &Service{files: files, bucket: bucket, reader: reader}
}

// UploadToken scopes an OSS object key to the authenticated user.
func (s *Service) UploadToken(ctx context.Context, owner, ext string) (Ticket, error) {
	ext = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(ext), "."))
	if !imageExtensions[ext] || !ownerPattern.MatchString(owner) {
		return Ticket{}, ErrInvalid
	}
	if s.bucket == "" {
		return Ticket{}, ErrUnavailable
	}
	token, err := s.files.UploadToken(ctx, s.bucket)
	if err != nil {
		return Ticket{}, err
	}
	return Ticket{Key: "forklane/" + owner + "/images/" + d.ID() + "." + ext, Token: token.Token, UploadURL: token.UploadURL, ExpiresIn: token.ExpiresIn}, nil
}

// Register confirms the uploaded key belongs to the authenticated user.
func (s *Service) Register(ctx context.Context, owner, key string) (Image, error) {
	if !validKey(owner, key) {
		return Image{}, ErrInvalid
	}
	if _, err := s.files.RegisterPath(ctx, key, owner); err != nil {
		return Image{}, err
	}
	file, _, err := s.Open(ctx, owner, key)
	if err != nil {
		return Image{}, err
	}
	file.Close()
	return ownedImage(key), nil
}

// ownedImage keeps expiring storage credentials outside cached browser metadata.
func ownedImage(key string) Image {
	return Image{Key: key, URL: "/api/v1/images/file?key=" + url.QueryEscape(key)}
}

// Resolve returns the stable authenticated URL of a registered image.
func (s *Service) Resolve(ctx context.Context, owner, key string) (Image, error) {
	if !validKey(owner, key) {
		return Image{}, ErrInvalid
	}
	if _, err := s.files.GetPath(ctx, key); err != nil {
		return Image{}, err
	}
	return ownedImage(key), nil
}

// Open authorizes an image before opening the remote object.
func (s *Service) Open(ctx context.Context, owner, key string) (io.ReadSeekCloser, string, error) {
	if !validKey(owner, key) {
		return nil, "", ErrInvalid
	}
	return s.reader.OpenImage(ctx, key)
}

// ValidKey accepts only an owned single-segment image object key.
func validKey(owner, key string) bool {
	if !ownerPattern.MatchString(owner) {
		return false
	}
	prefix := "forklane/" + owner + "/images/"
	if !strings.HasPrefix(key, prefix) {
		return false
	}
	name := strings.TrimPrefix(key, prefix)
	if name == "" || strings.ContainsAny(name, "/\\:") || strings.Contains(name, "..") {
		return false
	}
	parts := strings.Split(name, ".")
	return len(parts) == 2 && ownerPattern.MatchString(parts[0]) && imageExtensions[parts[1]]
}
