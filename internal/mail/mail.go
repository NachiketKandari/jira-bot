// Package mail sends rendered notification payloads to the mail gateway.
package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"text/template"
	"time"

	"jira-automation/internal/config"
)

// Doer is the subset of *http.Client used to send requests.
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// Message holds the values available to payload templates.
type Message struct {
	To           string
	Subject      string
	Body         string
	Date         string
	FileName     string
	Sequence     string
	MatchAccount string
}

// Client posts rendered messages to the mail gateway.
type Client struct {
	Endpoint      string
	APIKey        string
	DocType       string
	Timeout       time.Duration
	Retries       int
	DefaultTo     string
	SubjectPrefix string
	Payload       map[string]string
	HTTP          Doer
	Now           func() time.Time

	retryDelay time.Duration
}

// New builds a Client from mail configuration.
func New(cfg config.Mail, doer Doer, now func() time.Time) *Client {
	payload := make(map[string]string, len(cfg.Payload))
	for k, v := range cfg.Payload {
		payload[k] = v
	}
	return &Client{
		Endpoint:      cfg.Endpoint,
		APIKey:        cfg.APIKey,
		DocType:       cfg.DocType,
		Timeout:       cfg.Timeout.Duration(),
		Retries:       cfg.Retries,
		DefaultTo:     cfg.ToEmail,
		SubjectPrefix: cfg.SubjectPrefix,
		Payload:       payload,
		HTTP:          doer,
		Now:           now,
		retryDelay:    100 * time.Millisecond,
	}
}

type requestBody struct {
	DocType     string            `json:"docType"`
	JSONPayload map[string]string `json:"jsonPayload"`
}

// Send renders the configured payload templates and posts the message.
func (c *Client) Send(ctx context.Context, msg Message) error {
	if c == nil {
		return errors.New("mail client is nil")
	}
	if strings.TrimSpace(c.Endpoint) == "" {
		return errors.New("mail endpoint not configured")
	}
	if strings.TrimSpace(c.APIKey) == "" {
		return errors.New("mail api key not configured")
	}
	nowFn := c.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	now := nowFn()

	date := msg.Date
	if date == "" {
		date = now.Format("2006-01-02")
	}
	sequence := msg.Sequence
	if sequence == "" {
		sequence = "1"
	}
	to := msg.To
	if to == "" {
		to = c.DefaultTo
	}
	subject := msg.Subject
	if c.SubjectPrefix != "" && !strings.HasPrefix(subject, c.SubjectPrefix) {
		subject = c.SubjectPrefix + " " + subject
	}
	fileName := msg.FileName
	if fileName == "" {
		fileName = fmt.Sprintf("ccb_%s_%s", date, sequence)
	}
	values := Message{
		To:           to,
		Subject:      subject,
		Body:         msg.Body,
		Date:         date,
		FileName:     fileName,
		Sequence:     sequence,
		MatchAccount: msg.MatchAccount,
	}
	rendered, err := renderPayload(c.Payload, values)
	if err != nil {
		return err
	}
	payloadBytes, err := json.Marshal(requestBody{DocType: c.DocType, JSONPayload: rendered})
	if err != nil {
		return fmt.Errorf("encode mail payload: %w", err)
	}

	doer := c.HTTP
	if doer == nil {
		doer = http.DefaultClient
	}
	attempts := 1
	if c.Retries > 0 {
		attempts += c.Retries
	}
	delay := c.retryDelay
	if delay < 0 {
		delay = 0
	}
	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		if err := ctx.Err(); err != nil {
			if lastErr != nil {
				return fmt.Errorf("mail send canceled after %d attempt(s): %w", attempt-1, lastErr)
			}
			return err
		}
		reqCtx := ctx
		var cancel context.CancelFunc
		if c.Timeout > 0 {
			reqCtx, cancel = context.WithTimeout(ctx, c.Timeout)
		}
		req, reqErr := http.NewRequestWithContext(reqCtx, http.MethodPost, c.Endpoint, bytes.NewReader(payloadBytes))
		if reqErr != nil {
			if cancel != nil {
				cancel()
			}
			return fmt.Errorf("build mail request: %w", reqErr)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("x-api-key", c.APIKey)

		resp, doErr := doer.Do(req)
		if doErr != nil {
			if cancel != nil {
				cancel()
			}
			lastErr = doErr
			if attempt >= attempts || ctx.Err() != nil {
				return fmt.Errorf("mail send failed after %d attempt(s): %w", attempt, doErr)
			}
			if err := sleepCtx(ctx, delay); err != nil {
				return fmt.Errorf("mail send failed after %d attempt(s): %w", attempt, lastErr)
			}
			continue
		}
		if resp == nil {
			if cancel != nil {
				cancel()
			}
			lastErr = errors.New("mail endpoint returned empty response")
			if attempt >= attempts || ctx.Err() != nil {
				return fmt.Errorf("mail send failed after %d attempt(s): %w", attempt, lastErr)
			}
			if err := sleepCtx(ctx, delay); err != nil {
				return fmt.Errorf("mail send failed after %d attempt(s): %w", attempt, lastErr)
			}
			continue
		}
		bodySnippet := readSnippet(resp)
		if cancel != nil {
			cancel()
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return nil
		}
		lastErr = fmt.Errorf("mail endpoint returned status %d: %s", resp.StatusCode, bodySnippet)
		if resp.StatusCode >= 500 && attempt < attempts && ctx.Err() == nil {
			if err := sleepCtx(ctx, delay); err != nil {
				return fmt.Errorf("mail send failed after %d attempt(s): %w", attempt, lastErr)
			}
			continue
		}
		return lastErr
	}
	if lastErr != nil {
		return lastErr
	}
	return errors.New("mail send failed")
}

func renderPayload(payload map[string]string, values Message) (map[string]string, error) {
	out := make(map[string]string, len(payload))
	for key, tmplText := range payload {
		t, err := template.New(key).Option("missingkey=error").Parse(tmplText)
		if err != nil {
			return nil, fmt.Errorf("parse mail payload template %q: %w", key, err)
		}
		var buf bytes.Buffer
		if err := t.Execute(&buf, values); err != nil {
			return nil, fmt.Errorf("render mail payload template %q: %w", key, err)
		}
		out[key] = buf.String()
	}
	return out, nil
}

func readSnippet(resp *http.Response) string {
	if resp == nil || resp.Body == nil {
		return ""
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 512))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
