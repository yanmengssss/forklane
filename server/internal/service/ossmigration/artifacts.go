package ossmigration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"strings"

	d "server-greate/internal/domain/runtime"
	w "server-greate/internal/domain/workspace"
)

// readLocal rejects links and changed or empty files and reads only from the selected root.
func readLocal(root *os.Root, name string) ([]byte, string) {
	if root == nil {
		return nil, "missing"
	}
	info, err := root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, "missing"
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, "invalid_file"
	}
	// The upload adapter requires full byte slices even for HTML with embedded media.
	if info.Size() > 512<<20 {
		return nil, "larger_than_512_mib"
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, "open_failed"
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, "source_changed"
	}
	data := make([]byte, info.Size())
	if _, err = io.ReadFull(f, data); err != nil {
		return nil, "read_failed"
	}
	final, err := f.Stat()
	if err != nil || final.Size() != info.Size() || !final.ModTime().Equal(info.ModTime()) {
		return nil, "source_changed"
	}
	return data, ""
}

// fileFailure distinguishes absent local artifacts from invalid sources.
func fileFailure(reason string) (string, string) {
	if reason == "missing" {
		return "missing", "source_missing"
	}
	return "failed", reason
}

// migrateMedia verifies legacy integrity and only then conditionally publishes the object key.
func (s *Service) migrateMedia(ctx context.Context, root *os.Root, j d.Job, apply bool) (string, string) {
	if !idPattern.MatchString(j.ID) {
		return "failed", "invalid_id"
	}
	var result struct {
		Key     string          `json:"objectKey"`
		FileURL string          `json:"fileUrl"`
		Digest  json.RawMessage `json:"sha256"`
	}
	if json.Unmarshal(j.Result, &result) != nil || bytes.Equal(bytes.TrimSpace(j.Result), []byte("null")) {
		return "failed", "invalid_result"
	}
	if result.Key != "" {
		return "skipped", "already_migrated"
	}
	if u, err := url.Parse(strings.TrimSpace(result.FileURL)); err == nil && u.Hostname() != "" && (u.Scheme == "https" || u.Scheme == "http") {
		return "skipped", "external_url"
	}
	ext := ".png"
	if j.Kind == d.Video {
		ext = ".mp4"
	}
	data, reason := readLocal(root, j.ID+ext)
	if reason != "" {
		return fileFailure(reason)
	}
	if len(result.Digest) > 0 {
		var expected string
		hash := sha256.Sum256(data)
		if json.Unmarshal(result.Digest, &expected) != nil || !strings.EqualFold(expected, hex.EncodeToString(hash[:])) {
			return "failed", "sha256_mismatch"
		}
	}
	if j.Kind == d.Image && !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) || j.Kind == d.Video && (len(data) < 12 || string(data[4:8]) != "ftyp") {
		return "failed", "invalid_media_header"
	}
	if !apply {
		return "ready", ""
	}
	if ctx.Err() != nil {
		return "failed", "cancelled"
	}
	key, err := s.media.Save(ctx, j, data)
	if err != nil || strings.TrimSpace(key) == "" {
		return "failed", "upload_or_verification_failed"
	}
	changed, err := s.repo.AttachObjectKey(ctx, j, key)
	if err != nil {
		return "failed", "database_write_failed"
	}
	if !changed {
		return "failed", "result_changed"
	}
	return "migrated", ""
}

// migrateExport compares existing HTML with the local copy before deciding whether to write.
func (s *Service) migrateExport(ctx context.Context, root *os.Root, owner, pid, id string, apply bool) (string, string) {
	data, reason := readLocal(root, id+".html")
	if reason != "" {
		return fileFailure(reason)
	}
	header := bytes.ToLower(bytes.TrimSpace(data[:min(len(data), 512)]))
	if !bytes.HasPrefix(header, []byte("<!doctype html")) && !bytes.HasPrefix(header, []byte("<html")) {
		return "failed", "invalid_html_header"
	}
	if !apply {
		return "ready", ""
	}
	existing, err := s.exports.Open(ctx, owner, pid, id)
	if err == nil {
		defer existing.Close()
		hash := sha256.New()
		n, err := io.Copy(hash, io.LimitReader(existing, int64(len(data))+1))
		if err != nil {
			return "failed", "export_read_failed"
		}
		expected := sha256.Sum256(data)
		if n != int64(len(data)) || !bytes.Equal(hash.Sum(nil), expected[:]) {
			return "failed", "export_content_changed"
		}
		return "skipped", "already_migrated"
	}
	var notFound *w.Error
	if !errors.As(err, &notFound) || notFound.Reason != "not_found" {
		return "failed", "export_lookup_failed"
	}
	if err = s.exports.Save(ctx, owner, pid, id, data); err != nil {
		return "failed", "upload_or_verification_failed"
	}
	return "migrated", ""
}
