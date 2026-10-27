package store

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sync"

	"server-greate/internal/domain"
)

var safeID = regexp.MustCompile(`^[a-f0-9]{32}$`)

// FileStore is a single-process append-only task journal. A torn final line is
// ignored on recovery; completed writes are synced before returning.
type FileStore struct {
	dir string
	mu  sync.Mutex
}

func NewFileStore(dir string) (*FileStore, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return &FileStore{dir: dir}, nil
}

func (s *FileStore) Save(t domain.Task) error {
	if !safeID.MatchString(t.ID) {
		return errors.New("invalid task ID")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := os.OpenFile(filepath.Join(s.dir, t.ID+".jsonl"), os.O_CREATE|os.O_APPEND|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if info.Size() > 0 {
		previous := make([]byte, 1)
		if _, err := f.ReadAt(previous, info.Size()-1); err != nil {
			return err
		}
		if previous[0] != '\n' {
			if _, err := f.Write([]byte{'\n'}); err != nil {
				return err
			}
		}
	}
	b, err := json.Marshal(t)
	if err != nil {
		return err
	}
	if _, err = f.Write(append(b, '\n')); err != nil {
		return err
	}
	return f.Sync()
}

func (s *FileStore) Load(id string) (domain.Task, error) {
	var t domain.Task
	if !safeID.MatchString(id) {
		return t, errors.New("invalid task ID")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := os.Open(filepath.Join(s.dir, id+".jsonl"))
	if err != nil {
		return t, err
	}
	defer f.Close()
	r := bufio.NewReader(f)
	found := false
	for {
		line, e := r.ReadBytes('\n')
		if e == nil {
			var next domain.Task
			if json.Unmarshal(line, &next) == nil && next.ID == id {
				t, found = next, true
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return t, e
		}
	}
	if !found {
		return t, fmt.Errorf("task %s has no valid snapshot", id)
	}
	return t, nil
}

func (s *FileStore) List() ([]domain.Task, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}
	tasks := make([]domain.Task, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".jsonl" {
			continue
		}
		id := entry.Name()[:len(entry.Name())-len(".jsonl")]
		if !safeID.MatchString(id) {
			continue
		}
		t, err := s.Load(id)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	return tasks, nil
}
