package memory

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"server-greate/internal/agent"
)

// FileStore keeps a bounded, append-only memory value per trusted identity and
// environment. It is intended for a single process, like the task file store.
type FileStore struct {
	dir string
	mu  sync.Mutex
}

var _ agent.MemoryStore = (*FileStore)(nil)

func NewFileStore(dir string) (*FileStore, error) {
	if dir == "" {
		return nil, errors.New("memory directory is required")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return &FileStore{dir: dir}, nil
}

func (s *FileStore) Load(ctx context.Context, userID, environment string) (string, error) {
	path, err := s.path(userID, environment)
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer f.Close()
	r := bufio.NewReader(f)
	var latest string
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		line, readErr := r.ReadString('\n')
		if readErr == nil {
			latest = strings.TrimSuffix(line, "\n")
		}
		if errors.Is(readErr, io.EOF) {
			return latest, nil
		}
		if readErr != nil {
			return "", readErr
		}
	}
}

func (s *FileStore) Save(ctx context.Context, userID, environment, value string) error {
	path, err := s.path(userID, environment)
	if err != nil {
		return err
	}
	if len(value) > 4096 || strings.ContainsAny(value, "\r\n") {
		return errors.New("memory value must be one line of at most 4096 bytes")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if info.Size() > 0 {
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, info.Size()-1); err != nil {
			return err
		}
		if last[0] != '\n' {
			if _, err := io.WriteString(f, "\n"); err != nil {
				return err
			}
		}
	}
	if _, err := io.WriteString(f, value+"\n"); err != nil {
		return err
	}
	return f.Sync()
}

func (s *FileStore) path(userID, environment string) (string, error) {
	if strings.TrimSpace(userID) == "" || strings.TrimSpace(environment) == "" {
		return "", errors.New("memory requires trusted identity and environment")
	}
	hash := sha256.Sum256([]byte(userID + "\x00" + environment))
	return filepath.Join(s.dir, hex.EncodeToString(hash[:])+".txt"), nil
}
