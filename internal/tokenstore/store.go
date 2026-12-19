// Package tokenstore stores an optional Jira token outside config.yaml.
//
// Windows uses user-scoped DPAPI encryption. Other platforms use a 0600 file
// in the user config directory; callers should prefer jira.auth.cookie when
// available.
package tokenstore

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ErrNotFound is returned when no saved token exists.
var ErrNotFound = errors.New("tokenstore: no saved token")

const maxTokenFileBytes = 64 << 10

// Store reads, writes and deletes a saved token in Dir.
type Store struct {
	Dir string
}

// New returns a Store rooted at dir.
func New(dir string) *Store {
	return &Store{Dir: dir}
}

func (s *Store) validate() error {
	if s == nil || strings.TrimSpace(s.Dir) == "" {
		return errors.New("tokenstore: directory is empty")
	}
	return nil
}

func readLimited(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxTokenFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxTokenFileBytes {
		return nil, fmt.Errorf("tokenstore: %s exceeds %d bytes", path, maxTokenFileBytes)
	}
	return data, nil
}

func readPlainFile(path string) (string, error) {
	data, err := readLimited(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	token := strings.TrimSpace(string(data))
	if token == "" {
		return "", ErrNotFound
	}
	return token, nil
}

func removeIfExists(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func cleanToken(token string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", errors.New("tokenstore: token is empty")
	}
	return token, nil
}

func validateDir(dir string) (string, error) {
	if strings.TrimSpace(dir) == "" {
		return "", errors.New("tokenstore: directory is empty")
	}
	return filepath.Clean(dir), nil
}
