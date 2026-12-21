// Package testoss emulates the BaseServer registration API and an independent OSS endpoint for tests.
package testoss

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"server-greate/internal/adapters/baseserver"
	"strings"
	"sync"
	"testing"
	"time"
)

type Store struct {
	server           *httptest.Server
	mu               sync.Mutex
	data             map[string][]byte
	owners           map[string]string
	Corrupt          bool
	FailRegistration bool
}

// New creates a per-test in-memory store with no production credentials.
func New(t *testing.T) *Store {
	s := &Store{data: map[string][]byte{}, owners: map[string]string{}}
	s.server = httptest.NewServer(http.HandlerFunc(s.handle))
	t.Cleanup(s.server.Close)
	return s
}

// Client creates a new BaseServer client for a shared remote fixture.
func (s *Store) Client() *baseserver.Client { return baseserver.New(s.server.URL, "test") }

// handle checks the upload contract, registration and scoped object downloads.
func (s *Store) handle(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.HasPrefix(r.URL.Path, "/api/v1/files/") && r.Header.Get("X-App-ID") != "test" {
		w.WriteHeader(403)
		return
	}
	var payload any
	switch r.URL.Path {
	case "/api/v1/files/get-token":
		if r.URL.Query().Get("bucket") != "bucket" {
			w.WriteHeader(400)
			return
		}
		payload = map[string]string{"token": "test-ticket", "upload_url": s.server.URL + "/upload"}
	case "/upload":
		if r.ParseMultipartForm(8<<20) != nil || r.FormValue("token") != "test-ticket" {
			w.WriteHeader(400)
			return
		}
		key := r.FormValue("key")
		if s.data[key] != nil {
			w.WriteHeader(614)
			return
		}
		f, _, err := r.FormFile("file")
		if err != nil {
			w.WriteHeader(400)
			return
		}
		defer f.Close()
		s.data[key], _ = io.ReadAll(f)
		if s.Corrupt {
			s.data[key][0] ^= 1
		}
		json.NewEncoder(w).Encode(map[string]string{"key": key})
		return
	case "/api/v1/files/upload-path":
		var in struct{ Key, Path, UserID string }
		if s.FailRegistration || json.NewDecoder(r.Body).Decode(&in) != nil || in.Key != in.Path || !strings.HasPrefix(in.Key, "forklane/"+in.UserID+"/") || s.data[in.Key] == nil {
			w.WriteHeader(400)
			return
		}
		s.owners[in.Key] = in.UserID
		payload = map[string]string{"key": in.Key, "path": in.Path}
	default:
		if strings.HasPrefix(r.URL.Path, "/cdn/") {
			key := strings.TrimPrefix(r.URL.Path, "/cdn/")
			if s.data[key] == nil {
				w.WriteHeader(404)
				return
			}
			http.ServeContent(w, r, key, time.Time{}, bytes.NewReader(s.data[key]))
			return
		}
		key := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/v1/files/"), "/path")
		if s.owners[key] == "" {
			w.WriteHeader(404)
			return
		}
		payload = map[string]string{"key": key, "path": s.server.URL + "/cdn/" + key}
	}
	json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": payload})
}
