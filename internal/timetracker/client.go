package timetracker

import (
	"context"
	"errors"
	"fmt"
	"time"

	"jira-automation/internal/jira"
	"jira-automation/internal/worklog"
)

// Client submits Timetracker worklogs through the configured Jira client.
type Client struct {
	jira *jira.Client
}

// New creates a Client. The Jira client supplies base URL, cookie auth,
// headers, timeout and redirect/HTML-page safety checks.
func New(jiraClient *jira.Client) *Client {
	return &Client{jira: jiraClient}
}

// Save sends one Timetracker payload and returns the bounded response body.
func (c *Client) Save(ctx context.Context, payload Payload) ([]byte, error) {
	if c == nil || c.jira == nil {
		return nil, errors.New("timetracker: jira client is nil")
	}
	body, err := EncodePayload(payload)
	if err != nil {
		return nil, err
	}
	headers := map[string]string{
		"X-Atlassian-Token": "no-check",
	}
	resp, err := c.jira.PostJSON(ctx, SavePath, body, headers)
	if err != nil {
		return nil, fmt.Errorf("timetracker: save worklog: %w", err)
	}
	return resp, nil
}

// SaveSpan builds and sends the payload for e during span.
func (c *Client) SaveSpan(ctx context.Context, e worklog.Entry, span worklog.Span, loc *time.Location) ([]byte, error) {
	payload, err := BuildPayload(e, span, loc)
	if err != nil {
		return nil, err
	}
	return c.Save(ctx, payload)
}
