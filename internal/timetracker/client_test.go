package timetracker

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"jira-automation/internal/auth"
	"jira-automation/internal/config"
	"jira-automation/internal/jira"
	"jira-automation/internal/worklog"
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
	calls  []*http.Request
	bodies []string
	fn     func(*http.Request) (*http.Response, error)
}

func (d *fakeDoer) Do(req *http.Request) (*http.Response, error) {
	d.calls = append(d.calls, req)
	if req.Body != nil {
		b, _ := io.ReadAll(req.Body)
		d.bodies = append(d.bodies, string(b))
	} else {
		d.bodies = append(d.bodies, "")
	}
	return d.fn(req)
}

func respond(req *http.Request, status int, contentType, body string) (*http.Response, *trackedBody) {
	tb := &trackedBody{Reader: strings.NewReader(body)}
	return &http.Response{
		StatusCode: status,
		Body:       tb,
		Header:     http.Header{"Content-Type": []string{contentType}},
		Request:    req,
	}, tb
}

func newTestClient(t *testing.T, d *fakeDoer) *Client {
	t.Helper()
	p, err := auth.New(config.Auth{Cookie: "JSESSIONID=test"})
	if err != nil {
		t.Fatal(err)
	}
	jc := jira.New(jira.Options{
		BaseURL:          "https://jira.example.invalid",
		Timeout:          time.Second,
		UserAgent:        "jira-automation/1.0",
		MaxResponseBytes: 1024,
		Auth:             p,
		HTTP:             d,
	})
	return New(jc)
}

func TestSaveSendsCookieAuthenticatedPost(t *testing.T) {
	d := &fakeDoer{}
	var tb *trackedBody
	d.fn = func(req *http.Request) (*http.Response, error) {
		var resp *http.Response
		resp, tb = respond(req, http.StatusOK, "application/json", `{"ok":true}`)
		return resp, nil
	}
	client := newTestClient(t, d)
	entry, _ := worklog.ParseLine("2026-12-14 MRW-1 1h DEV review")
	payload, err := BuildPayload(entry, worklog.Span{Start: 9 * 60, Minutes: 60}, fixedZone())
	if err != nil {
		t.Fatal(err)
	}
	body, err := client.Save(context.Background(), payload)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if string(body) != `{"ok":true}` {
		t.Errorf("body = %q", body)
	}
	if !tb.closed {
		t.Error("response body not closed")
	}
	if len(d.calls) != 1 {
		t.Fatalf("calls = %d, want 1", len(d.calls))
	}
	req := d.calls[0]
	if req.Method != http.MethodPost {
		t.Errorf("method = %s", req.Method)
	}
	if req.URL.Path != SavePath {
		t.Errorf("path = %s, want %s", req.URL.Path, SavePath)
	}
	if req.Header.Get("Cookie") != "JSESSIONID=test" {
		t.Errorf("Cookie = %q", req.Header.Get("Cookie"))
	}
	if req.Header.Get("Accept") != "application/json" {
		t.Errorf("Accept = %q", req.Header.Get("Accept"))
	}
	if req.Header.Get("Content-Type") != "application/json" {
		t.Errorf("Content-Type = %q", req.Header.Get("Content-Type"))
	}
	if req.Header.Get("X-Atlassian-Token") != "no-check" {
		t.Errorf("X-Atlassian-Token = %q", req.Header.Get("X-Atlassian-Token"))
	}
	if req.Header.Get("Authorization") != "" {
		t.Errorf("unexpected Authorization header %q", req.Header.Get("Authorization"))
	}
	wantBody, _ := EncodePayload(payload)
	if len(d.bodies) != 1 || d.bodies[0] != string(wantBody) {
		t.Errorf("posted body = %q, want %q", d.bodies, wantBody)
	}
}

func TestSaveErrors(t *testing.T) {
	entry, _ := worklog.ParseLine("2026-12-14 MRW-1 1h DEV review")
	payload, _ := BuildPayload(entry, worklog.Span{Start: 9 * 60, Minutes: 60}, fixedZone())

	t.Run("unauthorized", func(t *testing.T) {
		d := &fakeDoer{fn: func(req *http.Request) (*http.Response, error) {
			resp, _ := respond(req, http.StatusUnauthorized, "application/json", "no")
			return resp, nil
		}}
		_, err := newTestClient(t, d).Save(context.Background(), payload)
		if !errors.Is(err, jira.ErrUnauthorized) {
			t.Fatalf("error = %v, want ErrUnauthorized", err)
		}
	})

	t.Run("login html", func(t *testing.T) {
		d := &fakeDoer{fn: func(req *http.Request) (*http.Response, error) {
			resp, _ := respond(req, http.StatusOK, "text/html", "<html>login</html>")
			return resp, nil
		}}
		_, err := newTestClient(t, d).Save(context.Background(), payload)
		if !errors.Is(err, jira.ErrLoginPage) {
			t.Fatalf("error = %v, want ErrLoginPage", err)
		}
	})

	t.Run("redirect refused", func(t *testing.T) {
		d := &fakeDoer{fn: func(req *http.Request) (*http.Response, error) {
			resp, _ := respond(req, http.StatusFound, "text/html", "redirect")
			return resp, nil
		}}
		_, err := newTestClient(t, d).Save(context.Background(), payload)
		if err == nil || !strings.Contains(err.Error(), "refusing redirect") {
			t.Fatalf("error = %v, want redirect refusal", err)
		}
	})

	t.Run("nil client", func(t *testing.T) {
		var nilClient *Client
		if _, err := nilClient.Save(context.Background(), payload); err == nil {
			t.Fatal("nil client succeeded")
		}
		if _, err := New(nil).Save(context.Background(), payload); err == nil {
			t.Fatal("nil jira client succeeded")
		}
	})
}

func TestSaveSpan(t *testing.T) {
	d := &fakeDoer{fn: func(req *http.Request) (*http.Response, error) {
		resp, _ := respond(req, http.StatusOK, "application/json", `{}`)
		return resp, nil
	}}
	client := newTestClient(t, d)
	entry, _ := worklog.ParseLine("2026-12-14 MRW-1 30m TEST x")
	if _, err := client.SaveSpan(context.Background(), entry, worklog.Span{Start: 9 * 60, Minutes: 30}, fixedZone()); err != nil {
		t.Fatalf("SaveSpan: %v", err)
	}
	if len(d.calls) != 1 {
		t.Fatalf("calls = %d, want 1", len(d.calls))
	}
	badEntry := entry
	badEntry.Issue = ""
	if _, err := client.SaveSpan(context.Background(), badEntry, worklog.Span{Start: 9 * 60, Minutes: 30}, fixedZone()); err == nil {
		t.Fatal("expected build error")
	}
}
