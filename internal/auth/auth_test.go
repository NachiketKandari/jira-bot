package auth

import (
	"errors"
	"net/http"
	"testing"

	"jira-automation/internal/config"
)

func TestCookieApplyVerbatim(t *testing.T) {
	cookie := "JSESSIONID=abc; atlassian.xsrf.token=xyz; Altejira=token"
	p, err := New(config.Auth{Cookie: cookie})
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
	if got := req.Header.Get("Cookie"); got != cookie {
		t.Fatalf("Cookie = %q, want %q", got, cookie)
	}
	if got := req.Header.Get("Authorization"); got != "" {
		t.Fatalf("Authorization = %q, want empty", got)
	}
}

func TestMissingCookie(t *testing.T) {
	p, err := New(config.Auth{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if p.HasCredentials() {
		t.Fatal("HasCredentials = true, want false")
	}
	req, _ := http.NewRequest(http.MethodGet, "https://example.invalid/", nil)
	if err := p.Apply(req); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("Apply error = %v, want ErrNotConfigured", err)
	}
	if req.Header.Get("Cookie") != "" {
		t.Fatalf("Cookie = %q, want empty", req.Header.Get("Cookie"))
	}
}

func TestApplyNilRequest(t *testing.T) {
	p, err := New(config.Auth{Cookie: "c=1"})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Apply(nil); err == nil {
		t.Fatal("expected error for nil request")
	}
}
