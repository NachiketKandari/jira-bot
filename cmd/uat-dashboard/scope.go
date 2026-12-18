package main

import (
	"strings"

	"jira-automation/internal/config"
	"jira-automation/internal/uat"
)

// resolveUATScope converts configured scope mode and knobs into the concrete
// uat.Scope plus the activeQuickFilters query value for the board request.
func resolveUATScope(cfg *config.Config) (uat.Scope, string) {
	s := cfg.UAT.Scope
	scope := uat.Scope{
		UserAccountID:       s.User.AccountID,
		UserDisplayName:     s.User.DisplayName,
		ProjectKey:          s.ProjectKey,
		IssueTypes:          append([]string(nil), s.IssueTypes...),
		DeliveryTeams:       append([]string(nil), s.DeliveryTeams...),
		DeliveryTeamAliases: cloneAliases(s.DeliveryTeamAliases),
		BusinessFeatures:    append([]string(nil), s.BusinessFeatures...),
		RequestCategories:   append([]string(nil), s.RequestCategories...),
		Products:            append([]string(nil), s.Products...),
	}
	switch config.NormalizeUATScopeMode(s.Mode) {
	case config.UATScopeModeManager:
		// Full board manager view: ignore residual my-issues restrictors but
		// preserve explicit team/category/project/type narrowing.
		scope.OnlyMyIssues = false
		scope.ActiveQuickFilter = false
		scope.FullBoard = true
		scope.UserAccountID = ""
		scope.UserDisplayName = ""
		return scope, ""
	case config.UATScopeModeMyIssues:
		scope.OnlyMyIssues = true
		quickFilter := s.QuickFilters.OnlyMyIssues
		if quickFilter == "" {
			quickFilter = cfg.UAT.ActiveQuickFilters
		}
		scope.ActiveQuickFilter = quickFilter != ""
		return scope, quickFilter
	case config.UATScopeModeMFNew:
		scope.OnlyMyIssues = false
		scope.ActiveQuickFilter = false
		scope.UserAccountID = ""
		scope.UserDisplayName = ""
		scope.DeliveryTeams = []string{"MF New"}
		return scope, ""
	case config.UATScopeModeMFLegacy:
		scope.OnlyMyIssues = false
		scope.ActiveQuickFilter = false
		scope.UserAccountID = ""
		scope.UserDisplayName = ""
		scope.DeliveryTeams = []string{"MF Legacy"}
		scope.DeliveryTeamAliases = withRequiredAlias(scope.DeliveryTeamAliases, "MF", "MF Legacy")
		return scope, ""
	default:
		return scope, ""
	}
}

func cloneAliases(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for raw, label := range in {
		out[raw] = label
	}
	return out
}

func withRequiredAlias(aliases map[string]string, raw, label string) map[string]string {
	out := cloneAliases(aliases)
	key := normalizeAliasKey(raw)
	for existing := range out {
		if normalizeAliasKey(existing) == key {
			return out
		}
	}
	out[raw] = label
	return out
}

func normalizeAliasKey(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(s)), " "))
}
