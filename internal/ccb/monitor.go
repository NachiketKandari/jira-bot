package ccb

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sort"
	"strings"
	"time"

	"jira-automation/internal/config"
)

// Source fetches the raw CCB dashboard response.
type Source interface {
	Fetch(ctx context.Context) ([]byte, error)
}

// Notifier sends one notification message.
type Notifier interface {
	Notify(ctx context.Context, subject, body string) error
}

// Clock supplies the current time.
type Clock interface {
	Now() time.Time
}

// Sleeper waits for a duration or until the context is canceled.
type Sleeper interface {
	Sleep(ctx context.Context, d time.Duration) error
}

// Monitor polls the CCB dashboard and sends threshold notifications.
type Monitor struct {
	Policy    Policy
	Source    Source
	Notifier  Notifier
	Clock     Clock
	Sleeper   Sleeper
	StatePath string
	Logger    *slog.Logger
	Once      bool
}

// Run runs the monitor loop, or a single tick when Once is set.
func (m *Monitor) Run(ctx context.Context) error {
	if m.Source == nil {
		return errors.New("ccb monitor: source is nil")
	}
	if m.Clock == nil {
		return errors.New("ccb monitor: clock is nil")
	}
	if m.Policy.MinInterval <= 0 {
		return fmt.Errorf("ccb monitor: min interval must be positive, got %s", m.Policy.MinInterval)
	}
	if !m.Once && m.Sleeper == nil {
		return errors.New("ccb monitor: sleeper is nil")
	}
	loc := m.Policy.Location
	if loc == nil {
		loc = time.Local
	}
	logger := m.Logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}

	st, err := loadState(m.StatePath)
	if err != nil {
		return err
	}

	for {
		if ctx.Err() != nil {
			return nil
		}
		now := m.Clock.Now()
		today := now.In(loc).Format("2006-01-02")
		newCycle := st.CycleDate != today
		notified := st.Notified
		if notified == nil {
			notified = map[int]time.Time{}
		}
		if newCycle {
			notified = map[int]time.Time{}
		}

		data, err := m.Source.Fetch(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			if ferr := m.handleFailure(ctx, &st, now, loc, logger, fmt.Errorf("fetch dashboard: %w", err)); ferr != nil {
				return ferr
			}
			continue
		}
		dash, err := ParseDashboard(data)
		if err != nil {
			if ferr := m.handleFailure(ctx, &st, now, loc, logger, fmt.Errorf("parse dashboard: %w", err)); ferr != nil {
				return ferr
			}
			continue
		}
		ev, err := Evaluate(dash, m.Policy)
		if err != nil {
			return fmt.Errorf("evaluate dashboard: %w", err)
		}
		notificationKey := ev.Mode + "|" + ev.WatchProduct
		previousKey := st.NotificationKey
		if previousKey == "" {
			// State written before notification_key existed was ordered_list mode.
			previousKey = config.CCBModeOrderedList + "|"
		}
		if previousKey != notificationKey {
			notified = map[int]time.Time{}
		}

		thresholds := uniqueSortedThresholds(m.Policy.NotifyThresholds)
		var qualifying []int
		for _, t := range thresholds {
			if ev.Remaining > t {
				delete(notified, t)
				continue
			}
			notifiedAt, ok := notified[t]
			if !ok || (m.Policy.RenotifyAfter > 0 && now.Sub(notifiedAt) >= m.Policy.RenotifyAfter) {
				qualifying = append(qualifying, t)
			}
		}

		if len(qualifying) > 0 {
			if m.Notifier == nil {
				return errors.New("ccb monitor: notifier is nil")
			}
			subject, body := formatNotification(ev, m.Policy, qualifying, now.In(loc))
			if nerr := m.Notifier.Notify(ctx, subject, body); nerr != nil {
				if ctx.Err() != nil {
					return nil
				}
				logger.Error("ccb notification failed", "error", nerr, "remaining", ev.Remaining)
				st.Notified = notified
				st.CycleDate = today
				st.NotificationKey = notificationKey
				st.LastFetchedAt = now
				rem := ev.Remaining
				st.LastRemaining = &rem
				st.ConsecutiveFailures++
				if serr := saveState(m.StatePath, st); serr != nil {
					logger.Error("ccb save state failed", "error", serr)
					if m.Once {
						return serr
					}
				}
				if m.Once {
					return fmt.Errorf("notify: %w", nerr)
				}
				if ferr := m.sleepBackoff(ctx, &st, logger); ferr != nil {
					return ferr
				}
				continue
			}
			for _, t := range qualifying {
				notified[t] = now
			}
			logger.Info("ccb notification sent", "remaining", ev.Remaining, "thresholds", qualifying)
		}

		st.CycleDate = today
		st.NotificationKey = notificationKey
		st.Notified = notified
		st.LastFetchedAt = now
		rem := ev.Remaining
		st.LastRemaining = &rem
		st.ConsecutiveFailures = 0
		if serr := saveState(m.StatePath, st); serr != nil {
			logger.Error("ccb save state failed", "error", serr)
			if m.Once {
				return serr
			}
		}
		logger.Info("ccb tick complete", "remaining", ev.Remaining, "at_target", ev.AtTarget, "products", len(ev.Products))
		if m.Once {
			return nil
		}
		delay := NextInterval(ev.Remaining, m.Policy.Schedule, m.Policy.MinInterval)
		if err := m.Sleeper.Sleep(ctx, delay); err != nil {
			if ctx.Err() != nil || errors.Is(err, context.Canceled) {
				return nil
			}
			return err
		}
	}
}

func (m *Monitor) handleFailure(ctx context.Context, st *State, now time.Time, loc *time.Location, logger *slog.Logger, cause error) error {
	_ = now
	_ = loc
	st.ConsecutiveFailures++
	logger.Error("ccb poll failed", "error", cause, "consecutive_failures", st.ConsecutiveFailures)
	if err := saveState(m.StatePath, *st); err != nil {
		logger.Error("ccb save state failed", "error", err)
	}
	if m.Once {
		return cause
	}
	return m.sleepBackoff(ctx, st, logger)
}

func (m *Monitor) sleepBackoff(ctx context.Context, st *State, logger *slog.Logger) error {
	delay := backoffDelay(st.ConsecutiveFailures, m.Policy)
	logger.Info("ccb sleeping before retry", "delay", delay, "failures", st.ConsecutiveFailures)
	if err := m.Sleeper.Sleep(ctx, delay); err != nil {
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			return nil
		}
		return err
	}
	return nil
}

func backoffDelay(failures int, p Policy) time.Duration {
	if failures < 1 {
		failures = 1
	}
	base := p.ErrorBackoffInitial
	if base <= 0 {
		base = time.Second
	}
	maxBackoff := p.ErrorBackoffMax
	if maxBackoff <= 0 {
		maxBackoff = base
	}
	d := base
	for i := 1; i < failures; i++ {
		if d >= maxBackoff || d > maxBackoff/2 {
			d = maxBackoff
			break
		}
		d *= 2
	}
	if d > maxBackoff {
		d = maxBackoff
	}
	if d < p.MinInterval {
		d = p.MinInterval
	}
	if d <= 0 {
		d = time.Second
	}
	return d
}

func uniqueSortedThresholds(thresholds []int) []int {
	seen := map[int]bool{}
	out := make([]int, 0, len(thresholds))
	for _, t := range thresholds {
		if seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	sort.Ints(out)
	return out
}

func formatNotification(ev Evaluation, p Policy, thresholds []int, now time.Time) (subject, body string) {
	word := metricWord(p.Metric)
	prefix := strings.TrimSpace(p.SubjectPrefix)
	if prefix == "" {
		prefix = "[Alert]"
	}
	if ev.Mode == config.CCBModePredecessor && ev.WatchProduct != "" {
		subject = fmt.Sprintf("%s %s: %d %s away from %s", prefix, ev.WatchProduct, ev.Remaining, word, ev.Target)
	} else {
		subject = fmt.Sprintf("%s %d %s away from %s", prefix, ev.Remaining, word, ev.Target)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Approval status update\n")
	fmt.Fprintf(&b, "Target: %s\n", ev.Target)
	if ev.Mode == config.CCBModePredecessor && ev.WatchProduct != "" {
		fmt.Fprintf(&b, "Watched product: %s\n", ev.WatchProduct)
		fmt.Fprintf(&b, "Mode: predecessor\n")
	}
	fmt.Fprintf(&b, "Remaining: %d %s away\n", ev.Remaining, word)
	fmt.Fprintf(&b, "Metric: %s\n", p.Metric)
	fmt.Fprintf(&b, "Threshold(s) reached: %s\n", joinInts(thresholds))
	fmt.Fprintf(&b, "Timestamp: %s\n", now.Format(time.RFC3339))
	b.WriteString("\n")
	fmt.Fprintf(&b, "%-28s %9s %10s %7s %9s\n", "Product", "Approved", "Submitted", "Total", "Distance")
	targetIdx := -1
	for i, st := range ev.Products {
		if sameProduct(st.Name, ev.Target) {
			targetIdx = i
			break
		}
	}
	for i, st := range ev.Products {
		dist := targetIdx - i
		if !st.Present {
			fmt.Fprintf(&b, "%-28s %9s %10s %7s %9d\n", st.Name, "-", "-", "-", dist)
			continue
		}
		fmt.Fprintf(&b, "%-28s %9d %10d %7d %9d\n", st.Name, st.Approved, st.Submitted, st.Total, dist)
	}
	b.WriteString("\nDistance is positions ahead of target (negative = behind).\n")
	if len(ev.Warnings) > 0 {
		b.WriteString("Warnings:\n")
		for _, w := range ev.Warnings {
			fmt.Fprintf(&b, "- %s\n", w)
		}
	}
	return subject, b.String()
}

func sameProduct(a, b string) bool {
	na, nb := normalizeKey(a), normalizeKey(b)
	return na != "" && na == nb
}

func normalizeKey(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "-", " ")
	s = strings.ReplaceAll(s, "_", " ")
	return strings.Join(strings.Fields(s), " ")
}

func metricWord(metric string) string {
	switch strings.ToLower(strings.TrimSpace(metric)) {
	case "total":
		return "total"
	case "approved_plus_submitted":
		return "approved+submitted"
	default:
		return "submitted"
	}
}

func joinInts(vals []int) string {
	parts := make([]string, len(vals))
	for i, v := range vals {
		parts[i] = fmt.Sprintf("%d", v)
	}
	return strings.Join(parts, ", ")
}
