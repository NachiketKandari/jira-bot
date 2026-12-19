// Package auth injects configured Jira credentials into requests.
//
// The captured Jira traffic authenticates with the browser Cookie header;
// cookie auth is the primary mode. An optional Authorization header fallback
// (Bearer token, or Basic email:token for Atlassian Cloud) is available via
// NewToken for endpoints that reject cookie sessions. There is no refresh flow.
package auth

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"jira-automation/internal/config"
)

// ErrNotConfigured is returned when no usable credential is configured.
var ErrNotConfigured = errors.New("jira credentials not configured")

// Applier injects authentication into an outgoing request.
type Applier interface {
	Apply(*http.Request) error
}

// Provider injects the configured Cookie header into outgoing requests. It
// never logs or includes the cookie value in errors.
type Provider struct {
	cookie string
}

// TokenProvider injects an Authorization header. It never logs or includes the
// token value in errors.
type TokenProvider struct {
	authorization string
}

// New builds a Provider from the configured Jira cookie.
func New(cfg config.Auth) (*Provider, error) {
	return &Provider{cookie: strings.TrimSpace(cfg.Cookie)}, nil
}

// Apply sets the Cookie header on req. The cookie value is sent verbatim.
func (p *Provider) Apply(req *http.Request) error {
	if req == nil {
		return errors.New("auth: apply to nil request")
	}
	if p == nil || p.cookie == "" {
		return fmt.Errorf("%w: set jira.auth.cookie in config.yaml", ErrNotConfigured)
	}
	req.Header.Set("Cookie", p.cookie)
	return nil
}

// HasCredentials reports whether a Jira cookie is configured.
func (p *Provider) HasCredentials() bool {
	return p != nil && p.cookie != ""
}

// NewToken builds an Authorization-header fallback provider. With an email it
// uses Basic base64(email:token); otherwise it uses Bearer token.
func NewToken(email, token string) (*TokenProvider, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, fmt.Errorf("%w: set jira.auth.cookie in config.yaml or run jiralog savetoken", ErrNotConfigured)
	}
	email = strings.TrimSpace(email)
	value := "Bearer " + token
	if email != "" {
		value = "Basic " + base64.StdEncoding.EncodeToString([]byte(email+":"+token))
	}
	return &TokenProvider{authorization: value}, nil
}

// Apply sets the Authorization header on req.
func (p *TokenProvider) Apply(req *http.Request) error {
	if req == nil {
		return errors.New("auth: apply to nil request")
	}
	if p == nil || p.authorization == "" {
		return fmt.Errorf("%w: set jira.auth.cookie in config.yaml or run jiralog savetoken", ErrNotConfigured)
	}
	req.Header.Set("Authorization", p.authorization)
	return nil
}

// HasCredentials reports whether a token is configured.
func (p *TokenProvider) HasCredentials() bool {
	return p != nil && p.authorization != ""
}
