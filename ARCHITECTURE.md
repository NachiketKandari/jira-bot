# Jira Automation — Architecture & Design

**Scope:** Go application with three CLI entrypoints:

1. `ccb-monitor` — polls the CCB approval dashboard and sends deduplicated mail notifications.
2. `uat-dashboard` — generates the daily MRW UAT HTML dashboard.
3. `jiralog` — logs one pasted worklog item to Jira Timetracker (extracted from `jiralogger-go`).

**Source material:** sanitized capture of Jira/gateway traffic. No live Jira or mail requests are made during development or tests.

---

## 1. Goals, constraints and non-goals

- Go standard library plus `gopkg.in/yaml.v3`; no web framework, Jira SDK or HTML parser dependency.
- All environment-specific settings live in `config.yaml`. The tracked file ships with safe empty placeholders for credentials, personal identifiers and mail payload values; real secrets must stay out of commits.
- The CCB monitor and UAT dashboard call Jira with HTTP `GET`; the extracted Timetracker worklog package uses HTTP `POST` for `/rest/jttp-rest/latest/timetracker-resource/save`. Mail still uses the configured gateway `POST`.
- Jira authentication is cookie-first (`jira.auth.cookie`). The existing CCB/UAT commands use cookie auth only. `jiralog` reuses cookie auth when configured and otherwise falls back to a saved token (`internal/tokenstore`: Windows DPAPI, 0600 file elsewhere) sent as an `Authorization` header via `internal/auth.TokenProvider` (Bearer, or Basic with `-email`). There is no refresh flow.
- Tests are hermetic and offline: HTTP, clock and filesystem side effects use injected fakes and sanitized fixtures. No test makes a live network request.
- UAT dashboard: one board GET, then per-issue `AjaxIssueAction` GETs for every scoped issue across all workflow statuses so the manager view has full developer, team, date, priority and InfoSec details.

---

## 2. Package layout

```text
.
  API_CONTRACT.md            # captured endpoint/response contract
  ARCHITECTURE.md            # this document
  LOGIC_DESIGN.md            # current business rules
  README.md
  config.yaml                # tracked config with empty placeholders for secrets
  cmd/
    ccb-monitor/main.go
    uat-dashboard/main.go
    jiralog/main.go          # paste one worklog item and log it
  internal/
    atomicfile/              # temp file + sync + rename writer
    auth/                    # Cookie header provider
    ccb/                     # dashboard parser, policy/evaluator, monitor state/loop
    clock/                   # clock and sleeper abstractions
    config/                  # strict YAML loading, defaults, normalization, validation
    jira/                    # Jira HTTP client and request builders
    mail/                    # configured mail gateway POST client
    report/                  # self-contained HTML template and writer
    timetracker/             # Timetracker payload/client and one-item orchestration
    tokenstore/              # saved-token store (Windows DPAPI / 0600 file)
    uat/                     # board/issue parsing, scope/date/report model
    worklog/                 # parser, scheduler, ledger
  internal/testdata/         # sanitized fixtures (no secrets)
  out/                       # runtime dashboard output (gitignored)
  state/                     # runtime CCB state (gitignored)
```

| Package | Responsibility |
|---|---|
| `internal/config` | Strict YAML decode (`KnownFields`), defaults, whitespace normalization, validation, relative path resolution. |
| `internal/auth` | `Provider.Apply(req)` sets `Cookie` from `jira.auth.cookie` verbatim; `TokenProvider.Apply(req)` sets `Authorization` (Bearer or Basic) as the optional fallback; returns `ErrNotConfigured` when empty; never logs values. |
| `internal/tokenstore` | Stores an optional token: Windows user-scoped DPAPI `token.dpapi` with legacy `token.txt` fallback and cleanup after save; 0600 file under user config directory elsewhere; bounded reads and atomic writes. |
| `internal/jira` | Resolves base URL + endpoint, builds GET/POST requests, applies cookie auth, caps response size, refuses redirects by default, detects HTML login pages (`ErrLoginPage`), sanitizes error snippets, maps 401/403 to `ErrUnauthorized`. |
| `internal/worklog` | Parses worklog lines/durations, validates dates/issues/types, schedules spans from 09:00 with a 13:30–14:30 lunch split (rejecting midnight overflow), and maintains the `logged.txt` ledger. |
| `internal/timetracker` | Builds plugin-specific Timetracker save payloads (noon epoch millis, 12-hour times, duration `HH:MM`) and posts them through `jira.Client.PostJSON`; `PlanItem`/`LogItem` handle one pasted worklog item end to end. |
| `internal/ccb` | Parses gadget JSON, evaluates ordered products/target/remaining metric, formats notification, persists per-threshold notification state, selects poll/backoff delays. |
| `internal/uat` | Parses GreenHopper board JSON, resolves statuses/types/projects/extra fields, applies `uat.scope`, parses per-issue HTML fields/dates, computes report sections and lookahead windows. |
| `internal/report` | Renders `uat.Report` via `html/template` (auto-escaping) and writes atomically. |
| `internal/mail` | Posts the configured `mail.payload` shape (`docType` + 8 `jsonPayload` fields) with only `x-api-key` and `Content-Type: application/json`; bounded retries. |
| `internal/clock` | `Clock.Now` and `Sleeper.Sleep` abstractions used by the monitor. |
| `internal/atomicfile` | Atomic write helper shared by state/report writers. |

---

## 3. Configuration (`config.yaml`)

### 3.1 Loading and validation

- `config.Load(path)` reads YAML with `yaml.Decoder.KnownFields(true)` over `Default()`, so omitted keys keep documented defaults and unknown keys fail fast.
- Operator-supplied strings, slices and alias map keys/values are trimmed after decode; credentials (`jira.auth.cookie`, `mail.api_key`) and captured payload values are left untouched.
- Durations use `config.Duration` and `time.ParseDuration` strings (`"30s"`, `"15m"`).
- Relative paths (`state/...`, `out/...`) resolve against the directory containing the config file.
- `Validate()` checks:
  - valid IANA timezone and absolute `http(s)` `jira.base_url`; positive timeouts and valid backoff durations;
  - `ccb.filter_id` is `filter-<positive integer>`; `ccb.y_stat_type` is `customfield_<positive integer>`; non-empty `x_stat_type`;
  - `ccb.mode` is `ordered_list` or `predecessor` (case/space/hyphen variants normalized); omitting mode with `predecessor_product` implies predecessor; explicit `ordered_list` with `predecessor_product` is rejected; `ccb.ordered_products` non-empty, no normalized duplicates, contains `ccb.target_product`; predecessor mode requires an eligible product ahead of the target (explicit `ccb.predecessor_product` must appear before target in the list); valid metric (`submitted`, `total`, `approved_plus_submitted`); non-empty non-negative thresholds; non-empty poll schedule with intervals >= `min_interval`;
  - UAT endpoints/project key/status names/output path present; positive `rapid_view_id`/`issue_limit`; `fetch_concurrency` 1..32;
  - required UAT field ids (`planned_uat`, `amended_uat`, `infosec_status`) and any configured optional field ids are `customfield_<positive integer>`;
  - `uat.scope.mode` is one of `manager`, `my_issues`, `mf_new`, `mf_legacy` (case/space/hyphen variants normalized); `my_issues` requires `scope.quick_filters.only_my_issues`, `scope.user.account_id` or raw `active_quick_filters`, and requires `account_id` when `user.display_name` is set; `mf_new`/`mf_legacy` require `uat.fields.delivery_team` and reject conflicting `scope.delivery_team` or `MF` alias labels; manager/MF modes ignore residual user scope during validation and runtime;
  - scope list entries are non-empty; delivery-team alias keys/values are non-empty and unique after case/whitespace normalization; dimension filters require their corresponding UAT field id;
  - mail timeout positive and retries >= 0.

### 3.2 Schema and defaults

#### Top-level / Jira

| Key | Default | Meaning |
|---|---|---|
| `timezone` | `Asia/Kolkata` | Timezone for "today", lookahead and timestamps. |
| `jira.base_url` | `https://tracker.example.invalid` | Jira origin. |
| `jira.user_id` | `""` | Sent as `x-ausername` when non-empty. UAT falls back to `uat.scope.user.account_id`. |
| `jira.timeout` | `20s` | Per-request timeout. |
| `jira.user_agent` | `automation/1.0` | User-Agent header. |
| `jira.max_response_bytes` | `10485760` | Response body cap. |
| `jira.headers` | `{X-Requested-With: XMLHttpRequest}` | Extra headers; do not put secrets here. |
| `jira.auth.cookie` | `""` | Full browser Cookie header, sent verbatim. Primary auth mechanism; `jiralog` may fall back to a saved token in `internal/tokenstore` when empty. |

#### CCB

| Key | Default | Meaning |
|---|---|---|
| `ccb.dashboard_endpoint` | `/rest/gadget/1.0/twodimensionalfilterstats/generate` | Gadget stats endpoint. |
| `ccb.filter_id` | `filter-15046` | Saved filter id. |
| `ccb.x_stat_type` | `statuses` | X-axis (`xstattype`). |
| `ccb.y_stat_type` | `customfield_11423` | Y-axis Product field (`ystattype`). |
| `ccb.sort_direction` / `sort_by` / `number_to_show` | `desc` / `total` / `50` | Gadget query parameters. |
| `ccb.cache_buster` | `true` | Append `_=<epoch millis>`. |
| `ccb.mode` | `ordered_list` | `ordered_list` sums all products ahead of target; `predecessor` watches only the immediate product ahead (or `predecessor_product`). |
| `ccb.predecessor_product` | `""` | Optional explicit product for predecessor mode; must appear before target in `ordered_products`; empty uses the immediate predecessor. Setting it while omitting `ccb.mode` implies `predecessor`; combining it with explicit `ordered_list` is rejected. |
| `ccb.ordered_products` | `Product A`, `Product B`, `Target Product` | Configured approval order, earliest first; edit for the environment. |
| `ccb.target_product` | `Target Product` | Target product in `ordered_products`. |
| `ccb.product_aliases` | `{}` | Optional map raw dashboard product label -> configured product name. |
| `ccb.metric` | `submitted` | Count used for products ahead of target (`submitted`, `total`, or `approved_plus_submitted`). |
| `ccb.subject_prefix` | `[Alert]` | Notification subject prefix. |
| `ccb.notify_thresholds` | `[3]` | Notify once per threshold when remaining <= threshold. |
| `ccb.poll.min_interval` | `1m` | Floor for normal/backoff polling. |
| `ccb.poll.schedule` | 0->1m, 3->2m, 6->15m, 12->30m, 1e6->1h | First rule with `max_remaining >= remaining` wins. |
| `ccb.error_backoff_initial` / `error_backoff_max` | `1m` / `15m` | Exponential backoff cap for errors. |
| `ccb.renotify_after` | `4h` | Re-send same threshold after this interval; 0 disables periodic resend. |
| `ccb.state_file` | `state/ccb-monitor.json` | Dedupe/state persistence. |

#### Mail

`mail.endpoint`, `mail.api_key`, `mail.timeout` (15s), `mail.retries` (2), and `mail.payload`:
`docType` plus eight string fields under `jsonPayload`: `sequenceNumber`, `matchAccount`, `toEmailAddress`, `statementDate`, `fileName`, `customerName`, `schemeName`, `oneTimePassword`. Shipped config keeps these empty; operator supplies values locally.

#### UAT

| Key | Default | Meaning |
|---|---|---|
| `uat.board_endpoint` | `/rest/greenhopper/1.0/xboard/plan/backlog/data.json` | GreenHopper backlog data endpoint. |
| `uat.rapid_view_id` | `88` | `rapidViewId`. |
| `uat.selected_project_key` | `MRW` | `selectedProjectKey`. |
| `uat.active_quick_filters` | `""` | Raw `activeQuickFilters` override; empty omits param. |
| `uat.issue_limit` | `1000` | `issueLimit` query value; board response warns when returned issue count >= limit. |
| `uat.cache_buster` | `true` | Append `_=<epoch millis>`. |
| `uat.issue_endpoint` | `/secure/AjaxIssueAction!default.jspa` | Per-issue details endpoint. |
| `uat.statuses.in_development` / `infosec` / `uat_sign_off` | `In Development` / `InfoSec` / `UAT Sign-Off` | Configured status names matched from `entityData.statuses`. |
| `uat.fields.planned_uat` | `customfield_10415` | Planned UAT Date. |
| `uat.fields.amended_uat` | `customfield_10416` | Amended UAT Date. |
| `uat.fields.infosec_status` | `customfield_10435` | InfoSec Status. |
| `uat.fields.actual_uat` | `customfield_10420` | Actual UAT Date (parsed and displayed in all sections). |
| `uat.fields.infosec_signoff_date` | `""` | Optional Jira date field id for InfoSec Sign-Off Date (not present on captured issue screen). |
| `uat.fields.delivery_team` | `customfield_10401` | Delivery Team. |
| `uat.fields.business_feature` | `customfield_10338` | Business Feature. |
| `uat.fields.request_category` | `customfield_10409` | Request Category. |
| `uat.fields.product` | `""` | Optional Product field if present on MRW issues (not in captured issue screen). |
| `uat.fields.planned_dev_effort` / `planned_qa_effort` / `total_effort` | `customfield_10411` / `customfield_10412` / `customfield_10500` | Planned dev/QA/total effort values (hours/units); total falls back to dev+QA when empty. |
| `uat.fields.actual_effort` | `""` | Optional actual/done effort field id; when empty, Done Hours falls back to timetrackingmodule `tt_single_values_spent` (Time Spent). |
| `uat.fields.sprint` | `customfield_10109` | Jira Sprint field, combined with board `sprints` metadata and `issuesIds` for the Sprint Calendar and sprint-wise filtering. |
| `uat.scope.mode` | `manager` | Ticket scope: `manager` (full board, all teams/statuses, no quick filter), `my_issues` (quick filter + hidden skip), `mf_new` (`MF New`), or `mf_legacy` (`MF Legacy` via raw `MF` alias). |
| `uat.scope.user.account_id` | `""` | Match board assignee/details assignee id; also fallback `x-ausername`. |
| `uat.scope.user.display_name` | `""` | Optional label; requires `account_id`. |
| `uat.scope.user.only_my_issues` | `false` | Optional legacy flag; `my_issues` mode implies only-my-issues semantics. |
| `uat.scope.quick_filters.only_my_issues` | `"95"` | Opaque quick-filter id used in `my_issues` mode (ignored in MF modes). |
| `uat.scope.project_key` | `""` | Match issue project key. |
| `uat.scope.issue_types` | `[]` | Match issue type name or id. |
| `uat.scope.delivery_team` | `[]` | Match Delivery Team values/labels (set by MF modes; optional narrowing in `my_issues`). |
| `uat.scope.delivery_team_aliases` | `{}` (config.yaml: `MF -> MF Legacy`) | Map raw Jira value to friendly label. |
| `uat.scope.business_feature` / `request_category` / `product` | `[]` | Match corresponding fields. |
| `uat.weekend_lookahead` | `true` | Friday/Saturday/Sunday windows extend through Monday. |
| `uat.report_title` | `Daily UAT Checker` | Dashboard title. |
| `uat.output_path` | `out/uat-dashboard.html` | Dashboard output path. |
| `uat.fetch_concurrency` | `4` | Per-issue fetch worker count. |

See `config.yaml` for the complete, loadable example.

---

## 4. Jira client and auth

### 4.1 Request decoration

`jira.Client` resolves endpoints against `jira.base_url` and sends GET requests with:

- `User-Agent` from config;
- endpoint-specific `Accept` (`application/json, text/javascript, */*; q=0.01` for CCB/board, `*/*` for per-issue);
- configured `jira.headers` (default `X-Requested-With: XMLHttpRequest`);
- `x-ausername` when a user id is configured;
- endpoint headers:
  - board: `Content-Type: application/json`, `X-Atlassian-Greenhopper-Gadget: false`;
  - per-issue: `X-Atlassian-Token: no-check`, `X-Sitemesh-Off: true`;
- `Cookie: <jira.auth.cookie>` verbatim via `auth.Provider`.

Cookie auth is the default and sends no `Authorization` header; `jiralog` uses `internal/auth.TokenProvider` (`Bearer`, or `Basic` with email) only when the cookie is empty and a token was saved with `jiralog savetoken`. There is no refresh endpoint. `jira.auth.cookie` and saved tokens are opaque; logs/errors never contain them. The default Jira HTTP client refuses redirects (so credentials are not forwarded to SSO), rejects base URLs with userinfo, and treats 2xx HTML responses as `jira.ErrLoginPage`; no-redirect hardening applies to both GET and `PostJSON`.

### 4.2 Endpoints

- CCB dashboard: configured endpoint + `filterId`, `xstattype`, `ystattype`, `sortDirection`, `sortBy`, `numberToShow`, optional `_`.
- Board: `/rest/greenhopper/1.0/xboard/plan/backlog/data.json` with `rapidViewId`, optional `activeQuickFilters`, `selectedProjectKey`, `issueLimit`, optional `_`.
- Per-issue: `/secure/AjaxIssueAction!default.jspa` with `issueKey`, `decorator=none`, `prefetch=false`, `shouldUpdateCurrentProject=true`, `loadFields=false`, optional `_`.
- Timetracker save (POST via `jira.Client.PostJSON`): `/rest/jttp-rest/latest/timetracker-resource/save` with `Accept: application/json`, `Content-Type: application/json`, `X-Atlassian-Token: no-check`, and one JSON `{date, worklogValues}` payload per scheduled span (`date` is noon of the entry day in the configured timezone as Unix millis).

Response bodies are capped at `jira.max_response_bytes`. Non-2xx errors include method/path/status and a sanitized bounded response snippet (up to 512 bytes/200 runes); redirect responses are reported as refused, HTML 2xx responses return `jira.ErrLoginPage`, and 401/403 return `jira.ErrUnauthorized` telling the operator to update `jira.auth.cookie`. Error snippets strip control characters and truncate on rune boundaries.

---

## 5. CCB monitor

1. Fetch dashboard JSON, parse `filter.filterTitle`, `totalRows`, `firstRow` headers, and product/total rows.
2. `Evaluate` maps products by normalized name (`upper`, hyphen/underscore -> space) plus aliases, computes each ordered product's metric, and:
   - in `ordered_list` mode sums the metric for all ordered products strictly before `target_product` = `remaining`;
   - in `predecessor` mode uses only the configured/immediate predecessor product's metric = `remaining` while still reporting the full ordered product table.
   Missing dashboard products are marked absent with warnings. `AtTarget = remaining == 0`; `SnapshotHash` hashes ordered product counts.
3. For each configured threshold (sorted/unique): if `remaining > threshold`, clear its notified timestamp (re-arms); if not notified today or `renotify_after` elapsed, include it in a notification. Qualifying thresholds are coalesced into one notification per tick.
4. Send one notification listing target, remaining, thresholds reached, product counts and distances (predecessor mode also names the watched product/mode). Only after successful send mark those thresholds notified. State persists `cycle_date` (resets notified map on a new day), `notification_key` (mode|watched product; changes clear notified map), `notified` map threshold->time, `last_fetched_at`, `last_remaining`, `consecutive_failures`.
5. Next poll delay comes from `ccb.poll.schedule` (first rule with `max_remaining >= remaining`), clamped to `min_interval`. Fetch/parse/notify failures back off exponentially up to `error_backoff_max`; success resets failure count.
6. `-once` runs one cycle and exits. Otherwise loop until SIGINT/SIGTERM.

---

## 6. UAT dashboard

### 6.1 Board parsing and classification

- Fetch board response once; parse `issues[]`, `entityData.statuses` (and `status.name` fallback), `entityData.priorities` (and `priority.name` fallback), `entityData.types` (and `type.name` fallback), `projects[]`, `assignee`/`assigneeName`, `priorityId`, `estimateStatistic` (Story Points), `typeId`, `projectId`, `hidden`/`done`, and `extraFields` (`id` or `label`, HTML-cleaned value with `text` fallback, excluding `status`).
- Resolve each issue's status from `entityData.statuses[statusId]`, falling back to `extraFields` status entry, then `status.name`; unresolved issues get status `Unknown` and a board warning. Duplicate issue keys are skipped.
- Every scoped status is included in `AllIssues` (workflow status names are matched case-insensitively for the three configured risk sections); Other statuses appear in the complete manager table and status breakdown. Truncation warning when returned issue count >= `uat.issue_limit`.

### 6.2 Scope filtering

`uat.scope.mode` selects one of four ticket scopes; additional scope knobs can narrow it:

- **`manager` (default):** board request omits the quick filter and includes every delivery team, every workflow status, hidden issues and the user's own issues; residual quick-filter/only-my-issues/user-account settings are cleared, while explicit project/type/team/feature/category/product filters remain available.
- **`my_issues`:** board request uses `activeQuickFilters=95` (or configured `scope.quick_filters.only_my_issues`), `hidden: true` issues are excluded, and optional `user.account_id` matching can be applied.
- **`mf_new`:** board request omits the quick filter and issues must have Delivery Team `MF New`; residual quick-filter/only-my-issues/user-account settings are cleared.
- **`mf_legacy`:** board request omits the quick filter and issues must have Delivery Team `MF Legacy`; raw Jira value `MF` is mapped via `delivery_team_aliases`; residual quick-filter/only-my-issues/user-account settings are cleared.
- **User:** in `my_issues`, board `assignee` (or details assignee id when board value is missing) must equal `scope.user.account_id` (case-insensitive).
- **Project:** issue project key (from `projects` or key prefix) must equal `scope.project_key`.
- **Issue types:** matches issue type name or id; board-level match first; for tracked issues with only a type id/name miss, details fetch can resolve `type-val`.
- **Delivery team / business feature / request category / product:** board `extraFields` are checked first. If absent, its per-issue details HTML is fetched and checked; delivery-team aliases map raw values to labels before matching. All scoped issues are detail-fetched, so details-only fields and scope filters work across every status/section.
- Sidebar/header shows `ScopeLabel` including manager/full-board indicator, user (when account id set), only-my-issues or quick filter indicator, project, issue types and dimension lists.

### 6.3 Per-issue details parsing

All scoped issues (across every workflow status) are fetched via `AjaxIssueAction`.

- Dates panel: `rightPanels` (or left fallback) `id="datesmodule"` HTML, scoped to element `id="<field>-val"` for Planned/Amended/Actual fields; the optional InfoSec Sign-Off Date field is checked in both the dates panel and details panel.
  - Extraction priority: `<time datetime="...">` (including the field element itself if it is `<time>`, or nested `<time>` tags), then `title="..."` on the field/nested elements, then normalized visible text.
  - Attribute matching is boundary-safe (`data-title`/`data-datetime`/`data-id` are ignored); scanning stops at the field element's matching close tag so sibling/empty fields cannot bleed.
  - Supported date forms: ISO `YYYY-MM-DD` and ISO date-time prefix, `DD/Mon/YY` (`28/Sep/26`), day-first `DD/MM/YYYY` (`22/06/2026` -> 22 June), optionally followed by a time suffix (`21/Sep/26 1:23 PM`). Invalid calendar dates are preserved as raw values and surfaced in report notes.
- Details panel: `leftPanels` (or right fallback) `id="details-module"` HTML, scoped elements for InfoSec status, Delivery Team, Business Feature, Request Category, optional Product, `type-val` and `priority-val`.
- People panel: `peoplemodule` HTML; `assignee-val` for name and boundary-safe `id="issue_summary_assignee_<id>"` for assignee id.
- Details `priority-val` is preferred for Priority; board `priorityId`/`priorities` is the fallback; board `estimateStatistic` supplies Story Points.

### 6.4 Dates, sections and sorting

- Effective date: valid amended date wins; otherwise valid planned date; otherwise no effective date. Actual UAT is parsed and shown but does not override the effective date.
- Lookahead window starts tomorrow; with `weekend_lookahead: true`, Friday covers Sat..Mon, Saturday covers Sun..Mon, Sunday covers Monday; otherwise tomorrow only.
- In-Development rows classify into:
  - `UAT Miss`: effective date < today;
  - `Due Today`: effective date == today;
  - `UAT Window`: effective date within lookahead window;
  - `Future UAT`: effective date beyond the lookahead window;
  - `No UAT Date`: no valid planned/amended date;
  - per-issue fetch/parse failures go to `Fetch Failed`.
- `InfoSec` and `UAT Sign-Off` rows are enriched from per-issue details with developer/assignee, team, priority, all UAT dates, InfoSec status and optional InfoSec Sign-Off Date; they preserve board order and never enter the In-Development date buckets.
- Failed details fetches for all scoped issues go to `Fetch Failed`; failure rows still appear in `AllIssues` with available board data when scope was already verified from the board, while failures whose scope could only be checked via details stay in `Fetch Failed` only and are excluded from scoped totals/breakdowns. In-Development failure counting semantics remain unchanged for board-verified issues.
- All scoped issues (including other workflow statuses and failures) appear in `AllIssues`; status and delivery-team breakdown tables and summary cards are derived from it.
- Issue keys sort with numeric suffix ordering (`MRW-99` before `MRW-100`); date sections sort by effective date then key.

### 6.5 HTML report

- Self-contained inline CSS and inline JS (no external assets). The header includes an interactive global filter panel for Developer, Delivery Team, Status, Sprint, Issue Type, Priority, Business Feature, Request Category, Product and free-text search; each dimension has checkboxes with counts, live selected/total status, and Select all/Clear all, plus a Reset filters button and live "Showing X of Y issues" result count. Global filters hide rows across all tables, update manager breakdown counts (including per-developer case/effort counts), sprint card counts/highlights and all summary cards, preserve filter state in print view, and show a "No issues match selected filters" row for emptied tables. Search uses each row's full `data-search` field set so duplicated rows in risk tables match identically to All Scoped Issues; dimensions unset on every issue are omitted.
- A top Sprint Calendar renders all sprints parsed from board metadata plus issue Sprint fields (including an issue-only sprint discovered from issue details and a No sprint bucket). Each clickable sprint card shows state, dates, timeline progress/day label, and issue count; clicking filters the dashboard to that sprint, and clicking again or Show all sprints clears it. Sprint is also available in card-local filters and as a column in issue tables.
- Every issue card has a localized filter toolbar (Overall or dimension Developer/Delivery Team/Status/Issue Type/Priority plus value and Reset card filter). A card filter affects only that card's rows, its header badge, and its empty state; top summary cards, breakdowns and other cards remain controlled by global filters. Manager Breakdown's local filter recalculates breakdown counts for the selected subset.
- Every report section is a native `<details>` card that starts collapsed for a compact overview, with a header count badge; header controls provide Expand all sections / Collapse all sections, and print handlers expand collapsed sections/restore them afterwards. The inline CSS provides a polished card/table system with responsive breakpoints, focus-visible states, reduced-motion handling and print rules.
- Sections: All Scoped Issues, Manager Breakdown (Case Overview, Planned vs Done Work, Status/Team Breakdowns, Planned vs Done by Developer, Cases by Developer), UAT Miss, Due Today, UAT Window, Future UAT, No UAT Date, InfoSec, UAT Sign-Off, Fetch Failed, plus summary cards and warnings. Case Overview and Cases by Developer explicitly include New (Not Accepted), Accepted (Not In Development), In Development, testing, InfoSec, UAT statuses, hold, closed and any other workflow statuses; developer case rows also include Overdue UAT, Due Today and Avg Δ UAT (days). All issue tables include Planned Hours, Done Hours and Hours Remaining / Overdone columns; overdone hours are shown in orange (for example, `4 hrs overdone`).
- All Jira-derived values (summaries, notes, scope label, errors) render through `html/template` auto-escaping; links use `target="_blank" rel="noopener noreferrer"`.
- All Scoped Issues shows Key (linked to Jira), Summary, Status, Developer, Issue Type, Priority, Story Points, Delivery Team, Epic, Planned UAT, Amended UAT, Actual UAT, Effective UAT (source badge and notes), Delta, InfoSec Status, InfoSec Sign-Off Date, Request Category, Business Feature, Product. There is no separate "Open in Jira" column.
- Risk/InfoSec/UAT Sign-Off tables also show Developer, Issue Type, Priority, Delivery Team, Status and full UAT/InfoSec date columns.
- Output written atomically (temp file in destination dir, sync, chmod 0644, rename).

---

## 7. Mail gateway

- Request body is exactly `docType` + `jsonPayload` with the eight configured string fields in captured order; values are sent verbatim from `mail.payload`, with no extra keys.
- Headers are only `x-api-key` and `Content-Type: application/json`; Jira Cookie/`x-ausername` are never sent.
- 2xx succeeds. Network errors, 429 and 5xx retry up to `mail.retries` with the same body; other 4xx are not retried. Error messages include bounded response text (up to 512 bytes) but never the API key.

---

## 8. CLI behavior and runtime files

### `ccb-monitor`

```text
Usage: ccb-monitor [flags]
  -config string   path to config.yaml (default "config.yaml")
  -once            poll once, evaluate and exit
```

- Runs until SIGINT/SIGTERM unless `-once`.
- Writes `ccb.state_file` (default `state/ccb-monitor.json`).
- Logs via `slog` text handler to stderr; errors exit 1.

### `uat-dashboard`

```text
Usage: uat-dashboard [flags]
  -config string   path to config.yaml (default "config.yaml")
  -output string   override uat.output_path
  -now string      override current time (RFC3339) for testing
```

- One-shot: board GET, per-issue GETs for all scoped issues, HTML write.
- Writes `uat.output_path` (default `out/uat-dashboard.html`) or `-output`.
- Prints output path and summary counts; errors exit 1.

---

## 9. Testing

- `go test -race ./...` and `go vet ./...` pass offline.
- HTTP requests are tested with fake `Doer` implementations; no `httptest` external listeners or live hosts.
- Fixtures in `internal/testdata/`: `ccb_dashboard.json`, `board.json`, `issue_MRW-769.json` (sanitized, placeholder personal data).
- Coverage focuses on config validation, cookie/header/query construction, CCB parsing/evaluation/dedupe/polling, UAT parsing/scoping/dates/report sections, HTML escaping and atomic writes.

---

## 10. Known limitations / assumptions

- Cookie sessions expire; operator must update `jira.auth.cookie` on 401/403.
- Captured board `extraFields`, priority and estimate fields appear mainly on visible (`hidden:false`) issues, and Business Feature is only present in per-issue details; manager mode detail-fetches all scoped issues to fill hidden issues and enrich the full table.
- No Product field exists on the captured MRW issue screen; `uat.fields.product` must be configured only if such a field exists. Likewise no InfoSec sign-off date field appears in the capture; configure `uat.fields.infosec_signoff_date` if present on the real Jira screen (otherwise it displays `—`).
- `issueLimit` is a request hint: the capture returned 168 issues for `issueLimit=100`, so use a sufficiently large configured limit and heed truncation warnings.
- Manager mode fetches per-issue details for every scoped status (all 12 captured workflow statuses); risk sections still focus on In Development/InfoSec/UAT Sign-Off while the complete manager table and breakdowns cover every status.
- Error messages intentionally include bounded response snippets for debugging; avoid logging them where response content is sensitive.
