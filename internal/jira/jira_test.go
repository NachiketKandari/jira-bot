package jira

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"jira-automation/internal/auth"
	"jira-automation/internal/config"
)

type trackedBody struct {
	io.Reader
	closed bool
}

func (b *trackedBody) Close() error {
	b.closed = true
	return nil
}

type fakeDoer struct {
	calls []*http.Request
	fn    func(*http.Request) (*http.Response, error)
}

func (d *fakeDoer) Do(req *http.Request) (*http.Response, error) {
	d.calls = append(d.calls, req)
	if d.fn == nil {
		return nil, errors.New("unexpected request")
	}
	return d.fn(req)
}

func respond(req *http.Request, status int, body string) (*http.Response, *trackedBody) {
	tb := &trackedBody{Reader: strings.NewReader(body)}
	return &http.Response{
		StatusCode: status,
		Body:       tb,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Request:    req,
	}, tb
}

func newCookieAuth(t *testing.T, cookie string) *auth.Provider {
	t.Helper()
	p, err := auth.New(config.Auth{Cookie: cookie})
	if err != nil {
		t.Fatalf("auth.New: %v", err)
	}
	return p
}

func TestFetchCCBDashboard(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	cookie := "JSESSIONID=test; atlassian.xsrf.token=xsrf"
	d := &fakeDoer{}
	var tb *trackedBody
	d.fn = func(req *http.Request) (*http.Response, error) {
		var resp *http.Response
		resp, tb = respond(req, http.StatusOK, `{"ok":true}`)
		return resp, nil
	}
	c := New(Options{
		BaseURL:          "https://jira.example.invalid",
		Timeout:          time.Second,
		UserAgent:        "jira-automation/1.0",
		MaxResponseBytes: 1024,
		Headers:          map[string]string{"X-Requested-With": "XMLHttpRequest"},
		Auth:             newCookieAuth(t, cookie),
		HTTP:             d,
		Now:              func() time.Time { return now },
	})
	body, err := c.FetchCCBDashboard(context.Background(), CCBRequest{
		Endpoint:      "/rest/gadget/1.0/twodimensionalfilterstats/generate",
		FilterID:      "filter-1",
		XStatType:     "statuses",
		YStatType:     "customfield_90000",
		SortDirection: "desc",
		SortBy:        "total",
		NumberToShow:  50,
		CacheBuster:   true,
	})
	if err != nil {
		t.Fatalf("FetchCCBDashboard: %v", err)
	}
	if string(body) != `{"ok":true}` {
		t.Fatalf("body = %q", body)
	}
	if !tb.closed {
		t.Fatal("response body was not closed")
	}
	if len(d.calls) != 1 {
		t.Fatalf("calls = %d, want 1", len(d.calls))
	}
	req := d.calls[0]
	if req.Method != http.MethodGet {
		t.Fatalf("method = %s", req.Method)
	}
	if req.URL.Scheme != "https" || req.URL.Host != "jira.example.invalid" {
		t.Fatalf("url = %s", req.URL)
	}
	if req.URL.Path != "/rest/gadget/1.0/twodimensionalfilterstats/generate" {
		t.Fatalf("path = %s", req.URL.Path)
	}
	wantQ := url.Values{
		"filterId":      {"filter-1"},
		"xstattype":     {"statuses"},
		"ystattype":     {"customfield_90000"},
		"sortDirection": {"desc"},
		"sortBy":        {"total"},
		"numberToShow":  {"50"},
		"_":             {strconv.FormatInt(now.UnixMilli(), 10)},
	}
	if got := req.URL.Query(); !reflect.DeepEqual(got, wantQ) {
		t.Fatalf("query = %v, want %v", got, wantQ)
	}
	if req.Header.Get("User-Agent") != "jira-automation/1.0" {
		t.Fatalf("User-Agent = %q", req.Header.Get("User-Agent"))
	}
	if req.Header.Get("Accept") != acceptJSONXHR {
		t.Fatalf("Accept = %q", req.Header.Get("Accept"))
	}
	if req.Header.Get("Cookie") != cookie {
		t.Fatalf("Cookie = %q", req.Header.Get("Cookie"))
	}
	if req.Header.Get("X-Requested-With") != "XMLHttpRequest" {
		t.Fatalf("X-Requested-With = %q", req.Header.Get("X-Requested-With"))
	}
}

func TestFetchCCBNoCacheBusterAndAbsoluteEndpoint(t *testing.T) {
	d := &fakeDoer{}
	d.fn = func(req *http.Request) (*http.Response, error) {
		resp, _ := respond(req, http.StatusOK, "ok")
		return resp, nil
	}
	c := New(Options{
		BaseURL: "https://jira.example.invalid",
		HTTP:    d,
		Now:     func() time.Time { return time.Unix(123, 0) },
	})
	_, err := c.FetchCCBDashboard(context.Background(), CCBRequest{
		Endpoint:      "https://other.example.invalid/custom?existing=1",
		FilterID:      "f",
		XStatType:     "x",
		YStatType:     "y",
		SortDirection: "asc",
		SortBy:        "total",
		NumberToShow:  10,
		CacheBuster:   false,
	})
	if err != nil {
		t.Fatalf("FetchCCBDashboard: %v", err)
	}
	req := d.calls[0]
	if req.URL.Host != "other.example.invalid" || req.URL.Path != "/custom" {
		t.Fatalf("url = %s", req.URL)
	}
	q := req.URL.Query()
	if q.Get("existing") != "1" || q.Get("filterId") != "f" {
		t.Fatalf("query = %v", q)
	}
	if _, ok := q["_"]; ok {
		t.Fatalf("cache buster present when disabled: %v", q)
	}
	if req.Header.Get("Cookie") != "" {
		t.Fatalf("Cookie = %q, auth nil should add none", req.Header.Get("Cookie"))
	}
}

func TestFetchBoard(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	cookie := "JSESSIONID=board"
	makeClient := func(d *fakeDoer) *Client {
		return New(Options{
			BaseURL:          "https://jira.example.invalid",
			UserID:           "user-1",
			UserAgent:        "ua",
			MaxResponseBytes: 1024,
			Headers:          map[string]string{"X-Requested-With": "XMLHttpRequest"},
			Auth:             newCookieAuth(t, cookie),
			HTTP:             d,
			Now:              func() time.Time { return now },
		})
	}

	t.Run("with active quick filters", func(t *testing.T) {
		d := &fakeDoer{}
		d.fn = func(req *http.Request) (*http.Response, error) {
			resp, _ := respond(req, http.StatusOK, `{"issues":[]}`)
			return resp, nil
		}
		c := makeClient(d)
		body, err := c.FetchBoard(context.Background(), BoardRequest{
			Endpoint:           "/rest/greenhopper/1.0/xboard/plan/backlog/data.json",
			RapidViewID:        88,
			SelectedProjectKey: "MRW",
			ActiveQuickFilters: "95",
			IssueLimit:         100,
			CacheBuster:        true,
		})
		if err != nil {
			t.Fatalf("FetchBoard: %v", err)
		}
		if string(body) != `{"issues":[]}` {
			t.Fatalf("body = %q", body)
		}
		req := d.calls[0]
		if req.URL.Path != "/rest/greenhopper/1.0/xboard/plan/backlog/data.json" {
			t.Fatalf("path = %s", req.URL.Path)
		}
		wantQ := url.Values{
			"rapidViewId":        {"88"},
			"activeQuickFilters": {"95"},
			"selectedProjectKey": {"MRW"},
			"issueLimit":         {"100"},
			"_":                  {strconv.FormatInt(now.UnixMilli(), 10)},
		}
		if got := req.URL.Query(); !reflect.DeepEqual(got, wantQ) {
			t.Fatalf("query = %v, want %v", got, wantQ)
		}
		if req.Header.Get("X-Atlassian-Greenhopper-Gadget") != "false" {
			t.Fatalf("greenhopper header = %q", req.Header.Get("X-Atlassian-Greenhopper-Gadget"))
		}
		if req.Header.Get("Content-Type") != "application/json" {
			t.Fatalf("Content-Type = %q", req.Header.Get("Content-Type"))
		}
		if req.Header.Get("Accept") != acceptJSONXHR {
			t.Fatalf("Accept = %q", req.Header.Get("Accept"))
		}
		if req.Header.Get("Cookie") != cookie {
			t.Fatalf("Cookie = %q", req.Header.Get("Cookie"))
		}
		if req.Header.Get("x-ausername") != "user-1" {
			t.Fatalf("x-ausername = %q", req.Header.Get("x-ausername"))
		}
	})

	t.Run("without active quick filters", func(t *testing.T) {
		d := &fakeDoer{}
		d.fn = func(req *http.Request) (*http.Response, error) {
			resp, _ := respond(req, http.StatusOK, `{}`)
			return resp, nil
		}
		c := makeClient(d)
		if _, err := c.FetchBoard(context.Background(), BoardRequest{
			Endpoint:           "/rest/greenhopper/1.0/xboard/plan/backlog/data.json",
			RapidViewID:        88,
			SelectedProjectKey: "MRW",
			IssueLimit:         100,
			CacheBuster:        false,
		}); err != nil {
			t.Fatalf("FetchBoard: %v", err)
		}
		q := d.calls[0].URL.Query()
		if _, ok := q["activeQuickFilters"]; ok {
			t.Fatalf("activeQuickFilters present when empty: %v", q)
		}
		if _, ok := q["_"]; ok {
			t.Fatalf("cache buster present when disabled: %v", q)
		}
	})
}

func TestFetchIssue(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	cookie := "JSESSIONID=issue"
	d := &fakeDoer{}
	d.fn = func(req *http.Request) (*http.Response, error) {
		resp, _ := respond(req, http.StatusOK, `{"issue":{"key":"MRW-769"}}`)
		return resp, nil
	}
	c := New(Options{
		BaseURL:          "https://jira.example.invalid",
		UserAgent:        "ua",
		MaxResponseBytes: 1024,
		Headers:          map[string]string{"X-Requested-With": "XMLHttpRequest"},
		Auth:             newCookieAuth(t, cookie),
		HTTP:             d,
		Now:              func() time.Time { return now },
	})
	body, err := c.FetchIssue(context.Background(), IssueRequest{
		Endpoint:    "/secure/AjaxIssueAction!default.jspa",
		IssueKey:    "MRW-769",
		CacheBuster: true,
	})
	if err != nil {
		t.Fatalf("FetchIssue: %v", err)
	}
	if !strings.Contains(string(body), "MRW-769") {
		t.Fatalf("body = %q", body)
	}
	req := d.calls[0]
	if req.URL.Path != "/secure/AjaxIssueAction!default.jspa" {
		t.Fatalf("path = %s", req.URL.Path)
	}
	wantQ := url.Values{
		"issueKey":                   {"MRW-769"},
		"decorator":                  {"none"},
		"prefetch":                   {"false"},
		"shouldUpdateCurrentProject": {"true"},
		"loadFields":                 {"false"},
		"_":                          {strconv.FormatInt(now.UnixMilli(), 10)},
	}
	if got := req.URL.Query(); !reflect.DeepEqual(got, wantQ) {
		t.Fatalf("query = %v, want %v", got, wantQ)
	}
	if req.Header.Get("Accept") != "*/*" {
		t.Fatalf("Accept = %q", req.Header.Get("Accept"))
	}
	if req.Header.Get("X-Atlassian-Token") != "no-check" {
		t.Fatalf("X-Atlassian-Token = %q", req.Header.Get("X-Atlassian-Token"))
	}
	if req.Header.Get("X-Sitemesh-Off") != "true" {
		t.Fatalf("X-Sitemesh-Off = %q", req.Header.Get("X-Sitemesh-Off"))
	}
	if req.Header.Get("Cookie") != cookie {
		t.Fatalf("Cookie = %q", req.Header.Get("Cookie"))
	}
}

func TestConfigHeadersOverrideDefaults(t *testing.T) {
	d := &fakeDoer{}
	d.fn = func(req *http.Request) (*http.Response, error) {
		resp, _ := respond(req, http.StatusOK, `{}`)
		return resp, nil
	}
	c := New(Options{
		BaseURL:   "https://jira.example.invalid",
		UserAgent: "ua",
		Headers: map[string]string{
			"Accept":            "application/custom",
			"X-Atlassian-Token": "custom-token",
			"X-Sitemesh-Off":    "false",
			"User-Agent":        "custom-ua",
		},
		HTTP: d,
	})
	if _, err := c.FetchIssue(context.Background(), IssueRequest{
		Endpoint: "/secure/AjaxIssueAction!default.jspa",
		IssueKey: "MRW-1",
	}); err != nil {
		t.Fatalf("FetchIssue: %v", err)
	}
	req := d.calls[0]
	if req.Header.Get("Accept") != "application/custom" {
		t.Fatalf("Accept = %q", req.Header.Get("Accept"))
	}
	if req.Header.Get("X-Atlassian-Token") != "custom-token" {
		t.Fatalf("X-Atlassian-Token = %q", req.Header.Get("X-Atlassian-Token"))
	}
	if req.Header.Get("X-Sitemesh-Off") != "false" {
		t.Fatalf("X-Sitemesh-Off = %q", req.Header.Get("X-Sitemesh-Off"))
	}
	if req.Header.Get("User-Agent") != "custom-ua" {
		t.Fatalf("User-Agent = %q", req.Header.Get("User-Agent"))
	}
}

func TestMissingCookieFailsBeforeRequest(t *testing.T) {
	p, err := auth.New(config.Auth{})
	if err != nil {
		t.Fatalf("auth.New: %v", err)
	}
	d := &fakeDoer{}
	c := New(Options{
		BaseURL: "https://jira.example.invalid",
		Auth:    p,
		HTTP:    d,
	})
	_, err = c.FetchIssue(context.Background(), IssueRequest{Endpoint: "/issue", IssueKey: "X-1"})
	if !errors.Is(err, auth.ErrNotConfigured) {
		t.Fatalf("error = %v, want ErrNotConfigured", err)
	}
	if len(d.calls) != 0 {
		t.Fatalf("doer called %d times, want 0", len(d.calls))
	}
}

func TestNon2xxErrors(t *testing.T) {
	t.Run("500 includes status and snippet and closes body", func(t *testing.T) {
		d := &fakeDoer{}
		var tb *trackedBody
		d.fn = func(req *http.Request) (*http.Response, error) {
			var resp *http.Response
			resp, tb = respond(req, http.StatusInternalServerError, "  internal\n\t error  ")
			return resp, nil
		}
		c := New(Options{BaseURL: "https://jira.example.invalid", HTTP: d})
		_, err := c.FetchCCBDashboard(context.Background(), CCBRequest{Endpoint: "/x"})
		if err == nil {
			t.Fatal("expected error")
		}
		if errors.Is(err, ErrUnauthorized) {
			t.Fatalf("500 mapped to ErrUnauthorized: %v", err)
		}
		msg := err.Error()
		if !strings.Contains(msg, "500") || !strings.Contains(msg, "internal error") {
			t.Fatalf("error missing status/snippet: %v", err)
		}
		if !tb.closed {
			t.Fatal("body not closed")
		}
	})

	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		t.Run(strconv.Itoa(status)+" maps to ErrUnauthorized", func(t *testing.T) {
			d := &fakeDoer{}
			var tb *trackedBody
			d.fn = func(req *http.Request) (*http.Response, error) {
				var resp *http.Response
				resp, tb = respond(req, status, "sensitive body")
				return resp, nil
			}
			c := New(Options{
				BaseURL: "https://jira.example.invalid",
				Auth:    newCookieAuth(t, "JSESSIONID=top-secret"),
				HTTP:    d,
			})
			_, err := c.FetchBoard(context.Background(), BoardRequest{Endpoint: "/b"})
			if !errors.Is(err, ErrUnauthorized) {
				t.Fatalf("error = %v, want ErrUnauthorized", err)
			}
			msg := err.Error()
			if !strings.Contains(msg, "config.yaml") || !strings.Contains(msg, strconv.Itoa(status)) {
				t.Fatalf("error not actionable: %v", err)
			}
			if strings.Contains(msg, "top-secret") || strings.Contains(msg, "sensitive body") {
				t.Fatalf("error leaked sensitive data: %v", err)
			}
			if !tb.closed {
				t.Fatal("body not closed")
			}
		})
	}
}

func TestResponseBodyLimit(t *testing.T) {
	newClient := func(d *fakeDoer) *Client {
		return New(Options{
			BaseURL:          "https://jira.example.invalid",
			MaxResponseBytes: 10,
			HTTP:             d,
		})
	}

	t.Run("exact limit accepted", func(t *testing.T) {
		d := &fakeDoer{}
		d.fn = func(req *http.Request) (*http.Response, error) {
			resp, _ := respond(req, http.StatusOK, "0123456789")
			return resp, nil
		}
		body, err := newClient(d).FetchIssue(context.Background(), IssueRequest{Endpoint: "/i"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if string(body) != "0123456789" {
			t.Fatalf("body = %q", body)
		}
	})

	t.Run("over limit rejected", func(t *testing.T) {
		d := &fakeDoer{}
		var tb *trackedBody
		d.fn = func(req *http.Request) (*http.Response, error) {
			var resp *http.Response
			resp, tb = respond(req, http.StatusOK, "0123456789A")
			return resp, nil
		}
		_, err := newClient(d).FetchIssue(context.Background(), IssueRequest{Endpoint: "/i"})
		if err == nil || !strings.Contains(err.Error(), "exceeds limit") {
			t.Fatalf("error = %v, want size limit error", err)
		}
		if !tb.closed {
			t.Fatal("body not closed")
		}
	})
}

func TestTimeoutAndContext(t *testing.T) {
	t.Run("timeout cancels request", func(t *testing.T) {
		d := &fakeDoer{}
		d.fn = func(req *http.Request) (*http.Response, error) {
			<-req.Context().Done()
			return nil, req.Context().Err()
		}
		c := New(Options{
			BaseURL: "https://jira.example.invalid",
			Timeout: 10 * time.Millisecond,
			HTTP:    d,
		})
		_, err := c.FetchIssue(context.Background(), IssueRequest{Endpoint: "/i"})
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("error = %v, want context.DeadlineExceeded", err)
		}
	})

	t.Run("zero timeout has no deadline", func(t *testing.T) {
		d := &fakeDoer{}
		d.fn = func(req *http.Request) (*http.Response, error) {
			if _, ok := req.Context().Deadline(); ok {
				t.Error("unexpected deadline when timeout is zero")
			}
			resp, _ := respond(req, http.StatusOK, "{}")
			return resp, nil
		}
		c := New(Options{BaseURL: "https://jira.example.invalid", HTTP: d})
		if _, err := c.FetchIssue(context.Background(), IssueRequest{Endpoint: "/i"}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("caller cancellation propagates", func(t *testing.T) {
		d := &fakeDoer{}
		d.fn = func(req *http.Request) (*http.Response, error) {
			<-req.Context().Done()
			return nil, req.Context().Err()
		}
		c := New(Options{BaseURL: "https://jira.example.invalid", HTTP: d})
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := c.FetchIssue(ctx, IssueRequest{Endpoint: "/i"})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want context.Canceled", err)
		}
	})
}

func TestPostJSON(t *testing.T) {
	cookie := "JSESSIONID=post"
	d := &fakeDoer{}
	var tb *trackedBody
	d.fn = func(req *http.Request) (*http.Response, error) {
		var resp *http.Response
		resp, tb = respond(req, http.StatusCreated, `{"saved":true}`)
		return resp, nil
	}
	c := New(Options{
		BaseURL:          "https://jira.example.invalid",
		UserAgent:        "ua",
		MaxResponseBytes: 1024,
		Headers:          map[string]string{"X-Requested-With": "XMLHttpRequest"},
		Auth:             newCookieAuth(t, cookie),
		HTTP:             d,
	})
	body, err := c.PostJSON(context.Background(), "/rest/save", []byte(`{"a":1}`), map[string]string{
		"X-Atlassian-Token": "no-check",
	})
	if err != nil {
		t.Fatalf("PostJSON: %v", err)
	}
	if string(body) != `{"saved":true}` {
		t.Fatalf("body = %q", body)
	}
	if !tb.closed {
		t.Fatal("body not closed")
	}
	if len(d.calls) != 1 {
		t.Fatalf("calls = %d", len(d.calls))
	}
	req := d.calls[0]
	if req.Method != http.MethodPost || req.URL.Path != "/rest/save" {
		t.Fatalf("request = %s %s", req.Method, req.URL.Path)
	}
	if req.Header.Get("Cookie") != cookie {
		t.Errorf("Cookie = %q", req.Header.Get("Cookie"))
	}
	if req.Header.Get("Accept") != "application/json" || req.Header.Get("Content-Type") != "application/json" {
		t.Errorf("content headers = %v", req.Header)
	}
	if req.Header.Get("X-Atlassian-Token") != "no-check" {
		t.Errorf("X-Atlassian-Token = %q", req.Header.Get("X-Atlassian-Token"))
	}
	if req.Header.Get("X-Requested-With") != "XMLHttpRequest" {
		t.Errorf("X-Requested-With = %q", req.Header.Get("X-Requested-With"))
	}
}

func TestPostJSONErrorsAndEmptyBody(t *testing.T) {
	t.Run("204 empty body", func(t *testing.T) {
		d := &fakeDoer{fn: func(req *http.Request) (*http.Response, error) {
			resp, _ := respond(req, http.StatusNoContent, "")
			return resp, nil
		}}
		c := New(Options{BaseURL: "https://jira.example.invalid", HTTP: d})
		body, err := c.PostJSON(context.Background(), "/x", []byte(`{}`), nil)
		if err != nil || len(body) != 0 {
			t.Fatalf("body=%q err=%v", body, err)
		}
	})

	t.Run("401 maps unauthorized", func(t *testing.T) {
		d := &fakeDoer{fn: func(req *http.Request) (*http.Response, error) {
			resp, _ := respond(req, http.StatusUnauthorized, "secret")
			return resp, nil
		}}
		c := New(Options{BaseURL: "https://jira.example.invalid", Auth: newCookieAuth(t, "JSESSIONID=top-secret"), HTTP: d})
		_, err := c.PostJSON(context.Background(), "/x", []byte(`{}`), nil)
		if !errors.Is(err, ErrUnauthorized) {
			t.Fatalf("error = %v, want ErrUnauthorized", err)
		}
		if strings.Contains(err.Error(), "top-secret") || strings.Contains(err.Error(), "secret") {
			t.Fatalf("error leaked sensitive data: %v", err)
		}
	})

	t.Run("redirect refused", func(t *testing.T) {
		d := &fakeDoer{fn: func(req *http.Request) (*http.Response, error) {
			resp, _ := respond(req, http.StatusFound, "redirect")
			return resp, nil
		}}
		c := New(Options{BaseURL: "https://jira.example.invalid", HTTP: d})
		_, err := c.PostJSON(context.Background(), "/x", []byte(`{}`), nil)
		if err == nil || !strings.Contains(err.Error(), "refusing redirect") {
			t.Fatalf("error = %v, want redirect refusal", err)
		}
	})

	t.Run("absolute redirect endpoint error", func(t *testing.T) {
		d := &fakeDoer{fn: func(req *http.Request) (*http.Response, error) {
			resp, _ := respond(req, http.StatusOK, `{}`)
			return resp, nil
		}}
		c := New(Options{BaseURL: "https://jira.example.invalid", HTTP: d})
		if _, err := c.PostJSON(context.Background(), "", []byte(`{}`), nil); err == nil {
			t.Fatal("empty endpoint succeeded")
		}
	})
}

func TestLoginPageDetection(t *testing.T) {
	loginHTML := "<!DOCTYPE html><html><body>login</body></html>"
	cases := []struct {
		name        string
		contentType string
		body        string
		wantErr     bool
	}{
		{name: "content type html", contentType: "text/html; charset=utf-8", body: "login", wantErr: true},
		{name: "xhtml content type", contentType: "application/xhtml+xml", body: "login", wantErr: true},
		{name: "html doctype without header", contentType: "application/octet-stream", body: " \n" + loginHTML, wantErr: true},
		{name: "html tag without header", contentType: "", body: "\xef\xbb\xbf<html><body>login</body></html>", wantErr: true},
		{name: "json mentioning html", contentType: "application/json", body: `{"comment":"<html> is text"}`},
		{name: "plain json", contentType: "application/json", body: `{"ok":true}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := &fakeDoer{fn: func(req *http.Request) (*http.Response, error) {
				resp, _ := respond(req, http.StatusOK, tc.body)
				resp.Header.Set("Content-Type", tc.contentType)
				return resp, nil
			}}
			c := New(Options{BaseURL: "https://jira.example.invalid", HTTP: d})
			_, err := c.FetchIssue(context.Background(), IssueRequest{Endpoint: "/i"})
			if tc.wantErr && !errors.Is(err, ErrLoginPage) {
				t.Fatalf("error = %v, want ErrLoginPage", err)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestDefaultHTTPClientRefusesRedirects(t *testing.T) {
	c := New(Options{BaseURL: "https://jira.example.invalid"})
	hc, ok := c.http.(*http.Client)
	if !ok || hc.CheckRedirect == nil {
		t.Fatalf("default client = %#v, want *http.Client with CheckRedirect", c.http)
	}
	req, _ := http.NewRequest(http.MethodGet, "https://sso.example.invalid/login", nil)
	if err := hc.CheckRedirect(req, []*http.Request{req}); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("CheckRedirect error = %v, want http.ErrUseLastResponse", err)
	}
}

func TestBaseURLRejectsUserinfo(t *testing.T) {
	c := New(Options{BaseURL: "https://user:pass@jira.example.invalid", HTTP: &fakeDoer{}})
	if _, err := c.FetchIssue(context.Background(), IssueRequest{Endpoint: "/i"}); err == nil || !strings.Contains(err.Error(), "userinfo") {
		t.Fatalf("error = %v, want userinfo rejection", err)
	}
}

func TestSummarizeSanitizesControlsAndTruncatesRunes(t *testing.T) {
	got := summarize([]byte("\x1b[31mboom\x1b[0m\n\tinternal\x00error"))
	if strings.ContainsAny(got, "\x1b\x00\n\t") {
		t.Fatalf("summarize left control characters: %q", got)
	}
	if !strings.Contains(got, "boom") || !strings.Contains(got, "internal error") {
		t.Fatalf("summarize = %q", got)
	}
	long := strings.Repeat("é", errorSnippetRunes+10)
	if got := summarize([]byte(long)); !strings.HasSuffix(got, "...") || !utf8.ValidString(got) {
		t.Fatalf("truncated summary invalid: %q", got)
	}
}

func TestAuthorizationFallbackProvider(t *testing.T) {
	token, err := auth.NewToken("", "secret-token")
	if err != nil {
		t.Fatal(err)
	}
	d := &fakeDoer{fn: func(req *http.Request) (*http.Response, error) {
		resp, _ := respond(req, http.StatusOK, `{}`)
		return resp, nil
	}}
	c := New(Options{BaseURL: "https://jira.example.invalid", Auth: token, HTTP: d})
	if _, err := c.FetchIssue(context.Background(), IssueRequest{Endpoint: "/i"}); err != nil {
		t.Fatalf("FetchIssue: %v", err)
	}
	if got := d.calls[0].Header.Get("Authorization"); got != "Bearer secret-token" {
		t.Fatalf("Authorization = %q", got)
	}
	if got := d.calls[0].Header.Get("Cookie"); got != "" {
		t.Fatalf("Cookie = %q, want empty", got)
	}
}

func TestTransportErrorAndValidation(t *testing.T) {
	boom := errors.New("boom")
	d := &fakeDoer{fn: func(req *http.Request) (*http.Response, error) { return nil, boom }}
	c := New(Options{BaseURL: "https://jira.example.invalid", HTTP: d})
	if _, err := c.FetchIssue(context.Background(), IssueRequest{Endpoint: "/i"}); !errors.Is(err, boom) {
		t.Fatalf("error = %v, want wrap of boom", err)
	}

	if _, err := c.FetchIssue(context.Background(), IssueRequest{Endpoint: ""}); err == nil {
		t.Fatal("empty endpoint succeeded")
	}
	bad := New(Options{BaseURL: "::bad", HTTP: d})
	if _, err := bad.FetchIssue(context.Background(), IssueRequest{Endpoint: "/i"}); err == nil {
		t.Fatal("invalid base URL succeeded")
	}
	rel := New(Options{BaseURL: "/relative", HTTP: d})
	if _, err := rel.FetchIssue(context.Background(), IssueRequest{Endpoint: "/i"}); err == nil {
		t.Fatal("relative base URL succeeded")
	}
}
