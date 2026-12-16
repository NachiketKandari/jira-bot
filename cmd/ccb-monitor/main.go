// Command ccb-monitor polls the CCB dashboard and sends a mail when the
// submitted count ahead of the target product reaches configured thresholds.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"jira-automation/internal/auth"
	"jira-automation/internal/ccb"
	"jira-automation/internal/clock"
	"jira-automation/internal/config"
	"jira-automation/internal/jira"
	"jira-automation/internal/mail"
)

func main() {
	cfgPath := flag.String("config", "config.yaml", "path to config.yaml")
	once := flag.Bool("once", false, "poll once, evaluate and exit (useful with cron)")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(ctx, *cfgPath, *once, logger); err != nil {
		logger.Error("ccb-monitor failed", "error", err)
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, cfgPath string, once bool, logger *slog.Logger) error {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		return err
	}
	provider, err := auth.New(cfg.Jira.Auth, clock.RealClock{})
	if err != nil {
		return err
	}
	client := jira.New(jira.Options{
		BaseURL:          cfg.Jira.BaseURL,
		UserID:           cfg.Jira.UserID,
		Timeout:          cfg.Jira.Timeout.Duration(),
		UserAgent:        cfg.Jira.UserAgent,
		MaxResponseBytes: cfg.Jira.MaxResponseBytes,
		Headers:          cfg.Jira.Headers,
		Auth:             provider,
		HTTP:             http.DefaultClient,
		Now:              time.Now,
	})
	mailClient := mail.New(cfg.Mail, http.DefaultClient, time.Now)

	policy := ccb.Policy{
		OrderedProducts:     append([]string(nil), cfg.CCB.OrderedProducts...),
		TargetProduct:       cfg.CCB.TargetProduct,
		ProductAliases:      cfg.CCB.ProductAliases,
		Metric:              cfg.CCB.Metric,
		SubjectPrefix:       cfg.CCB.SubjectPrefix,
		NotifyThresholds:    append([]int(nil), cfg.CCB.NotifyThresholds...),
		MinInterval:         cfg.CCB.Poll.MinInterval.Duration(),
		ErrorBackoffInitial: cfg.CCB.ErrorBackoffInit.Duration(),
		ErrorBackoffMax:     cfg.CCB.ErrorBackoffMax.Duration(),
		RenotifyAfter:       cfg.CCB.RenotifyAfter.Duration(),
		Location:            loc,
	}
	for _, r := range cfg.SortedPollRules() {
		policy.Schedule = append(policy.Schedule, ccb.PollRule{
			MaxRemaining: r.MaxRemaining,
			Interval:     r.Interval.Duration(),
		})
	}

	monitor := &ccb.Monitor{
		Policy: policy,
		Source: &dashboardSource{client: client, cfg: cfg},
		Notifier: &mailNotifier{
			client: mailClient,
			cfg:    cfg,
			now:    time.Now,
		},
		Clock:     clock.RealClock{},
		Sleeper:   clock.RealSleeper{},
		StatePath: cfg.CCB.StateFile,
		Logger:    logger,
		Once:      once,
	}
	return monitor.Run(ctx)
}

type dashboardSource struct {
	client *jira.Client
	cfg    *config.Config
}

func (s *dashboardSource) Fetch(ctx context.Context) ([]byte, error) {
	return s.client.FetchCCBDashboard(ctx, jira.CCBRequest{
		Endpoint:      s.cfg.CCB.DashboardEndpoint,
		FilterID:      s.cfg.CCB.FilterID,
		XStatType:     s.cfg.CCB.XStatType,
		YStatType:     s.cfg.CCB.YStatType,
		SortDirection: s.cfg.CCB.SortDirection,
		SortBy:        s.cfg.CCB.SortBy,
		NumberToShow:  s.cfg.CCB.NumberToShow,
		CacheBuster:   s.cfg.CCB.CacheBuster,
	})
}

type mailNotifier struct {
	client *mail.Client
	cfg    *config.Config
	now    func() time.Time
}

func (n *mailNotifier) Notify(ctx context.Context, subject, body string) error {
	now := n.now()
	return n.client.Send(ctx, mail.Message{
		To:           n.cfg.Mail.ToEmail,
		Subject:      subject,
		Body:         body,
		Date:         now.Format("2006-01-02"),
		Sequence:     now.Format("150405"),
		MatchAccount: n.cfg.CCB.FilterID,
	})
}
