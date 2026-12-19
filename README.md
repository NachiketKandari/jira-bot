# Jira automation

Local-only, white-labelled Go application. All deployment/company-specific
values are read from `config.yaml`; the Go code and tests contain only generic
placeholders.

No live Jira or mail requests are made by the tests; HTTP calls are behind
injected clients and tested with fakes. Run the CLIs from this directory:

```bash
cd jira-testing
go test ./...
go build -o /tmp/ccb-monitor ./cmd/ccb-monitor
go build -o /tmp/uat-dashboard ./cmd/uat-dashboard
go build -o /tmp/jiralog ./cmd/jiralog
```

## Quick worklog logging (paste one item)

`jiralog` logs a single pasted worklog line; no file setup is required:

```bash
echo "2026-12-14 MRW-123 1h30m DEV Code review" | go run ./cmd/jiralog
# or as a quoted argument:
go run ./cmd/jiralog "2026-12-14 MRW-123 1h30m DEV Code review"
# preview without calling Jira:
go run ./cmd/jiralog -dry-run "2026-12-14 MRW-123 1h30m DEV Code review"
```

It parses the line, checks the ledger (`state/worklog-logged.txt` by default),
schedules it from 09:00 with a 13:30–14:30 lunch break, posts one Timetracker
request per span using the cookie-authenticated Jira client, and records the
entry in the ledger. `-ledger` overrides the ledger path. The ledger prevents
the same date/issue/time/type/comment from being logged twice.

Cookie auth (`jira.auth.cookie`) is always preferred. If the cookie is empty,
`jiralog` falls back to a saved token used as an `Authorization` header:
`echo "<token>" | go run ./cmd/jiralog savetoken` stores it (Windows DPAPI;
0600 user-config file elsewhere), `-email` selects Basic `email:token`
instead of Bearer, and `jiralog check` / `jiralog forget` inspect or remove it.
The token is never printed. No token refresh flow exists.

## What is here

- `API_CONTRACT.md` — endpoint paths, query params, response shapes and field
  extraction rules (sanitised placeholders).
- `config.yaml` — the single configuration file for the commands; this is
  where all environment-specific values live.
- `internal/config` — strict YAML loading, defaults, validation, relative-path
  resolution.
- `internal/auth` — Jira session cookie provider (primary) plus optional
  Authorization token provider (`Bearer`, or `Basic` with email) for fallback.
- `internal/tokenstore` — saved-token store: user-scoped Windows DPAPI
  (`token.dpapi`, legacy `token.txt` read/removed after migration) and a 0600
  file under the user config directory on other systems.
- `internal/jira` — Jira HTTP client for the CCB dashboard, GreenHopper board,
  per-issue and Timetracker endpoints. The monitor/dashboard commands only issue
  GETs; `PostJSON` is used by the worklog logger. It sends `x-ausername` from
  `jira.user_id`, refuses redirects by default, detects HTML login pages on 2xx
  responses, and sanitizes bounded error snippets.
- `internal/worklog` — worklog line/duration parser, working-day scheduler with
  lunch splitting and overflow rejection, and the local logged-entry ledger.
- `internal/timetracker` — Timetracker save payload builder and client plus
  single-item plan/log orchestration on top of `internal/jira` cookie auth.
- `internal/ccb` — dashboard parser, product-order evaluation, threshold
  notification dedupe, dynamic polling schedule, backoff and state file.
- `internal/mail` — configurable mail-gateway JSON sender (`x-api-key`,
  `docType`, and the configured `jsonPayload` values).
- `internal/uat` — board parsing, per-issue date/field extraction across all
  workflow statuses, manager/team/my-issues scope filtering, UAT date buckets,
  priority/story points, Friday/weekend lookahead and breakdowns.
- `internal/report` — self-contained HTML dashboard writer with interactive
  filters; title comes from `uat.report_title`.

## 1. CCB approval notification (batch)

`ccb-monitor` polls the configured dashboard in one of two modes:

```
ordered_list (default): remaining = sum of Submitted counts for products
                        listed before target_product in ccb.ordered_products
predecessor:            remaining = Submitted count of only the product
                        immediately before target_product (or
                        ccb.predecessor_product)
```

- `ccb.ordered_products` is the configured approval order (edit it for your
  environment). `ccb.target_product` is the product being waited for; optional
  `ccb.product_aliases` maps board labels to configured product names.
- Use `ccb.mode: predecessor` with optional `ccb.predecessor_product` to watch
  only the team/product ahead of you (for example, when the queue before your
  team drains to zero or a low submitted count). Setting `predecessor_product`
  while omitting `mode` implies predecessor mode; combining it with explicit
  `ordered_list` is rejected. `notify_thresholds` controls the trigger levels;
  `[0, 2, 3]` notifies at each crossing, while `[3]` sends once when submitted
  reaches 3 or fewer.
- When `remaining <= threshold` (default `3`) the monitor sends one mail, with
  edge-triggered dedupe persisted in `ccb.state_file`. It re-arms if remaining
  rises above the threshold, and `renotify_after` controls re-sends. Switching
  between modes/watched products re-arms dedupe.
- Poll interval comes from `ccb.poll.schedule`: hourly while far, 30 min, 15
  min, 2 min near target, 1 min at target (all configurable). Fetch/parse/mail
  failures use exponential backoff.
- `-once` performs one fetch/evaluate/notify cycle and exits (cron-friendly);
  without it, the command runs until SIGINT/SIGTERM.
- Notification subject prefix comes from `ccb.subject_prefix`. The mail
  request body is the exact captured gateway payload configured under
  `mail.payload` (`docType` + the eight `jsonPayload` fields, no extra keys).

## 2. Daily UAT checker (one-shot CLI)

`uat-dashboard` runs once (schedule it at EOD, for example cron `0 16 * * 1-5`)
and writes an HTML report (`uat.output_path`):

```bash
cd jira-testing
go run ./cmd/uat-dashboard -config config.yaml
# or with the built binary:
/tmp/uat-dashboard -config config.yaml
```

- Fetches the configured GreenHopper board once (`uat.selected_project_key`,
  `uat.rapid_view_id`). Every scoped issue gets a per-issue details call so
  board-hidden issues, all workflow statuses and per-issue fields are enriched.
- `uat.scope.mode` selects the ticket scope:
  - `manager` (default) — full board with no quick filter: every delivery team,
    every workflow status, future UAT dates and your own issues are included
    for a team-wide manager view; residual my-issues settings are ignored and
    optional scope knobs below can narrow it;
  - `my_issues` — sends the My Issues quick filter (`activeQuickFilters=95`)
    and skips hidden issues;
  - `mf_new` — Delivery Team `MF New`;
  - `mf_legacy` — Delivery Team `MF Legacy` (raw Jira value `MF` mapped by
    `delivery_team_aliases`).
  Additional scope knobs (project/issue type, delivery team list, business
  feature, request category, product) can further restrict results.
- Per-issue response dates come from the `datesmodule` HTML using configured
  field ids (`uat.fields.planned_uat`, `uat.fields.amended_uat`,
  `uat.fields.actual_uat`, and optional `uat.fields.infosec_signoff_date`).
  Extraction reads `<time datetime="YYYY-MM-DD">` first, then falls back to
  `title`/visible text formats such as `28/Sep/26` and `22/06/2026` (numeric
  dates are parsed day-first). A valid amended date wins; otherwise planned is
  used.
- InfoSec and UAT Sign-Off tables show Developer, Priority, Delivery Team,
  Planned/Amended/Actual/Effective UAT, InfoSec Status and InfoSec Sign-Off
  Date. The captured Jira issue screen has no InfoSec sign-off date field, so
  set `uat.fields.infosec_signoff_date` to the real field id when available;
  otherwise that column shows `—`.
- The dashboard includes an inline filter panel in the header for **Developer,
  Delivery Team, Status, Issue Type, Priority, Business Feature, Request
  Category, Product** and free-text search: choose any combination to filter
  all tables, manager breakdowns and summary card counts live. It shows live
  selected/total counts per filter group, a result count, per-group Select all
  / Clear all, and a Reset filters button. Dimensions that are unset on every
  issue (for example Product when no Product field is configured) are omitted.
  The report remains self-contained with no external assets.
- Every report section (All Scoped Issues, Manager Breakdown, risk tables,
  InfoSec, UAT Sign-Off, Fetch Failed) is collapsible and starts **collapsed**
  for a compact overview, with section count badges in the headers and
  **Expand all sections / Collapse all sections** controls. The dashboard uses
  a polished card/table layout with clear hierarchy, responsive breakpoints,
  keyboard focus states, print styling, and orange overdone-effort callouts.
- A **Sprint Calendar** panel at the top shows every sprint found in the Jira
  board response and issue Sprint fields (`uat.fields.sprint`, default
  `customfield_10109`): sprint name, state, date range, progress/day position,
  issue count, and a **No sprint** bucket. Clicking a sprint card filters the
  whole dashboard to that sprint; **Show all sprints** clears it. Sprint is
  also a global/local filter dimension and a column in every issue table.
- Every issue card has a **localized card filter**: choose Overall or a
  dimension (Developer, Delivery Team, Status, Issue Type, Priority) and a
  value to filter only that card; its header badge and empty state update
  without changing the other cards or global summary counts. Manager
  Breakdown can also be locally filtered by dimension/value to recalculate its
  status/case/team/developer counts.
- Manager Breakdown includes a **Case Overview** with explicit buckets for
  **New (Not Accepted)**, **Accepted (Not In Development)**, In Development,
  testing, InfoSec, UAT statuses, hold, closed, etc., plus **Cases by
  Developer** with per-team-member counts by case bucket and UAT delta
  summaries (Overdue UAT, Due Today, Avg Δ UAT days).
- **Planned vs Done Work** shows planned dev/QA/total hours versus done hours
  and plain-language **Hours Remaining / Overdone** values (for example,
  `4 hrs overdone` or `2 hrs remaining`); overdone effort is highlighted in
  orange. It also includes a **Planned vs Done by Developer** table. Effort
  field ids come from `uat.fields.planned_dev_effort`,
  `planned_qa_effort`, `total_effort`, and optional `actual_effort`; when
  `actual_effort` is empty, Done Hours falls back to Jira's timetracking
  Time Spent value. All issue tables also include Planned Hours, Done Hours
  and Hours Remaining / Overdone columns.
- Lookahead: tomorrow normally; when today is Friday, Saturday through Monday
  are included (Thursday naturally covers Friday). Configurable with
  `uat.weekend_lookahead`.
- Dashboard title comes from `uat.report_title`.
- Dashboard sections: All Scoped Issues, UAT Miss, Going to be UAT miss — Due
  Today, Going to be UAT miss — UAT Window, Future UAT, No UAT Date, InfoSec —
  Sign-off Required, UAT Sign-Off, Fetch Failed, plus status/team breakdown
  tables and summary cards.

## 3. Worklog logging (extracted from jiralogger-go)

- Input is one line: `DATE ISSUE TIME TYPE COMMENT`, for example
  `2026-12-14 MRW-123 1h30m DEV Code review`. Durations accept `3h`, `2.5h`,
  `45m`, `1h30m` (positive, less than 24 hours; `1h60m` is rejected). Types are
  `DEV`, `TEST`, `REL`, `PS`, `NPS`.
- Entries are scheduled from 09:00, skipping 13:30–14:30; work crossing lunch
  splits into two requests. A schedule that would run past midnight is rejected
  instead of wrapping times.
- Each span is posted to `/rest/jttp-rest/latest/timetracker-resource/save` as
  the Timetracker plugin JSON payload using the configured Jira cookie.
- `logged.txt` lines (`DATE ISSUE TIME TYPE COMMENT`) dedupe retries; the file
  is created with mode 0600 and synced on append.
- Security hardening: the default Jira HTTP client does not follow redirects
  and treats HTML login pages as `jira.ErrLoginPage`; base URLs with userinfo
  are rejected; error snippets strip control characters.

## Configuration to fill

`config.yaml` is tracked with safe empty placeholders for credentials,
payload values and personal identifiers. Keep real cookie/API-key/payload
values out of commits. In `my_issues` mode, `uat.scope.user.display_name`
requires `uat.scope.user.account_id`. Use `uat.scope.mode: manager | my_issues
| mf_new | mf_legacy` to select the ticket scope; changing only `mode` is safe
— residual quick-filter/only-my-issues/user-account settings are ignored in
manager and MF modes.

- `jira.base_url`, `jira.user_id`, and `jira.auth.cookie` (full browser
  `Cookie` header). `jiralog` additionally falls back to a token saved via
  `jiralog savetoken` when the cookie is empty; there is no refresh flow.
- `ccb.mode` (`ordered_list` or `predecessor`), `ccb.predecessor_product`,
  `ccb.filter_id`, `ccb.y_stat_type`, `ccb.ordered_products`,
  `ccb.target_product`, and `ccb.product_aliases`.
- `mail.endpoint`, `mail.api_key`, and `mail.payload` (fill in the `docType`
  and all eight `jsonPayload` values for your gateway).
- `uat.fields.*` (defaults match the captured field ids, including planned dev/
  QA/total effort and Sprint `customfield_10109`; set `actual_effort` and
  `infosec_signoff_date` if those fields exist on your Jira screen),
  `uat.scope.mode`, `uat.scope.*`, `uat.selected_project_key`, and
  `uat.report_title`.
