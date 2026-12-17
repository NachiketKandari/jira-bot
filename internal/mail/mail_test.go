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
	cfg.Payload = config.MailPayload{
		DocType: "TESTDOC",
		JSONPayload: config.MailJSONPayload{
			SequenceNumber:  "seq-test",
			MatchAccount:    "acct-test",
			ToEmailAddress:  "ops@example.test",
			StatementDate:   "2026-01-02",
			FileName:        "file-test",
			CustomerName:    "Test Customer",
			SchemeName:      "TEST",
			OneTimePassword: "otp-test",
		},
	}
	return cfg
}

func TestSendExactConfiguredPayload(t *testing.T) {
	cfg := mailConfig()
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
	client := New(cfg, doer)
	if err := client.Send(context.Background()); err != nil {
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
	if got := gotReq.Header.Get("Cookie"); got != "" {
		t.Errorf("Cookie = %q, want empty", got)
	}
	if got := gotReq.Header.Get("Authorization"); got != "" {
		t.Errorf("Authorization = %q, want empty", got)
	}
	wantBody := `{"docType":"TESTDOC","jsonPayload":{"sequenceNumber":"seq-test","matchAccount":"acct-test","toEmailAddress":"ops@example.test","statementDate":"2026-01-02","fileName":"file-test","customerName":"Test Customer","schemeName":"TEST","oneTimePassword":"otp-test"}}`
	if string(gotBody) != wantBody {
		t.Errorf("body = %s\nwant = %s", gotBody, wantBody)
	}
	if len(gotReq.Header) != 2 {
		t.Errorf("unexpected extra headers: %v", gotReq.Header)
	}
}

func TestSendUsesConfiguredPayloadWithoutExtras(t *testing.T) {
	cfg := mailConfig()
	cfg.Payload.JSONPayload.ToEmailAddress = "ops@example.com"
	cfg.Payload.JSONPayload.CustomerName = "Ops"
	var raw []byte
	doer := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		raw, _ = io.ReadAll(req.Body)
		return response(http.StatusOK, "ok"), nil
	})
	client := New(cfg, doer)
	if err := client.Send(context.Background()); err != nil {
		t.Fatalf("Send: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("request body not JSON: %v\n%s", err, raw)
	}
	if len(parsed) != 2 {
		t.Fatalf("top-level keys = %v, want docType and jsonPayload only", parsed)
	}
	jp, ok := parsed["jsonPayload"].(map[string]any)
	if !ok || len(jp) != 8 {
		t.Fatalf("jsonPayload = %v, want exactly 8 fields", parsed["jsonPayload"])
	}
	if parsed["docType"] != "TESTDOC" || jp["toEmailAddress"] != "ops@example.com" || jp["customerName"] != "Ops" {
		t.Errorf("payload = %s", raw)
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
	client := New(cfg, doer)
	err := client.Send(context.Background())
	if err == nil || err.Error() != "mail endpoint not configured" {
		t.Errorf("empty endpoint error = %v", err)
	}
	cfg = mailConfig()
	cfg.APIKey = "  "
	client = New(cfg, doer)
	err = client.Send(context.Background())
	if err == nil || !strings.Contains(err.Error(), "api key") {
		t.Errorf("empty api key error = %v", err)
	}
	if calls != 0 {
		t.Errorf("HTTP calls = %d, want 0", calls)
	}
	var nilClient *Client
	if err := nilClient.Send(context.Background()); err == nil {
		t.Error("expected error for nil client")
	}
}

func TestSendRetriesOn5xxAnd429ThenSucceeds(t *testing.T) {
	for _, status := range []int{http.StatusInternalServerError, http.StatusTooManyRequests} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var calls int
			var bodies []string
			doer := roundTripFunc(func(req *http.Request) (*http.Response, error) {
				calls++
				data, _ := io.ReadAll(req.Body)
				bodies = append(bodies, string(data))
				if calls == 1 {
					return response(status, "retry me"), nil
				}
				return response(http.StatusOK, "accepted"), nil
			})
			cfg := mailConfig()
			cfg.Retries = 1
			client := New(cfg, doer)
			client.retryDelay = 0
			if err := client.Send(context.Background()); err != nil {
				t.Fatalf("Send: %v", err)
			}
			if calls != 2 {
				t.Errorf("calls = %d, want 2", calls)
			}
			if len(bodies) != 2 || bodies[0] != bodies[1] {
				t.Errorf("retry body mismatch: %v", bodies)
			}
		})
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
	client := New(cfg, doer)
	client.retryDelay = 0
	err := client.Send(context.Background())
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
	client := New(cfg, doer)
	client.retryDelay = 0
	err := client.Send(context.Background())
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
	client := New(cfg, doer)
	client.retryDelay = 0
	err := client.Send(context.Background())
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
	client = New(cfg, emptyDoer)
	client.retryDelay = 0
	if err := client.Send(context.Background()); err == nil {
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
	}))
	start := time.Now()
	err := client.Send(context.Background())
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
	}))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := client.Send(ctx); err == nil {
		t.Error("expected error for canceled context")
	}
	if calls != 0 {
		t.Errorf("calls with canceled context = %d", calls)
	}
}
