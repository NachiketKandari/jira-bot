// Package auth injects the configured Jira session cookie into requests.
//
// The captured Jira traffic authenticates with the browser Cookie header only;
// no Authorization bearer token or refresh endpoint is used.
package auth

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"jira-automation/internal/config"
)

// ErrNotConfigured is returned when jira.auth.cookie is empty.
var ErrNotConfigured = errors.New("jira credentials not configured")

// Provider injects the configured Cookie header into outgoing requests. It
// never logs or includes the cookie value in errors.
type Provider struct {
	cookie string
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
