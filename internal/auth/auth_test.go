package auth

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"jira-automation/internal/config"
)

type fakeClock struct{ now time.Time }

func (f *fakeClock) Now() time.Time { return f.now }

func baseCfg(store string) config.Auth {
	return config.Auth{
		TokenTTLDays:   30,
		TokenStorePath: store,
		CookieMode:     "auto",
		ExpirySkew:     config.Duration(10 * time.Minute),
	}
}

func TestNewValidation(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	cfg := baseCfg("")
	cfg.TokenTTLDays = 45
	if _, err := New(cfg, clk); err == nil {
		t.Fatal("invalid TTL succeeded")
	}
	cfg = baseCfg("")
	cfg.CookieMode = "bogus"
	if _, err := New(cfg, clk); err == nil {
		t.Fatal("invalid cookie_mode succeeded")
	}
	cfg = baseCfg("")
	cfg.Token = "t"
	cfg.TokenIssuedAt = "not-a-time"
	if _, err := New(cfg, clk); err == nil {
		t.Fatal("invalid token_issued_at succeeded")
	}
}

func TestNewMalformedStore(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "auth.json")
	if err := os.WriteFile(path, []byte("{bad json"), 0o600); err != nil {
		t.Fatal(err)
	}
	clk := &fakeClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	if _, err := New(baseCfg(path), clk); err == nil {
		t.Fatal("malformed store succeeded")
	}
	badTime := `{"cookie":"c","issued_at":"nope"}`
	if err := os.WriteFile(path, []byte(badTime), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(baseCfg(path), clk); err == nil {
		t.Fatal("bad issued_at in store succeeded")
	}
}

func TestCookieApplyAndStateFile(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	clk := &fakeClock{now: now}
	store := filepath.Join(t.TempDir(), "state", "auth-token.json")
	cfg := baseCfg(store)
	cfg.Cookie = "JSESSIONID=abc; atlassian.xsrf.token=xyz"
	cfg.RefreshToken = "refresh-secret"

	p, err := New(cfg, clk)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !p.HasCredentials() {
		t.Fatal("HasCredentials = false")
	}
	req, _ := http.NewRequest(http.MethodGet, "https://example.invalid/", nil)
	if err := p.Apply(req); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if got := req.Header.Get("Cookie"); got != cfg.Cookie {
		t.Fatalf("Cookie = %q, want %q", got, cfg.Cookie)
	}
	if got := req.Header.Get("Authorization"); got != "" {
		t.Fatalf("Authorization = %q, want empty", got)
	}
	info, err := os.Stat(store)
	if err != nil {
		t.Fatalf("Stat store: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("store mode = %o, want 600", perm)
	}
	raw, err := os.ReadFile(store)
	if err != nil {
		t.Fatal(err)
	}
	var state State
	if err := json.Unmarshal(raw, &state); err != nil {
		t.Fatalf("unmarshal state: %v", err)
	}
	if state.Cookie != cfg.Cookie || state.RefreshToken != "refresh-secret" {
		t.Fatalf("state secrets mismatch: %+v", state)
	}
	wantIssued := now.Format(time.RFC3339)
	wantExpires := now.Add(30 * 24 * time.Hour).Format(time.RFC3339)
	if state.IssuedAt != wantIssued {
		t.Fatalf("issued_at = %q, want %q", state.IssuedAt, wantIssued)
	}
	if state.ExpiresAt != wantExpires {
		t.Fatalf("expires_at = %q, want %q", state.ExpiresAt, wantExpires)
	}
}

func TestTokenApplyAndModes(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	clk := &fakeClock{now: now}

	t.Run("auto token", func(t *testing.T) {
		cfg := baseCfg("")
		cfg.Token = "tok-abc"
		p, err := New(cfg, clk)
		if err != nil {
			t.Fatal(err)
		}
		req, _ := http.NewRequest(http.MethodGet, "https://example.invalid/", nil)
		if err := p.Apply(req); err != nil {
			t.Fatal(err)
		}
		if got := req.Header.Get("Authorization"); got != "Bearer tok-abc" {
			t.Fatalf("Authorization = %q", got)
		}
		if got := req.Header.Get("Cookie"); got != "" {
			t.Fatalf("Cookie = %q, want empty", got)
		}
	})

	t.Run("auto prefers cookie", func(t *testing.T) {
		cfg := baseCfg("")
		cfg.Cookie = "c=1"
		cfg.Token = "tok-abc"
		p, err := New(cfg, clk)
		if err != nil {
			t.Fatal(err)
		}
		req, _ := http.NewRequest(http.MethodGet, "https://example.invalid/", nil)
		if err := p.Apply(req); err != nil {
			t.Fatal(err)
		}
		if req.Header.Get("Cookie") != "c=1" {
			t.Fatalf("Cookie = %q", req.Header.Get("Cookie"))
		}
		if got := req.Header.Get("Authorization"); got != "" {
			t.Fatalf("Authorization = %q, want empty", got)
		}
	})

	t.Run("cookie mode requires cookie", func(t *testing.T) {
		cfg := baseCfg("")
		cfg.CookieMode = "cookie"
		cfg.Token = "tok-abc"
		p, err := New(cfg, clk)
		if err != nil {
			t.Fatal(err)
		}
		if p.HasCredentials() {
			t.Fatal("HasCredentials = true, want false")
		}
		req, _ := http.NewRequest(http.MethodGet, "https://example.invalid/", nil)
		if err := p.Apply(req); !errors.Is(err, ErrNotConfigured) {
			t.Fatalf("Apply error = %v, want ErrNotConfigured", err)
		}
	})

	t.Run("token mode requires token", func(t *testing.T) {
		cfg := baseCfg("")
		cfg.CookieMode = "token"
		cfg.Cookie = "c=1"
		p, err := New(cfg, clk)
		if err != nil {
			t.Fatal(err)
		}
		if p.HasCredentials() {
			t.Fatal("HasCredentials = true, want false")
		}
		req, _ := http.NewRequest(http.MethodGet, "https://example.invalid/", nil)
		if err := p.Apply(req); !errors.Is(err, ErrNotConfigured) {
			t.Fatalf("Apply error = %v, want ErrNotConfigured", err)
		}
	})

	t.Run("token mode uses token", func(t *testing.T) {
		cfg := baseCfg("")
		cfg.CookieMode = "token"
		cfg.Cookie = "c=1"
		cfg.Token = "tok-abc"
		p, err := New(cfg, clk)
		if err != nil {
			t.Fatal(err)
		}
		req, _ := http.NewRequest(http.MethodGet, "https://example.invalid/", nil)
		if err := p.Apply(req); err != nil {
			t.Fatal(err)
		}
		if req.Header.Get("Authorization") != "Bearer tok-abc" {
			t.Fatalf("Authorization = %q", req.Header.Get("Authorization"))
		}
		if req.Header.Get("Cookie") != "" {
			t.Fatalf("Cookie = %q, want empty", req.Header.Get("Cookie"))
		}
	})

	t.Run("no credentials", func(t *testing.T) {
		store := filepath.Join(t.TempDir(), "auth.json")
		p, err := New(baseCfg(store), clk)
		if err != nil {
			t.Fatal(err)
		}
		if p.HasCredentials() {
			t.Fatal("HasCredentials = true, want false")
		}
		if p.Expired(now) {
			t.Fatal("Expired = true without credentials")
		}
		req, _ := http.NewRequest(http.MethodGet, "https://example.invalid/", nil)
		if err := p.Apply(req); !errors.Is(err, ErrNotConfigured) {
			t.Fatalf("Apply error = %v, want ErrNotConfigured", err)
		}
		if _, err := os.Stat(store); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("store should not be created without credentials, stat err = %v", err)
		}
	})
}

func TestExpiryBoundariesAndTTL(t *testing.T) {
	issued := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	clk := &fakeClock{now: issued}
	cfg := baseCfg("")
	cfg.Token = "super-secret-token"
	cfg.TokenIssuedAt = issued.Format(time.RFC3339)
	cfg.TokenTTLDays = 30
	cfg.ExpirySkew = config.Duration(10 * time.Minute)
	p, err := New(cfg, clk)
	if err != nil {
		t.Fatal(err)
	}
	expires := issued.Add(30 * 24 * time.Hour)
	boundary := expires.Add(-10 * time.Minute)
	if p.Expired(boundary.Add(-time.Nanosecond)) {
		t.Fatal("Expired just before boundary = true")
	}
	if !p.Expired(boundary) {
		t.Fatal("Expired at boundary = false")
	}
	if !p.Expired(expires) {
		t.Fatal("Expired at expiry = false")
	}

	clk.now = boundary.Add(-time.Second)
	req, _ := http.NewRequest(http.MethodGet, "https://example.invalid/", nil)
	if err := p.Apply(req); err != nil {
		t.Fatalf("Apply before expiry: %v", err)
	}

	clk.now = boundary
	req, _ = http.NewRequest(http.MethodGet, "https://example.invalid/", nil)
	err = p.Apply(req)
	if !errors.Is(err, ErrExpired) {
		t.Fatalf("Apply at boundary error = %v, want ErrExpired", err)
	}
	if !strings.Contains(err.Error(), "config.yaml") {
		t.Fatalf("ErrExpired message not actionable: %v", err)
	}
	if strings.Contains(err.Error(), "super-secret-token") {
		t.Fatalf("ErrExpired leaked secret: %v", err)
	}

	cfg90 := cfg
	cfg90.TokenTTLDays = 90
	p90, err := New(cfg90, clk)
	if err != nil {
		t.Fatalf("New 90: %v", err)
	}
	if p90.Expired(issued.Add(90*24*time.Hour - 11*time.Minute)) {
		t.Fatal("90-day token expired too early")
	}
	if !p90.Expired(issued.Add(90*24*time.Hour - 10*time.Minute)) {
		t.Fatal("90-day token not expired at boundary")
	}
}

func TestStoreRoundTripAndOverrides(t *testing.T) {
	dir := t.TempDir()
	store := filepath.Join(dir, "auth.json")
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	clk := &fakeClock{now: t0}

	cfg := baseCfg(store)
	cfg.Token = "old-token"
	cfg.RefreshToken = "refresh-1"
	if _, err := New(cfg, clk); err != nil {
		t.Fatalf("first New: %v", err)
	}
	raw1, err := os.ReadFile(store)
	if err != nil {
		t.Fatal(err)
	}

	// Later provider with no config credentials loads persisted token and expiry.
	clk.now = t0.Add(5 * 24 * time.Hour)
	loadCfg := baseCfg(store)
	loadCfg.CookieMode = "token"
	p, err := New(loadCfg, clk)
	if err != nil {
		t.Fatalf("load New: %v", err)
	}
	req, _ := http.NewRequest(http.MethodGet, "https://example.invalid/", nil)
	if err := p.Apply(req); err != nil {
		t.Fatalf("Apply loaded: %v", err)
	}
	if got := req.Header.Get("Authorization"); got != "Bearer old-token" {
		t.Fatalf("Authorization = %q", got)
	}
	if p.issuedAt != t0 || !p.expiresAt.Equal(t0.Add(30*24*time.Hour)) {
		t.Fatalf("loaded times = %v / %v", p.issuedAt, p.expiresAt)
	}
	raw2, err := os.ReadFile(store)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw1) != string(raw2) {
		t.Fatalf("store rewritten despite no changes:\n%s\n%s", raw1, raw2)
	}

	// New config token overrides state and starts a fresh TTL.
	override := baseCfg(store)
	override.Token = "new-token"
	clk.now = t0.Add(10 * 24 * time.Hour)
	p2, err := New(override, clk)
	if err != nil {
		t.Fatalf("override New: %v", err)
	}
	req, _ = http.NewRequest(http.MethodGet, "https://example.invalid/", nil)
	if err := p2.Apply(req); err != nil {
		t.Fatalf("Apply override: %v", err)
	}
	if got := req.Header.Get("Authorization"); got != "Bearer new-token" {
		t.Fatalf("Authorization = %q", got)
	}
	if p2.issuedAt != clk.now || !p2.expiresAt.Equal(clk.now.Add(30*24*time.Hour)) {
		t.Fatalf("override times = %v / %v", p2.issuedAt, p2.expiresAt)
	}
	var st State
	data, _ := os.ReadFile(store)
	if err := json.Unmarshal(data, &st); err != nil {
		t.Fatal(err)
	}
	if st.Token != "new-token" || st.RefreshToken != "refresh-1" {
		t.Fatalf("saved state mismatch: %+v", st)
	}
}

func TestTokenIssuedAtOverride(t *testing.T) {
	store := filepath.Join(t.TempDir(), "auth.json")
	clk := &fakeClock{now: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)}
	cfg := baseCfg(store)
	cfg.Token = "tok"
	cfg.TokenTTLDays = 90
	issued := time.Date(2026, 2, 1, 8, 30, 0, 0, time.UTC)
	cfg.TokenIssuedAt = issued.Format(time.RFC3339)
	p, err := New(cfg, clk)
	if err != nil {
		t.Fatal(err)
	}
	if !p.issuedAt.Equal(issued) {
		t.Fatalf("issuedAt = %v, want %v", p.issuedAt, issued)
	}
	if !p.expiresAt.Equal(issued.Add(90 * 24 * time.Hour)) {
		t.Fatalf("expiresAt = %v, want %v", p.expiresAt, issued.Add(90*24*time.Hour))
	}
}

func TestStoreBootstrapMissingExpiry(t *testing.T) {
	store := filepath.Join(t.TempDir(), "auth.json")
	now := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	if err := os.WriteFile(store, []byte(`{"cookie":"c=1"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := New(baseCfg(store), &fakeClock{now: now})
	if err != nil {
		t.Fatal(err)
	}
	if !p.issuedAt.Equal(now) || !p.expiresAt.Equal(now.Add(30*24*time.Hour)) {
		t.Fatalf("bootstrapped times = %v / %v", p.issuedAt, p.expiresAt)
	}
	data, _ := os.ReadFile(store)
	if !strings.Contains(string(data), `"expires_at"`) {
		t.Fatalf("store missing expires_at: %s", data)
	}
}

func TestNewSaveFailure(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := baseCfg(filepath.Join(blocker, "auth.json"))
	cfg.Token = "tok"
	p, err := New(cfg, &fakeClock{now: time.Now()})
	if err == nil || p != nil {
		t.Fatalf("New = (%v, %v), want error on save failure", p, err)
	}
}
