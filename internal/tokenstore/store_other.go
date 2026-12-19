//go:build !windows

package tokenstore

import (
	"errors"
	"os"
	"path/filepath"

	"jira-automation/internal/atomicfile"
)

func defaultStoreDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(base) {
		return "", errors.New("tokenstore: user config directory is not absolute")
	}
	return filepath.Join(base, "jiralog"), nil
}

func (s *Store) path() (string, error) {
	if err := s.validate(); err != nil {
		return "", err
	}
	dir, err := validateDir(s.Dir)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "token"), nil
}

// Save writes token atomically with mode 0600.
func (s *Store) Save(token string) error {
	token, err := cleanToken(token)
	if err != nil {
		return err
	}
	path, err := s.path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return atomicfile.Write(path, []byte(token+"\n"), 0o600)
}

// Load returns the saved token or ErrNotFound.
func (s *Store) Load() (string, error) {
	path, err := s.path()
	if err != nil {
		return "", err
	}
	return readPlainFile(path)
}

// Delete removes the saved token, ignoring a missing file.
func (s *Store) Delete() error {
	path, err := s.path()
	if err != nil {
		return err
	}
	return removeIfExists(path)
}

// Default returns the per-user store, honoring XDG_CONFIG_HOME on Unix.
func Default() (*Store, error) {
	dir, err := defaultStoreDir()
	if err != nil {
		return nil, err
	}
	return New(dir), nil
}
