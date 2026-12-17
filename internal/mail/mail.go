// Package mail sends the configured notification request to the mail gateway.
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
	"time"

	"jira-automation/internal/config"
)

// Doer is the subset of *http.Client used to send requests.
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// Client posts the configured captured payload to the mail gateway.
type Client struct {
	Endpoint string
	APIKey   string
	Timeout  time.Duration
	Retries  int
	Payload  config.MailPayload
	HTTP     Doer

	retryDelay time.Duration
}

// requestBody mirrors the captured gateway request exactly: only docType and
// jsonPayload, with the eight jsonPayload fields in capture order.
type requestBody struct {
	DocType     string      `json:"docType"`
	JSONPayload jsonPayload `json:"jsonPayload"`
}

type jsonPayload struct {
	SequenceNumber  string `json:"sequenceNumber"`
	MatchAccount    string `json:"matchAccount"`
	ToEmailAddress  string `json:"toEmailAddress"`
	StatementDate   string `json:"statementDate"`
	FileName        string `json:"fileName"`
	CustomerName    string `json:"customerName"`
	SchemeName      string `json:"schemeName"`
	OneTimePassword string `json:"oneTimePassword"`
}

// New builds a Client from mail configuration.
func New(cfg config.Mail, doer Doer) *Client {
	return &Client{
		Endpoint:   cfg.Endpoint,
		APIKey:     cfg.APIKey,
		Timeout:    cfg.Timeout.Duration(),
		Retries:    cfg.Retries,
		Payload:    cfg.Payload,
		HTTP:       doer,
		retryDelay: 100 * time.Millisecond,
	}
}

// Send posts the exact configured payload to the mail gateway.
func (c *Client) Send(ctx context.Context) error {
	if c == nil {
		return errors.New("mail client is nil")
	}
	if strings.TrimSpace(c.Endpoint) == "" {
		return errors.New("mail endpoint not configured")
	}
	if strings.TrimSpace(c.APIKey) == "" {
		return errors.New("mail api key not configured")
	}
	body := requestBody{
		DocType: c.Payload.DocType,
		JSONPayload: jsonPayload{
			SequenceNumber:  c.Payload.JSONPayload.SequenceNumber,
			MatchAccount:    c.Payload.JSONPayload.MatchAccount,
			ToEmailAddress:  c.Payload.JSONPayload.ToEmailAddress,
			StatementDate:   c.Payload.JSONPayload.StatementDate,
			FileName:        c.Payload.JSONPayload.FileName,
			CustomerName:    c.Payload.JSONPayload.CustomerName,
			SchemeName:      c.Payload.JSONPayload.SchemeName,
			OneTimePassword: c.Payload.JSONPayload.OneTimePassword,
		},
	}
	payloadBytes, err := json.Marshal(body)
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
		if (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500) && attempt < attempts && ctx.Err() == nil {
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
