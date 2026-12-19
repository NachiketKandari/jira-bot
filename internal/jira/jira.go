// Package jira builds and executes authenticated Jira HTTP requests.
package jira

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"jira-automation/internal/auth"
)

const (
	defaultMaxResponseBytes int64 = 10 << 20
	errorSnippetBytes             = 512
	errorSnippetRunes             = 200

	acceptJSONXHR  = "application/json, text/javascript, */*; q=0.01"
	acceptAnything = "*/*"
)

var (
	// ErrUnauthorized indicates Jira rejected authentication (401/403).
	ErrUnauthorized = errors.New("jira authentication failed")
	// ErrLoginPage indicates a 2xx response was an HTML page (typically an
	// expired session redirected to SSO) rather than API data.
	ErrLoginPage = errors.New("jira returned an HTML login page instead of API data")
)

// Doer is the HTTP transport boundary; *http.Client satisfies it.
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// Options configures a Client.
type Options struct {
	BaseURL          string
	UserID           string
	Timeout          time.Duration
	UserAgent        string
	MaxResponseBytes int64
	Headers          map[string]string
	Auth             auth.Applier
	HTTP             Doer
	Now              func() time.Time
}

// Client performs bounded, authenticated GET requests against Jira.
type Client struct {
	baseURL          *url.URL
	baseErr          error
	userID           string
	timeout          time.Duration
	userAgent        string
	maxResponseBytes int64
	headers          map[string]string
	auth             auth.Applier
	http             Doer
	now              func() time.Time
}

// New creates a Client. Nil HTTP and Now fall back to http.DefaultClient and time.Now.
func New(opts Options) *Client {
	c := &Client{
		userID:           opts.UserID,
		timeout:          opts.Timeout,
		userAgent:        opts.UserAgent,
		maxResponseBytes: opts.MaxResponseBytes,
		auth:             opts.Auth,
		http:             opts.HTTP,
		now:              opts.Now,
	}
	if c.http == nil {
		// Do not follow redirects: a redirect usually means SSO and the
		// Jira cookie must not be forwarded to another host.
		c.http = &http.Client{
			Timeout: opts.Timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	if c.now == nil {
		c.now = time.Now
	}
	if c.maxResponseBytes <= 0 {
		c.maxResponseBytes = defaultMaxResponseBytes
	}
	if opts.Headers != nil {
		c.headers = make(map[string]string, len(opts.Headers))
		for k, v := range opts.Headers {
			c.headers[k] = v
		}
	}
	if opts.BaseURL == "" {
		c.baseErr = errors.New("jira: base URL is empty")
	} else {
		u, err := url.Parse(opts.BaseURL)
		if err != nil {
			c.baseErr = fmt.Errorf("jira: parse base URL: %w", err)
		} else if u.Scheme == "" || u.Host == "" {
			c.baseErr = fmt.Errorf("jira: base URL %q must be absolute http(s)", opts.BaseURL)
		} else if u.Scheme != "http" && u.Scheme != "https" {
			c.baseErr = fmt.Errorf("jira: unsupported base URL scheme %q", u.Scheme)
		} else if u.User != nil {
			c.baseErr = fmt.Errorf("jira: base URL %q must not include userinfo", opts.BaseURL)
		} else {
			c.baseURL = u
		}
	}
	return c
}

// CCBRequest describes a CCB dashboard gadget request.
type CCBRequest struct {
	Endpoint      string
	FilterID      string
	XStatType     string
	YStatType     string
	SortDirection string
	SortBy        string
	NumberToShow  int
	CacheBuster   bool
}

// BoardRequest describes a GreenHopper backlog board request.
type BoardRequest struct {
	Endpoint           string
	RapidViewID        int
	SelectedProjectKey string
	ActiveQuickFilters string
	IssueLimit         int
	CacheBuster        bool
}

// IssueRequest describes a per-issue AjaxIssueAction request.
type IssueRequest struct {
	Endpoint    string
	IssueKey    string
	CacheBuster bool
}

// FetchCCBDashboard fetches the raw JSON body for the CCB gadget dashboard.
func (c *Client) FetchCCBDashboard(ctx context.Context, req CCBRequest) ([]byte, error) {
	q := url.Values{}
	q.Set("filterId", req.FilterID)
	q.Set("xstattype", req.XStatType)
	q.Set("ystattype", req.YStatType)
	q.Set("sortDirection", req.SortDirection)
	q.Set("sortBy", req.SortBy)
	q.Set("numberToShow", strconv.Itoa(req.NumberToShow))
	c.addCacheBuster(q, req.CacheBuster)
	return c.get(ctx, req.Endpoint, q, acceptJSONXHR, nil)
}

// FetchBoard fetches the raw JSON body for the GreenHopper board/backlog view.
func (c *Client) FetchBoard(ctx context.Context, req BoardRequest) ([]byte, error) {
	q := url.Values{}
	q.Set("rapidViewId", strconv.Itoa(req.RapidViewID))
	if req.ActiveQuickFilters != "" {
		q.Set("activeQuickFilters", req.ActiveQuickFilters)
	}
	q.Set("selectedProjectKey", req.SelectedProjectKey)
	q.Set("issueLimit", strconv.Itoa(req.IssueLimit))
	c.addCacheBuster(q, req.CacheBuster)
	headers := map[string]string{
		"Content-Type":                   "application/json",
		"X-Atlassian-Greenhopper-Gadget": "false",
	}
	return c.get(ctx, req.Endpoint, q, acceptJSONXHR, headers)
}

// FetchIssue fetches the raw JSON body for the per-issue AjaxIssueAction endpoint.
func (c *Client) FetchIssue(ctx context.Context, req IssueRequest) ([]byte, error) {
	q := url.Values{}
	q.Set("issueKey", req.IssueKey)
	q.Set("decorator", "none")
	q.Set("prefetch", "false")
	q.Set("shouldUpdateCurrentProject", "true")
	q.Set("loadFields", "false")
	c.addCacheBuster(q, req.CacheBuster)
	headers := map[string]string{
		"X-Atlassian-Token": "no-check",
		"X-Sitemesh-Off":    "true",
	}
	return c.get(ctx, req.Endpoint, q, acceptAnything, headers)
}

func (c *Client) addCacheBuster(q url.Values, enabled bool) {
	if enabled {
		q.Set("_", strconv.FormatInt(c.now().UnixMilli(), 10))
	}
}

func (c *Client) get(ctx context.Context, endpoint string, query url.Values, accept string, extraHeaders map[string]string) ([]byte, error) {
	target, err := c.resolveURL(endpoint)
	if err != nil {
		return nil, err
	}
	return c.do(ctx, http.MethodGet, target, query, nil, accept, extraHeaders)
}

// PostJSON sends body as application/json to endpoint and returns the bounded
// response body. It applies the same cookie auth, headers, timeout and
// response safety checks as GET requests. Extra headers override defaults.
func (c *Client) PostJSON(ctx context.Context, endpoint string, body []byte, extraHeaders map[string]string) ([]byte, error) {
	target, err := c.resolveURL(endpoint)
	if err != nil {
		return nil, err
	}
	headers := map[string]string{
		"Accept":       "application/json",
		"Content-Type": "application/json",
	}
	for k, v := range extraHeaders {
		headers[k] = v
	}
	return c.do(ctx, http.MethodPost, target, nil, body, "", headers)
}

func (c *Client) do(ctx context.Context, method string, target *url.URL, query url.Values, body []byte, accept string, extraHeaders map[string]string) ([]byte, error) {
	q := target.Query()
	for k, vals := range query {
		if len(vals) > 0 {
			q.Set(k, vals[0])
		}
	}
	target.RawQuery = q.Encode()

	if c.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.timeout)
		defer cancel()
	}

	var bodyReader io.Reader = http.NoBody
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, target.String(), bodyReader)
	if err != nil {
		return nil, fmt.Errorf("jira: build request for %s: %w", target.Path, err)
	}
	if c.userAgent != "" {
		req.Header.Set("User-Agent", c.userAgent)
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}
	if c.userID != "" {
		req.Header.Set("x-ausername", c.userID)
	}
	if c.auth != nil {
		if err := c.auth.Apply(req); err != nil {
			return nil, fmt.Errorf("jira: %s %s: %w", method, target.Path, err)
		}
	}

	resp, err := c.http.Do(req)
	if err != nil {
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		return nil, fmt.Errorf("jira: %s %s: %w", method, target.Path, err)
	}
	if resp == nil {
		return nil, fmt.Errorf("jira: %s %s: empty response", method, target.Path)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, fmt.Errorf("%w: Jira returned HTTP %d for %s %s; credentials may have expired, update jira.auth.cookie in config.yaml",
				ErrUnauthorized, resp.StatusCode, method, target.Path)
		}
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return nil, fmt.Errorf("jira: %s %s: refusing redirect (HTTP %d); session may have expired",
				method, target.Path, resp.StatusCode)
		}
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, errorSnippetBytes))
		return nil, fmt.Errorf("jira: %s %s: unexpected status %d: %s",
			method, target.Path, resp.StatusCode, summarize(snippet))
	}

	bodyOut, err := io.ReadAll(io.LimitReader(resp.Body, c.maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("jira: read response from %s %s: %w", method, target.Path, err)
	}
	if int64(len(bodyOut)) > c.maxResponseBytes {
		return nil, fmt.Errorf("jira: response from %s %s exceeds limit of %d bytes",
			method, target.Path, c.maxResponseBytes)
	}
	if isLoginPage(resp.Header.Get("Content-Type"), bodyOut) {
		return nil, fmt.Errorf("%w: Jira returned HTML for %s %s; session may have expired, update jira.auth.cookie in config.yaml",
			ErrLoginPage, method, target.Path)
	}
	return bodyOut, nil
}

func isLoginPage(contentType string, body []byte) bool {
	ct := strings.ToLower(contentType)
	if strings.Contains(ct, "text/html") || strings.Contains(ct, "application/xhtml") {
		return true
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(body, []byte{0xef, 0xbb, 0xbf}))
	if len(trimmed) > 512 {
		trimmed = trimmed[:512]
	}
	lower := bytes.ToLower(trimmed)
	return bytes.HasPrefix(lower, []byte("<!doctype html")) || bytes.HasPrefix(lower, []byte("<html"))
}

func (c *Client) resolveURL(endpoint string) (*url.URL, error) {
	if endpoint == "" {
		return nil, errors.New("jira: endpoint is empty")
	}
	ref, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("jira: invalid endpoint %q: %w", endpoint, err)
	}
	if ref.IsAbs() {
		if ref.Scheme != "http" && ref.Scheme != "https" {
			return nil, fmt.Errorf("jira: unsupported endpoint scheme %q", ref.Scheme)
		}
		return ref, nil
	}
	if c.baseErr != nil {
		return nil, c.baseErr
	}
	if c.baseURL == nil {
		return nil, errors.New("jira: base URL not configured")
	}
	return c.baseURL.ResolveReference(ref), nil
}

func summarize(b []byte) string {
	s := strings.Map(func(r rune) rune {
		switch {
		case r == '\t' || r == '\n' || r == '\r':
			return ' '
		case unicode.IsControl(r):
			return ' '
		default:
			return r
		}
	}, string(b))
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "(empty body)"
	}
	runes := []rune(s)
	if len(runes) > errorSnippetRunes {
		return string(runes[:errorSnippetRunes]) + "..."
	}
	return s
}
