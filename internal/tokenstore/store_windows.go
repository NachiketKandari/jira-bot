//go:build windows

package tokenstore

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"jira-automation/internal/atomicfile"
)

var (
	crypt32                = syscall.NewLazyDLL("crypt32.dll")
	procCryptProtectData   = crypt32.NewProc("CryptProtectData")
	procCryptUnprotectData = crypt32.NewProc("CryptUnprotectData")
)

const cryptprotectUIForbidden = 0x1

var tokenEntropy = []byte("jiralog token v1")

type dataBlob struct {
	cbData uint32
	pbData *byte
}

func newBlob(b []byte) *dataBlob {
	if len(b) == 0 {
		return &dataBlob{}
	}
	return &dataBlob{cbData: uint32(len(b)), pbData: &b[0]}
}

func (b *dataBlob) takeBytes() []byte {
	if b.pbData == nil || b.cbData == 0 {
		return nil
	}
	defer syscall.LocalFree(syscall.Handle(uintptr(unsafe.Pointer(b.pbData))))
	return append([]byte(nil), unsafe.Slice(b.pbData, b.cbData)...)
}

func protect(plain []byte) ([]byte, error) {
	plainBlob := newBlob(plain)
	entropyBlob := newBlob(tokenEntropy)
	var out dataBlob
	r, _, callErr := procCryptProtectData.Call(
		uintptr(unsafe.Pointer(plainBlob)), 0,
		uintptr(unsafe.Pointer(entropyBlob)), 0, 0,
		cryptprotectUIForbidden, uintptr(unsafe.Pointer(&out)))
	runtime.KeepAlive(plain)
	runtime.KeepAlive(tokenEntropy)
	runtime.KeepAlive(plainBlob)
	runtime.KeepAlive(entropyBlob)
	if r == 0 {
		return nil, fmt.Errorf("tokenstore: DPAPI protect failed: %w", callErr)
	}
	return out.takeBytes(), nil
}

func unprotect(enc []byte) ([]byte, error) {
	encBlob := newBlob(enc)
	entropyBlob := newBlob(tokenEntropy)
	var out dataBlob
	r, _, callErr := procCryptUnprotectData.Call(
		uintptr(unsafe.Pointer(encBlob)), 0,
		uintptr(unsafe.Pointer(entropyBlob)), 0, 0,
		cryptprotectUIForbidden, uintptr(unsafe.Pointer(&out)))
	runtime.KeepAlive(enc)
	runtime.KeepAlive(tokenEntropy)
	runtime.KeepAlive(encBlob)
	runtime.KeepAlive(entropyBlob)
	if r == 0 {
		return nil, fmt.Errorf("tokenstore: DPAPI unprotect failed: %w", callErr)
	}
	return out.takeBytes(), nil
}

func defaultStoreDir() (string, error) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" || !filepath.IsAbs(base) {
		return "", errors.New("tokenstore: LOCALAPPDATA is not set to an absolute directory")
	}
	return filepath.Join(base, "jiralog"), nil
}

func (s *Store) paths() (string, string, error) {
	if err := s.validate(); err != nil {
		return "", "", err
	}
	dir, err := validateDir(s.Dir)
	if err != nil {
		return "", "", err
	}
	return filepath.Join(dir, "token.dpapi"), filepath.Join(dir, "token.txt"), nil
}

// Save encrypts token with user-scoped DPAPI, writes it atomically, and
// removes any legacy plaintext token.txt after success.
func (s *Store) Save(token string) error {
	token, err := cleanToken(token)
	if err != nil {
		return err
	}
	path, legacyPath, err := s.paths()
	if err != nil {
		return err
	}
	enc, err := protect([]byte(token))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := atomicfile.Write(path, enc, 0o600); err != nil {
		return err
	}
	return removeIfExists(legacyPath)
}

// Load decrypts token.dpapi, falling back to legacy token.txt.
func (s *Store) Load() (string, error) {
	path, legacyPath, err := s.paths()
	if err != nil {
		return "", err
	}
	enc, err := readLimited(path)
	if err == nil {
		plain, decErr := unprotect(enc)
		if decErr != nil {
			return "", decErr
		}
		token := strings.TrimSpace(string(plain))
		if token == "" {
			return "", ErrNotFound
		}
		return token, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	return readPlainFile(legacyPath)
}

// Delete removes both the DPAPI token and any legacy token.txt.
func (s *Store) Delete() error {
	path, legacyPath, err := s.paths()
	if err != nil {
		return err
	}
	if err := removeIfExists(path); err != nil {
		return err
	}
	return removeIfExists(legacyPath)
}

// Default returns the per-user store under LOCALAPPDATA.
func Default() (*Store, error) {
	dir, err := defaultStoreDir()
	if err != nil {
		return nil, err
	}
	return New(dir), nil
}
