package tokenstore

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestStoreRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "jiralog")
	store := New(dir)
	if _, err := store.Load(); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Load missing = %v, want ErrNotFound", err)
	}
	if err := store.Save("  secret-token  "); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got != "secret-token" {
		t.Fatalf("token = %q", got)
	}
	if runtime.GOOS != "windows" {
		path := filepath.Join(dir, "token")
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Errorf("token mode = %o, want 600", info.Mode().Perm())
		}
	}
	if err := store.Save("replacement"); err != nil {
		t.Fatalf("Save replacement: %v", err)
	}
	if got, err := store.Load(); err != nil || got != "replacement" {
		t.Fatalf("replacement = %q, %v", got, err)
	}
	if err := store.Delete(); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := store.Load(); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Load after delete = %v, want ErrNotFound", err)
	}
	if err := store.Delete(); err != nil {
		t.Fatalf("Delete missing: %v", err)
	}
}

func TestStoreValidation(t *testing.T) {
	store := New(" ")
	if _, err := store.Load(); err == nil {
		t.Fatal("empty dir Load succeeded")
	}
	if err := store.Save("token"); err == nil {
		t.Fatal("empty dir Save succeeded")
	}
	if err := store.Delete(); err == nil {
		t.Fatal("empty dir Delete succeeded")
	}
	var nilStore *Store
	if _, err := nilStore.Load(); err == nil {
		t.Fatal("nil store Load succeeded")
	}
	valid := New(t.TempDir())
	if err := valid.Save("   "); err == nil {
		t.Fatal("empty token Save succeeded")
	}
}
