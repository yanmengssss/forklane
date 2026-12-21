package media

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"

	storage "server-greate/internal/service/media"
)

type objectReader struct {
	ctx                    context.Context
	client                 *http.Client
	endpoint               string
	body                   io.ReadCloser
	size, offset, position int64
	closed                 bool
}

type bufferedObject struct{ *bytes.Reader }

// Close releases the memory-only reader for an upstream response with no declared length.
func (bufferedObject) Close() error { return nil }

// open resolves a registered key per request so signed URLs never reach the database.
func (s *objects) open(ctx context.Context, key string) (io.ReadSeekCloser, error) {
	path, err := s.files.GetPath(ctx, key)
	if err != nil {
		return nil, err
	}
	if path.Key != "" && path.Key != key {
		return nil, storage.ErrUnavailable
	}
	r := &objectReader{ctx: ctx, client: s.client, endpoint: path.Path}
	resp, err := r.get(0)
	if err != nil {
		return nil, err
	}
	if resp.ContentLength < 0 {
		defer resp.Body.Close()
		const limit = 384 << 20
		data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		if err != nil || len(data) > limit || len(data) == 0 {
			return nil, storage.ErrUnavailable
		}
		return bufferedObject{bytes.NewReader(data)}, nil
	}
	r.size = resp.ContentLength
	r.body = resp.Body
	return r, nil
}

// get starts an identity-encoded stream and validates any resumed range before serving it.
func (r *objectReader) get(offset int64) (*http.Response, error) {
	req, err := objectRequest(r.ctx, http.MethodGet, r.endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept-Encoding", "identity")
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, storage.ErrUnavailable
	}
	if resp.StatusCode == http.StatusNotFound {
		resp.Body.Close()
		return nil, storage.ErrObjectMissing
	}
	if resp.StatusCode == http.StatusOK && (r.size == 0 || r.size == resp.ContentLength) {
		if offset > 0 {
			if _, err := io.CopyN(io.Discard, resp.Body, offset); err != nil {
				resp.Body.Close()
				return nil, storage.ErrUnavailable
			}
		}
		return resp, nil
	}
	if offset > 0 && resp.StatusCode == http.StatusPartialContent &&
		resp.Header.Get("Content-Range") == fmt.Sprintf("bytes %d-%d/%d", offset, r.size-1, r.size) {
		return resp, nil
	}
	resp.Body.Close()
	return nil, storage.ErrUnavailable
}

// Seek handles ServeContent length checks without making unnecessary network requests.
func (r *objectReader) Seek(offset int64, whence int) (int64, error) {
	if r.closed {
		return 0, io.ErrClosedPipe
	}
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += r.offset
	case io.SeekEnd:
		offset += r.size
	default:
		return 0, storage.ErrInvalid
	}
	if offset < 0 {
		return 0, storage.ErrInvalid
	}
	r.offset = offset
	return offset, nil
}

// Read lazily reopens the remote stream when a player seeks to another frame.
func (r *objectReader) Read(p []byte) (int, error) {
	if r.closed {
		return 0, io.ErrClosedPipe
	}
	if r.offset >= r.size {
		return 0, io.EOF
	}
	if r.position != r.offset {
		r.body.Close()
		resp, err := r.get(r.offset)
		if err != nil {
			return 0, err
		}
		r.body = resp.Body
		r.position = r.offset
	}
	n, err := r.body.Read(p)
	r.position += int64(n)
	r.offset += int64(n)
	if err == io.EOF && r.offset < r.size {
		err = io.ErrUnexpectedEOF
	}
	return n, err
}

// Close terminates the active OSS download, including partially consumed video streams.
func (r *objectReader) Close() error {
	if r.closed {
		return nil
	}
	r.closed = true
	return r.body.Close()
}
