package main

import (
	"reflect"
	"testing"

	"jira-automation/internal/config"
)

func TestResolveUATScopeModes(t *testing.T) {
	t.Run("my issues uses quick filter 95 and skips hidden", func(t *testing.T) {
		cfg := config.Default()
		cfg.UAT.Scope.Mode = config.UATScopeModeMyIssues
		cfg.UAT.Scope.QuickFilters.OnlyMyIssues = "95"
		cfg.UAT.Scope.User.AccountID = "12345"
		cfg.UAT.Scope.User.DisplayName = "Test User"
		cfg.UAT.Scope.ProjectKey = "MRW"
		cfg.UAT.Scope.IssueTypes = []string{"Story"}

		scope, qf := resolveUATScope(cfg)
		if qf != "95" {
			t.Fatalf("activeQuickFilters = %q, want 95", qf)
		}
		if !scope.OnlyMyIssues || !scope.ActiveQuickFilter {
			t.Fatalf("onlyMyIssues=%v activeQuickFilter=%v", scope.OnlyMyIssues, scope.ActiveQuickFilter)
		}
		if scope.UserAccountID != "12345" || scope.UserDisplayName != "Test User" ||
			scope.ProjectKey != "MRW" || !reflect.DeepEqual(scope.IssueTypes, []string{"Story"}) {
			t.Fatalf("unexpected scope: %+v", scope)
		}
	})

	t.Run("my issues falls back to raw active quick filter", func(t *testing.T) {
		cfg := config.Default()
		cfg.UAT.Scope.Mode = config.UATScopeModeMyIssues
		cfg.UAT.Scope.QuickFilters.OnlyMyIssues = ""
		cfg.UAT.ActiveQuickFilters = "95"

		scope, qf := resolveUATScope(cfg)
		if qf != "95" || !scope.ActiveQuickFilter || !scope.OnlyMyIssues {
			t.Fatalf("qf=%q scope=%+v", qf, scope)
		}
	})

	t.Run("manager uses full board and clears residual my-issues scope", func(t *testing.T) {
		cfg := config.Default()
		cfg.UAT.Scope.Mode = config.UATScopeModeManager
		cfg.UAT.Scope.User.AccountID = "12345"
		cfg.UAT.Scope.User.DisplayName = "Test User"
		cfg.UAT.Scope.User.OnlyMyIssues = true
		cfg.UAT.Scope.QuickFilters.OnlyMyIssues = "95"
		cfg.UAT.ActiveQuickFilters = "95"
		cfg.UAT.Scope.DeliveryTeams = []string{"MF New", "MF Legacy"}
		cfg.UAT.Scope.ProjectKey = "MRW"
		cfg.UAT.Scope.RequestCategories = []string{"Technical Improvements"}

		scope, qf := resolveUATScope(cfg)
		if qf != "" {
			t.Fatalf("activeQuickFilters = %q, want empty", qf)
		}
		if scope.OnlyMyIssues || scope.ActiveQuickFilter {
			t.Fatalf("flags should be false: %+v", scope)
		}
		if scope.UserAccountID != "" || scope.UserDisplayName != "" {
			t.Fatalf("residual my-issues user scope should be cleared: %+v", scope)
		}
		if !reflect.DeepEqual(scope.DeliveryTeams, []string{"MF New", "MF Legacy"}) {
			t.Fatalf("delivery teams = %v", scope.DeliveryTeams)
		}
		if scope.ProjectKey != "MRW" || len(scope.RequestCategories) != 1 {
			t.Fatalf("explicit filters were not preserved: %+v", scope)
		}
	})

	t.Run("mf new filters delivery team and clears quick filter", func(t *testing.T) {
		cfg := config.Default()
		cfg.UAT.Scope.Mode = config.UATScopeModeMFNew
		cfg.UAT.Scope.User.AccountID = "12345"
		cfg.UAT.Scope.User.DisplayName = "Test User"
		cfg.UAT.Scope.User.OnlyMyIssues = true
		cfg.UAT.Scope.QuickFilters.OnlyMyIssues = "95"
		cfg.UAT.ActiveQuickFilters = "95"
		cfg.UAT.Scope.DeliveryTeams = []string{"MF New"}
		cfg.UAT.Scope.ProjectKey = "MRW"

		scope, qf := resolveUATScope(cfg)
		if qf != "" {
			t.Fatalf("activeQuickFilters = %q, want empty", qf)
		}
		if scope.OnlyMyIssues || scope.ActiveQuickFilter {
			t.Fatalf("flags should be false: %+v", scope)
		}
		if scope.UserAccountID != "" || scope.UserDisplayName != "" {
			t.Fatalf("residual my-issues user scope should be cleared: %+v", scope)
		}
		if !reflect.DeepEqual(scope.DeliveryTeams, []string{"MF New"}) {
			t.Fatalf("delivery teams = %v", scope.DeliveryTeams)
		}
		if scope.ProjectKey != "MRW" {
			t.Fatalf("project key = %q", scope.ProjectKey)
		}
	})

	t.Run("mf legacy filters aliased MF and preserves immutability", func(t *testing.T) {
		cfg := config.Default()
		cfg.UAT.Scope.Mode = config.UATScopeModeMFLegacy
		cfg.UAT.Scope.QuickFilters.OnlyMyIssues = "95"
		cfg.UAT.Scope.User.AccountID = "12345"
		cfg.UAT.Scope.User.DisplayName = "Test User"
		cfg.UAT.Scope.DeliveryTeamAliases = map[string]string{"Other": "Label"}

		scope, qf := resolveUATScope(cfg)
		if qf != "" {
			t.Fatalf("activeQuickFilters = %q, want empty", qf)
		}
		if scope.UserAccountID != "" || scope.UserDisplayName != "" {
			t.Fatalf("residual my-issues user scope should be cleared: %+v", scope)
		}
		if !reflect.DeepEqual(scope.DeliveryTeams, []string{"MF Legacy"}) {
			t.Fatalf("delivery teams = %v", scope.DeliveryTeams)
		}
		if scope.DeliveryTeamAliases["MF"] != "MF Legacy" || scope.DeliveryTeamAliases["Other"] != "Label" {
			t.Fatalf("aliases = %v", scope.DeliveryTeamAliases)
		}
		if _, exists := cfg.UAT.Scope.DeliveryTeamAliases["MF"]; exists {
			t.Fatal("resolveUATScope mutated config aliases")
		}
	})

	t.Run("my issues prefers scoped quick filter over raw fallback", func(t *testing.T) {
		cfg := config.Default()
		cfg.UAT.Scope.Mode = config.UATScopeModeMyIssues
		cfg.UAT.Scope.QuickFilters.OnlyMyIssues = "95"
		cfg.UAT.ActiveQuickFilters = "other"

		_, qf := resolveUATScope(cfg)
		if qf != "95" {
			t.Fatalf("activeQuickFilters = %q, want 95", qf)
		}
	})

	t.Run("mf legacy accepts existing normalized MF alias", func(t *testing.T) {
		cfg := config.Default()
		cfg.UAT.Scope.Mode = config.UATScopeModeMFLegacy
		cfg.UAT.Scope.DeliveryTeamAliases = map[string]string{"mf": "MF Legacy"}

		scope, _ := resolveUATScope(cfg)
		if len(scope.DeliveryTeamAliases) != 1 {
			t.Fatalf("aliases = %v", scope.DeliveryTeamAliases)
		}
	})
}
