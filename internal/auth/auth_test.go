package auth

import (
	"encoding/base64"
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

func TestTokenProvider(t *testing.T) {
	bearer, err := NewToken("", "secret-token")
	if err != nil {
		t.Fatalf("NewToken bearer: %v", err)
	}
	if !bearer.HasCredentials() {
		t.Fatal("bearer HasCredentials = false")
	}
	req, _ := http.NewRequest(http.MethodPost, "https://example.invalid/", nil)
	if err := bearer.Apply(req); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if got := req.Header.Get("Authorization"); got != "Bearer secret-token" {
		t.Fatalf("Authorization = %q", got)
	}
	if got := req.Header.Get("Cookie"); got != "" {
		t.Fatalf("Cookie = %q, want empty", got)
	}

	basic, err := NewToken("user@example.invalid", "cloud-token")
	if err != nil {
		t.Fatalf("NewToken basic: %v", err)
	}
	req, _ = http.NewRequest(http.MethodPost, "https://example.invalid/", nil)
	if err := basic.Apply(req); err != nil {
		t.Fatalf("Apply basic: %v", err)
	}
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("user@example.invalid:cloud-token"))
	if got := req.Header.Get("Authorization"); got != want {
		t.Fatalf("Authorization = %q, want %q", got, want)
	}

	if _, err := NewToken("", "  "); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("empty token error = %v, want ErrNotConfigured", err)
	}
	var nilToken *TokenProvider
	if err := nilToken.Apply(req); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("nil token Apply error = %v", err)
	}
	if err := nilToken.Apply(nil); err == nil {
		t.Fatal("nil request accepted")
	}
	if err := (&TokenProvider{}).Apply(req); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("empty provider error = %v", err)
	}
}
