// Package auth manages Jira request credentials and their expiry metadata.
package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"jira-automation/internal/atomicfile"
	"jira-automation/internal/clock"
	"jira-automation/internal/config"
)

var (
	// ErrExpired is returned when the active credential is past its usable lifetime.
	ErrExpired = errors.New("jira credentials expired")
	// ErrNotConfigured is returned when the selected auth mode has no credentials.
	ErrNotConfigured = errors.New("jira credentials not configured")
)

// State is the on-disk representation of persisted auth metadata.
type State struct {
	Cookie       string `json:"cookie,omitempty"`
	Token        string `json:"token,omitempty"`
	RefreshToken string `json:"refresh_token,omitempty"`
	IssuedAt     string `json:"issued_at,omitempty"`
	ExpiresAt    string `json:"expires_at,omitempty"`
}

// Provider injects configured credentials into outgoing requests and enforces
// token lifetime rules. It never logs or includes secret values in errors.
type Provider struct {
	clk          clock.Clock
	cookie       string
	token        string
	refreshToken string
	issuedAt     time.Time
	expiresAt    time.Time
	cookieMode   string
	ttlDays      int
	expirySkew   time.Duration
	storePath    string
}

// New builds a Provider from configuration, loading persisted state from
// cfg.TokenStorePath when present. Non-empty config values override state.
func New(cfg config.Auth, clk clock.Clock) (*Provider, error) {
	if clk == nil {
		clk = clock.RealClock{}
	}
	if cfg.TokenTTLDays != 30 && cfg.TokenTTLDays != 90 {
		return nil, fmt.Errorf("auth: token_ttl_days must be 30 or 90, got %d", cfg.TokenTTLDays)
	}
	mode := cfg.CookieMode
	if mode == "" {
		mode = "auto"
	}
	if mode != "auto" && mode != "cookie" && mode != "token" {
		return nil, fmt.Errorf("auth: cookie_mode must be auto, cookie or token, got %q", mode)
	}

	p := &Provider{
		clk:        clk,
		cookieMode: mode,
		ttlDays:    cfg.TokenTTLDays,
		expirySkew: cfg.ExpirySkew.Duration(),
		storePath:  cfg.TokenStorePath,
	}

	var loaded State
	existed := false
	if p.storePath != "" {
		raw, err := os.ReadFile(p.storePath)
		switch {
		case err == nil:
			existed = true
			if err := json.Unmarshal(raw, &loaded); err != nil {
				return nil, fmt.Errorf("auth: parse token store %s: %w", p.storePath, err)
			}
		case errors.Is(err, os.ErrNotExist):
			// First run; bootstrap below.
		default:
			return nil, fmt.Errorf("auth: read token store %s: %w", p.storePath, err)
		}
	}

	p.cookie = loaded.Cookie
	p.token = loaded.Token
	p.refreshToken = loaded.RefreshToken
	if loaded.IssuedAt != "" {
		t, err := time.Parse(time.RFC3339, loaded.IssuedAt)
		if err != nil {
			return nil, fmt.Errorf("auth: parse issued_at in token store %s: %w", p.storePath, err)
		}
		p.issuedAt = t
	}
	if loaded.ExpiresAt != "" {
		t, err := time.Parse(time.RFC3339, loaded.ExpiresAt)
		if err != nil {
			return nil, fmt.Errorf("auth: parse expires_at in token store %s: %w", p.storePath, err)
		}
		p.expiresAt = t
	}

	prevCookie, prevToken := p.cookie, p.token
	if cfg.Cookie != "" {
		p.cookie = cfg.Cookie
	}
	if cfg.Token != "" {
		p.token = cfg.Token
	}
	if cfg.RefreshToken != "" {
		p.refreshToken = cfg.RefreshToken
	}
	credentialsChanged := p.cookie != prevCookie || p.token != prevToken
	if credentialsChanged && cfg.TokenIssuedAt == "" && (p.cookie != "" || p.token != "") {
		// Fresh credentials get a fresh lifetime.
		p.issuedAt = time.Time{}
		p.expiresAt = time.Time{}
	}

	if cfg.TokenIssuedAt != "" {
		issued, err := time.Parse(time.RFC3339, cfg.TokenIssuedAt)
		if err != nil {
			return nil, fmt.Errorf("auth: invalid token_issued_at %q: %w", cfg.TokenIssuedAt, err)
		}
		p.issuedAt = issued
		p.expiresAt = issued.Add(days(p.ttlDays))
	}

	if p.expiresAt.IsZero() && (p.cookie != "" || p.token != "") {
		if p.issuedAt.IsZero() {
			p.issuedAt = p.clk.Now()
		}
		p.expiresAt = p.issuedAt.Add(days(p.ttlDays))
	}

	next := p.snapshot()
	if p.storePath != "" && shouldSave(existed, loaded, next) {
		if err := p.save(next); err != nil {
			return nil, err
		}
	}
	return p, nil
}

func days(n int) time.Duration { return time.Duration(n) * 24 * time.Hour }

func shouldSave(existed bool, loaded, next State) bool {
	if next != loaded {
		return true
	}
	return !existed && next != (State{})
}

func (p *Provider) snapshot() State {
	s := State{
		Cookie:       p.cookie,
		Token:        p.token,
		RefreshToken: p.refreshToken,
	}
	if !p.issuedAt.IsZero() {
		s.IssuedAt = p.issuedAt.Format(time.RFC3339Nano)
	}
	if !p.expiresAt.IsZero() {
		s.ExpiresAt = p.expiresAt.Format(time.RFC3339Nano)
	}
	return s
}

func (p *Provider) save(s State) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("auth: encode token store: %w", err)
	}
	data = append(data, '\n')
	if err := atomicfile.Write(p.storePath, data, 0o600); err != nil {
		return fmt.Errorf("auth: save token store %s: %w", p.storePath, err)
	}
	return nil
}

// Apply injects the configured Cookie or Authorization header into req.
func (p *Provider) Apply(req *http.Request) error {
	if req == nil {
		return errors.New("auth: apply to nil request")
	}
	now := p.clk.Now()
	switch p.cookieMode {
	case "cookie":
		if p.cookie == "" {
			return fmt.Errorf("%w: cookie_mode is cookie but jira.auth.cookie is empty; set jira.auth.cookie in config.yaml", ErrNotConfigured)
		}
		if p.Expired(now) {
			return p.expiredError("jira.auth.cookie")
		}
		req.Header.Set("Cookie", p.cookie)
		return nil
	case "token":
		if p.token == "" {
			return fmt.Errorf("%w: cookie_mode is token but jira.auth.token is empty; set jira.auth.token in config.yaml", ErrNotConfigured)
		}
		if p.Expired(now) {
			return p.expiredError("jira.auth.token")
		}
		req.Header.Set("Authorization", "Bearer "+p.token)
		return nil
	default: // auto
		if p.cookie != "" {
			if p.Expired(now) {
				return p.expiredError("jira.auth.cookie")
			}
			req.Header.Set("Cookie", p.cookie)
			return nil
		}
		if p.token != "" {
			if p.Expired(now) {
				return p.expiredError("jira.auth.token")
			}
			req.Header.Set("Authorization", "Bearer "+p.token)
			return nil
		}
		return fmt.Errorf("%w: set jira.auth.cookie or jira.auth.token in config.yaml", ErrNotConfigured)
	}
}

func (p *Provider) expiredError(field string) error {
	return fmt.Errorf("%w: update credentials in config.yaml (%s expired at %s)",
		ErrExpired, field, p.expiresAt.Format(time.RFC3339))
}

// Expired reports whether now is at or past expires_at minus expiry_skew.
func (p *Provider) Expired(now time.Time) bool {
	if p.expiresAt.IsZero() {
		return false
	}
	return !now.Before(p.expiresAt.Add(-p.expirySkew))
}

// HasCredentials reports whether the configured auth mode has usable material.
func (p *Provider) HasCredentials() bool {
	switch p.cookieMode {
	case "cookie":
		return p.cookie != ""
	case "token":
		return p.token != ""
	default:
		return p.cookie != "" || p.token != ""
	}
}
