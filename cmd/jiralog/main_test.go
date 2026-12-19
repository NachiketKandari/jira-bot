package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"jira-automation/internal/auth"
	"jira-automation/internal/config"
	"jira-automation/internal/tokenstore"
	"jira-automation/internal/worklog"
)

func writeConfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("timezone: Asia/Kolkata\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func isolateTokenStore(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("LOCALAPPDATA", dir)
}

func TestReadItem(t *testing.T) {
	got, err := readItem(nil, strings.NewReader("\xef\xbb\xbf# note\n\n2026-12-14 MRW-1 1h DEV review\r\n"))
	if err != nil {
		t.Fatalf("readItem stdin: %v", err)
	}
	if got != "2026-12-14 MRW-1 1h DEV review" {
		t.Errorf("item = %q", got)
	}
	got, err = readItem([]string{"2026-12-14", "MRW-1", "1h", "DEV", "review"}, nil)
	if err != nil || got != "2026-12-14 MRW-1 1h DEV review" {
		t.Errorf("readItem args = %q, %v", got, err)
	}
	got, err = readItem(nil, strings.NewReader("\n# note\n2026-12-14 MRW-2 30m TEST first\n2026-12-14 MRW-3 1h DEV ignored\n"))
	if err != nil || got != "2026-12-14 MRW-2 30m TEST first" {
		t.Errorf("readItem first line = %q, %v", got, err)
	}
	if _, err := readItem(nil, strings.NewReader("\n# only comment\n")); err == nil {
		t.Error("empty stdin accepted")
	}
	if _, err := readItem(nil, nil); err == nil {
		t.Error("nil stdin accepted")
	}
	if _, err := readItem(nil, strings.NewReader(strings.Repeat("x", maxStdinBytes+1))); err == nil {
		t.Error("oversized stdin accepted")
	}
}

func TestRunDryRunAndAlreadyLogged(t *testing.T) {
	isolateTokenStore(t)
	cfgPath := writeConfig(t)
	ledger := filepath.Join(t.TempDir(), "logged.txt")
	item := "2026-12-14 MRW-1 5h DEV review"
	var out bytes.Buffer
	if err := run(context.Background(), cfgPath, ledger, "", true, item, &out); err != nil {
		t.Fatalf("run dry: %v", err)
	}
	text := out.String()
	if !strings.Contains(text, "Would log 2026-12-14 MRW-1 5h DEV review (9:00 AM-1:30 PM, 2:30 PM-3:00 PM)") {
		t.Errorf("output = %q", text)
	}
	if !strings.Contains(text, `"issueKey":["MRW-1"]`) || strings.Count(text, `"worklogValues"`) != 2 {
		t.Errorf("payload output = %q", text)
	}
	if _, err := os.Stat(ledger); !os.IsNotExist(err) {
		t.Fatalf("dry run created ledger: %v", err)
	}

	entry, err := worklog.ParseLine(item)
	if err != nil {
		t.Fatal(err)
	}
	if err := worklog.AppendLedger(ledger, entry); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := run(context.Background(), cfgPath, ledger, "", true, item, &out); err != nil {
		t.Fatalf("run already logged: %v", err)
	}
	if !strings.Contains(out.String(), "Already logged: 2026-12-14 MRW-1 5h DEV") {
		t.Errorf("output = %q", out.String())
	}
}

func TestRunErrors(t *testing.T) {
	isolateTokenStore(t)
	cfgPath := writeConfig(t)
	ledger := filepath.Join(t.TempDir(), "logged.txt")

	var out bytes.Buffer
	if err := run(context.Background(), cfgPath, ledger, "", true, "bad item", &out); err == nil {
		t.Error("bad item accepted")
	}
	if err := run(context.Background(), filepath.Join(t.TempDir(), "missing.yaml"), ledger, "", true, "2026-12-14 MRW-1 1h DEV x", &out); err == nil {
		t.Error("missing config accepted")
	}

	var errOut bytes.Buffer
	err := run(context.Background(), cfgPath, ledger, "", false, "2026-12-14 MRW-1 1h DEV x", &errOut)
	if !errors.Is(err, auth.ErrNotConfigured) {
		t.Fatalf("missing cookie error = %v, want ErrNotConfigured", err)
	}
	if _, statErr := os.Stat(ledger); !os.IsNotExist(statErr) {
		t.Fatalf("failed send created ledger: %v", statErr)
	}
}

func TestResolveAuthPrefersCookieThenToken(t *testing.T) {
	dir := t.TempDir()
	store := tokenstore.New(dir)
	req, _ := http.NewRequest(http.MethodPost, "https://example.invalid/", nil)

	cookieProvider, err := resolveAuth(config.Auth{Cookie: "JSESSIONID=abc"}, "", store)
	if err != nil {
		t.Fatal(err)
	}
	req.Header = http.Header{}
	if err := cookieProvider.Apply(req); err != nil {
		t.Fatal(err)
	}
	if req.Header.Get("Cookie") != "JSESSIONID=abc" || req.Header.Get("Authorization") != "" {
		t.Fatalf("cookie precedence headers = %v", req.Header)
	}

	if err := store.Save("saved-token"); err != nil {
		t.Fatal(err)
	}
	tokenProvider, err := resolveAuth(config.Auth{}, "user@example.invalid", store)
	if err != nil {
		t.Fatal(err)
	}
	req.Header = http.Header{}
	if err := tokenProvider.Apply(req); err != nil {
		t.Fatal(err)
	}
	if req.Header.Get("Authorization") == "" || req.Header.Get("Cookie") != "" {
		t.Fatalf("token fallback headers = %v", req.Header)
	}

	emptyStore := tokenstore.New(filepath.Join(t.TempDir(), "empty"))
	emptyProvider, err := resolveAuth(config.Auth{}, "", emptyStore)
	if err != nil {
		t.Fatal(err)
	}
	req.Header = http.Header{}
	if err := emptyProvider.Apply(req); !errors.Is(err, auth.ErrNotConfigured) {
		t.Fatalf("empty auth error = %v, want ErrNotConfigured", err)
	}
}

func TestTokenHelperCommands(t *testing.T) {
	store := tokenstore.New(t.TempDir())
	var out bytes.Buffer
	if err := checkToken(store, &out); err != nil || !strings.Contains(out.String(), "No token") {
		t.Fatalf("check empty = %q, %v", out.String(), err)
	}
	out.Reset()
	if err := saveToken(store, strings.NewReader("secret-token\n"), &out); err != nil || !strings.Contains(out.String(), "saved") {
		t.Fatalf("save = %q, %v", out.String(), err)
	}
	if got, err := store.Load(); err != nil || got != "secret-token" {
		t.Fatalf("stored token = %q, %v", got, err)
	}
	out.Reset()
	if err := checkToken(store, &out); err != nil || !strings.Contains(out.String(), "can be read") {
		t.Fatalf("check saved = %q, %v", out.String(), err)
	}
	out.Reset()
	if err := forgetToken(store, &out); err != nil || !strings.Contains(out.String(), "deleted") {
		t.Fatalf("forget = %q, %v", out.String(), err)
	}
	if err := saveToken(store, strings.NewReader("\n"), &out); err == nil {
		t.Error("empty token accepted")
	}
	if err := saveToken(store, nil, &out); err == nil {
		t.Error("nil reader accepted")
	}
	if _, err := readTokenLine(strings.NewReader(strings.Repeat("x", maxStdinBytes+1))); err == nil {
		t.Error("oversized token accepted")
	}
}

func TestResolvePath(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	got := resolvePath(cfgPath, "state/logged.txt")
	if got != filepath.Join(filepath.Dir(cfgPath), "state", "logged.txt") {
		t.Errorf("resolvePath = %q", got)
	}
	if got := resolvePath(cfgPath, "/abs/logged.txt"); got != "/abs/logged.txt" {
		t.Errorf("absolute resolvePath = %q", got)
	}
	if got := resolvePath(cfgPath, ""); got != "" {
		t.Errorf("empty resolvePath = %q", got)
	}
}
