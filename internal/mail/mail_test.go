package mail

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"jira-automation/internal/config"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) Do(req *http.Request) (*http.Response, error) {
	return f(req)
}

func response(code int, body string) *http.Response {
	return &http.Response{
		StatusCode: code,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     make(http.Header),
	}
}

func mailConfig() config.Mail {
	cfg := config.Default().Mail
	cfg.Endpoint = "https://mail.example/send"
	cfg.APIKey = "super-secret-key"
	cfg.ToEmail = "ops@example.com"
	return cfg
}

type sentPayload struct {
	DocType     string            `json:"docType"`
	JSONPayload map[string]string `json:"jsonPayload"`
}

func TestSendRendersDefaultsAndPostsJSON(t *testing.T) {
	cfg := mailConfig()
	fixedNow := func() time.Time {
		return time.Date(2026, 12, 16, 11, 40, 0, 0, time.UTC)
	}
	var gotReq *http.Request
	var gotBody []byte
	doer := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		gotReq = req
		body, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		gotBody = body
		return response(http.StatusOK, `{"ok":true}`), nil
	})
	client := New(cfg, doer, fixedNow)
	err := client.Send(context.Background(), Message{
		Subject:      "3 submitted away from MF-FI",
		Body:         "line1;line2",
		MatchAccount: "acct-1",
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if gotReq == nil {
		t.Fatal("no request sent")
	}
	if gotReq.Method != http.MethodPost {
		t.Errorf("method = %s", gotReq.Method)
	}
	if gotReq.URL.String() != cfg.Endpoint {
		t.Errorf("url = %s", gotReq.URL)
	}
	if got := gotReq.Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q", got)
	}
	if got := gotReq.Header.Get("x-api-key"); got != cfg.APIKey {
		t.Errorf("x-api-key = %q", got)
	}
	var payload sentPayload
	if err := json.Unmarshal(gotBody, &payload); err != nil {
		t.Fatalf("request body not JSON: %v\n%s", err, gotBody)
	}
	if payload.DocType != "NOTIFY" {
		t.Errorf("docType = %q", payload.DocType)
	}
	want := map[string]string{
		"toEmailAddress":  "ops@example.com",
		"statementDate":   "2026-12-16",
		"fileName":        "ccb_2026-12-16_1",
		"customerName":    "[Alert] 3 submitted away from MF-FI",
		"schemeName":      "AUTOMATION",
		"sequenceNumber":  "1",
		"matchAccount":    "acct-1",
		"oneTimePassword": "line1;line2",
	}
	for k, v := range want {
		if payload.JSONPayload[k] != v {
			t.Errorf("jsonPayload[%q] = %q, want %q", k, payload.JSONPayload[k], v)
		}
	}
	if len(payload.JSONPayload) != len(want) {
		t.Errorf("jsonPayload has %d keys, want %d: %v", len(payload.JSONPayload), len(want), payload.JSONPayload)
	}
}

func TestSendExplicitValuesAndNoDoublePrefix(t *testing.T) {
	cfg := mailConfig()
	cfg.Payload = map[string]string{
		"to":      "{{.To}}",
		"subject": "{{.Subject}}",
		"date":    "{{.Date}}",
		"file":    "{{.FileName}}",
		"seq":     "{{.Sequence}}",
		"match":   "{{.MatchAccount}}",
		"body":    "{{.Body}}",
	}
	var payload sentPayload
	doer := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(req.Body)
		if err := json.Unmarshal(body, &payload); err != nil {
			return nil, err
		}
		return response(http.StatusOK, "ok"), nil
	})
	client := New(cfg, doer, func() time.Time { return time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC) })
	err := client.Send(context.Background(), Message{
		To:           "custom@example.com",
		Subject:      "[Alert] already prefixed",
		Body:         "body",
		Date:         "2026-01-02",
		FileName:     "custom_file",
		Sequence:     "7",
		MatchAccount: "m-1",
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if payload.JSONPayload["to"] != "custom@example.com" ||
		payload.JSONPayload["subject"] != "[Alert] already prefixed" ||
		payload.JSONPayload["date"] != "2026-01-02" ||
		payload.JSONPayload["file"] != "custom_file" ||
		payload.JSONPayload["seq"] != "7" ||
		payload.JSONPayload["match"] != "m-1" {
		t.Errorf("payload = %v", payload.JSONPayload)
	}
}

func TestNewCopiesPayload(t *testing.T) {
	cfg := mailConfig()
	client := New(cfg, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return response(200, "ok"), nil
	}), nil)
	cfg.Payload["schemeName"] = "MUTATED"
	if client.Payload["schemeName"] != "AUTOMATION" {
		t.Errorf("client payload shares config map: %q", client.Payload["schemeName"])
	}
}

func TestSendConfigErrors(t *testing.T) {
	var calls int
	doer := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		return response(200, "ok"), nil
	})
	cfg := mailConfig()
	cfg.Endpoint = ""
	client := New(cfg, doer, nil)
	err := client.Send(context.Background(), Message{Subject: "s", Body: "b"})
	if err == nil || err.Error() != "mail endpoint not configured" {
		t.Errorf("empty endpoint error = %v", err)
	}
	cfg = mailConfig()
	cfg.APIKey = "  "
	client = New(cfg, doer, nil)
	err = client.Send(context.Background(), Message{Subject: "s", Body: "b"})
	if err == nil || !strings.Contains(err.Error(), "api key") {
		t.Errorf("empty api key error = %v", err)
	}
	if calls != 0 {
		t.Errorf("HTTP calls = %d, want 0", calls)
	}
	var nilClient *Client
	if err := nilClient.Send(context.Background(), Message{}); err == nil {
		t.Error("expected error for nil client")
	}
}

func TestSendTemplateErrors(t *testing.T) {
	cases := map[string]string{
		"unknown":   "{{.DoesNotExist}}",
		"malformed": "{{.Subject",
	}
	for name, tmpl := range cases {
		t.Run(name, func(t *testing.T) {
			var calls int
			cfg := mailConfig()
			cfg.Payload = map[string]string{"bad": tmpl}
			client := New(cfg, roundTripFunc(func(req *http.Request) (*http.Response, error) {
				calls++
				return response(200, "ok"), nil
			}), nil)
			err := client.Send(context.Background(), Message{Subject: "s", Body: "b"})
			if err == nil || !strings.Contains(err.Error(), "payload template") {
				t.Errorf("template error = %v", err)
			}
			if calls != 0 {
				t.Errorf("HTTP calls = %d, want 0", calls)
			}
		})
	}
}

func TestSendRetriesOn5xxThenSucceeds(t *testing.T) {
	var calls int
	var bodies []string
	doer := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		data, _ := io.ReadAll(req.Body)
		bodies = append(bodies, string(data))
		if calls == 1 {
			return response(http.StatusInternalServerError, "server exploded"), nil
		}
		return response(http.StatusOK, "accepted"), nil
	})
	cfg := mailConfig()
	cfg.Retries = 1
	client := New(cfg, doer, nil)
	client.retryDelay = 0
	err := client.Send(context.Background(), Message{Subject: "subj", Body: "body"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2", calls)
	}
	if len(bodies) != 2 || bodies[0] != bodies[1] {
		t.Errorf("retry body mismatch: %v", bodies)
	}
	var parsed sentPayload
	if err := json.Unmarshal([]byte(bodies[1]), &parsed); err != nil {
		t.Errorf("retried body is not valid JSON: %v", err)
	}
}

func TestSendRetriesOnNetworkErrorAndExhausts(t *testing.T) {
	var calls int
	doer := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		return nil, errors.New("dial tcp: connection refused")
	})
	cfg := mailConfig()
	cfg.Retries = 1
	client := New(cfg, doer, nil)
	client.retryDelay = 0
	err := client.Send(context.Background(), Message{Subject: "subj", Body: "body"})
	if err == nil {
		t.Fatal("expected error")
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2", calls)
	}
	if !strings.Contains(err.Error(), "connection refused") || !strings.Contains(err.Error(), "2 attempt") {
		t.Errorf("error = %v", err)
	}
	if strings.Contains(err.Error(), cfg.APIKey) {
		t.Errorf("error leaked api key: %v", err)
	}
}

func TestSendDoesNotRetry4xx(t *testing.T) {
	var calls int
	doer := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		return response(http.StatusBadRequest, `{"error":"bad request payload"}`), nil
	})
	cfg := mailConfig()
	cfg.Retries = 2
	client := New(cfg, doer, nil)
	client.retryDelay = 0
	err := client.Send(context.Background(), Message{Subject: "subj", Body: "body"})
	if err == nil {
		t.Fatal("expected error")
	}
	if calls != 1 {
		t.Errorf("calls = %d, want 1", calls)
	}
	if !strings.Contains(err.Error(), "400") || !strings.Contains(err.Error(), "bad request payload") {
		t.Errorf("error = %v", err)
	}
	if strings.Contains(err.Error(), cfg.APIKey) {
		t.Errorf("error leaked api key: %v", err)
	}
}

func TestSend5xxExhaustedAndEmptyResponse(t *testing.T) {
	var calls int
	doer := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		return response(http.StatusServiceUnavailable, "try later"), nil
	})
	cfg := mailConfig()
	cfg.Retries = 1
	client := New(cfg, doer, nil)
	client.retryDelay = 0
	err := client.Send(context.Background(), Message{Subject: "s", Body: "b"})
	if err == nil || !strings.Contains(err.Error(), "503") || !strings.Contains(err.Error(), "try later") {
		t.Errorf("error = %v", err)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2", calls)
	}
	if strings.Contains(err.Error(), cfg.APIKey) {
		t.Errorf("error leaked api key: %v", err)
	}

	calls = 0
	emptyDoer := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		return nil, nil
	})
	client = New(cfg, emptyDoer, nil)
	client.retryDelay = 0
	if err := client.Send(context.Background(), Message{Subject: "s", Body: "b"}); err == nil {
		t.Error("expected error for nil response")
	}
	if calls != 2 {
		t.Errorf("empty response calls = %d, want 2", calls)
	}
}

func TestSendTimeoutAndCanceledContext(t *testing.T) {
	cfg := mailConfig()
	cfg.Timeout = config.Duration(15 * time.Millisecond)
	cfg.Retries = 0
	client := New(cfg, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		<-req.Context().Done()
		return nil, req.Context().Err()
	}), nil)
	start := time.Now()
	err := client.Send(context.Background(), Message{Subject: "s", Body: "b"})
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if time.Since(start) > time.Second {
		t.Errorf("timeout took too long: %s", time.Since(start))
	}
	if !strings.Contains(err.Error(), "deadline exceeded") && !strings.Contains(err.Error(), "context") {
		t.Errorf("error = %v", err)
	}

	var calls int
	client = New(mailConfig(), roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		return response(200, "ok"), nil
	}), nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := client.Send(ctx, Message{Subject: "s", Body: "b"}); err == nil {
		t.Error("expected error for canceled context")
	}
	if calls != 0 {
		t.Errorf("calls with canceled context = %d", calls)
	}
}
