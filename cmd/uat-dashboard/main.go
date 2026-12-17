// Command uat-dashboard runs the daily MRW UAT check once and writes a
// self-contained HTML dashboard.
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"jira-automation/internal/auth"
	"jira-automation/internal/config"
	"jira-automation/internal/jira"
	"jira-automation/internal/report"
	"jira-automation/internal/uat"
)

func main() {
	cfgPath := flag.String("config", "config.yaml", "path to config.yaml")
	output := flag.String("output", "", "override uat.output_path")
	nowFlag := flag.String("now", "", "override current time (RFC3339) for testing")
	flag.Parse()

	if err := run(*cfgPath, *output, *nowFlag); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(cfgPath, outputOverride, nowFlag string) error {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		return err
	}
	now := time.Now()
	if nowFlag != "" {
		now, err = time.Parse(time.RFC3339, nowFlag)
		if err != nil {
			return fmt.Errorf("parse -now: %w", err)
		}
	}

	provider, err := auth.New(cfg.Jira.Auth)
	if err != nil {
		return err
	}
	userID := cfg.Jira.UserID
	if userID == "" {
		userID = cfg.UAT.Scope.User.AccountID
	}
	client := jira.New(jira.Options{
		BaseURL:          cfg.Jira.BaseURL,
		UserID:           userID,
		Timeout:          cfg.Jira.Timeout.Duration(),
		UserAgent:        cfg.Jira.UserAgent,
		MaxResponseBytes: cfg.Jira.MaxResponseBytes,
		Headers:          cfg.Jira.Headers,
		Auth:             provider,
		HTTP:             http.DefaultClient,
		Now:              time.Now,
	})
	activeQuickFilters := cfg.UAT.ActiveQuickFilters
	if cfg.UAT.Scope.User.OnlyMyIssues && cfg.UAT.Scope.QuickFilters.OnlyMyIssues != "" {
		activeQuickFilters = cfg.UAT.Scope.QuickFilters.OnlyMyIssues
	}
	src := &jiraSource{client: client, cfg: cfg, activeQuickFilters: activeQuickFilters}
	scope := uat.Scope{
		UserAccountID:       cfg.UAT.Scope.User.AccountID,
		UserDisplayName:     cfg.UAT.Scope.User.DisplayName,
		OnlyMyIssues:        cfg.UAT.Scope.User.OnlyMyIssues,
		ActiveQuickFilter:   activeQuickFilters != "",
		ProjectKey:          cfg.UAT.Scope.ProjectKey,
		IssueTypes:          append([]string(nil), cfg.UAT.Scope.IssueTypes...),
		DeliveryTeams:       append([]string(nil), cfg.UAT.Scope.DeliveryTeams...),
		DeliveryTeamAliases: cfg.UAT.Scope.DeliveryTeamAliases,
		BusinessFeatures:    append([]string(nil), cfg.UAT.Scope.BusinessFeatures...),
		RequestCategories:   append([]string(nil), cfg.UAT.Scope.RequestCategories...),
		Products:            append([]string(nil), cfg.UAT.Scope.Products...),
	}

	rep, err := uat.Build(context.Background(), src, uat.Options{
		Now:                  now,
		Location:             loc,
		BaseURL:              cfg.Jira.BaseURL,
		InDevelopmentStatus:  cfg.UAT.Statuses.InDevelopment,
		InfoSecStatus:        cfg.UAT.Statuses.InfoSec,
		UATSignOffStatus:     cfg.UAT.Statuses.UATSignOff,
		PlannedField:         cfg.UAT.Fields.PlannedUAT,
		AmendedField:         cfg.UAT.Fields.AmendedUAT,
		InfoSecField:         cfg.UAT.Fields.InfoSecStatus,
		ActualUATField:       cfg.UAT.Fields.ActualUAT,
		DeliveryTeamField:    cfg.UAT.Fields.DeliveryTeam,
		BusinessFeatureField: cfg.UAT.Fields.BusinessFeature,
		RequestCategoryField: cfg.UAT.Fields.RequestCategory,
		ProductField:         cfg.UAT.Fields.Product,
		Scope:                scope,
		WeekendLookahead:     cfg.UAT.WeekendLookahead,
		ReportTitle:          cfg.UAT.ReportTitle,
		FetchConcurrency:     cfg.UAT.FetchConcurrency,
		IssueLimit:           cfg.UAT.IssueLimit,
	})
	if err != nil {
		return err
	}

	outPath := cfg.UAT.OutputPath
	if outputOverride != "" {
		outPath = outputOverride
	}
	if err := report.Write(outPath, rep); err != nil {
		return err
	}

	fmt.Printf("UAT dashboard: %s\n", outPath)
	fmt.Printf("today: %s; window: %s\n", rep.Today, rep.WindowLabel)
	fmt.Printf("in development: %d; UAT miss: %d; due today: %d; window: %d; no date: %d\n",
		rep.Counts.InDevelopment, rep.Counts.UATMiss, rep.Counts.DueToday, rep.Counts.UATWindow, rep.Counts.NoUATDate)
	fmt.Printf("infosec: %d; UAT sign-off: %d; fetch failures: %d\n",
		rep.Counts.InfoSec, rep.Counts.UATSignOff, rep.Counts.FetchFailed)
	for _, w := range rep.Warnings {
		fmt.Println("warning:", w)
	}
	return nil
}

type jiraSource struct {
	client             *jira.Client
	cfg                *config.Config
	activeQuickFilters string
}

func (s *jiraSource) FetchBoard(ctx context.Context) ([]byte, error) {
	return s.client.FetchBoard(ctx, jira.BoardRequest{
		Endpoint:           s.cfg.UAT.BoardEndpoint,
		RapidViewID:        s.cfg.UAT.RapidViewID,
		SelectedProjectKey: s.cfg.UAT.SelectedProjectKey,
		ActiveQuickFilters: s.activeQuickFilters,
		IssueLimit:         s.cfg.UAT.IssueLimit,
		CacheBuster:        s.cfg.UAT.CacheBuster,
	})
}

func (s *jiraSource) FetchIssue(ctx context.Context, key string) ([]byte, error) {
	return s.client.FetchIssue(ctx, jira.IssueRequest{
		Endpoint:    s.cfg.UAT.IssueEndpoint,
		IssueKey:    key,
		CacheBuster: s.cfg.UAT.CacheBuster,
	})
}
