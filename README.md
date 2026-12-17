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
```

## What is here

- `API_CONTRACT.md` — endpoint paths, query params, response shapes and field
  extraction rules (sanitised placeholders).
- `config.yaml` — the single configuration file for both commands; this is
  where all environment-specific values live.
- `internal/config` — strict YAML loading, defaults, validation, relative-path
  resolution.
- `internal/auth` — Jira session cookie config; sends the configured `Cookie`
  header verbatim (the captured requests use cookie auth only).
- `internal/jira` — read-only Jira HTTP client for the CCB dashboard, GreenHopper
  board, and per-issue endpoints. Every Jira request is a GET; sends
  `x-ausername` from `jira.user_id`. The only non-GET request in the whole app
  is the configured mail gateway POST.
- `internal/ccb` — dashboard parser, product-order evaluation, threshold
  notification dedupe, dynamic polling schedule, backoff and state file.
- `internal/mail` — configurable mail-gateway JSON sender (`x-api-key`,
  `docType`, and the configured `jsonPayload` values).
- `internal/uat` — board parsing, per-issue date/field extraction for In
  Development, InfoSec and UAT Sign-Off, scope/mode filtering, Friday/weekend
  lookahead, categories.
- `internal/report` — self-contained HTML dashboard writer; title comes from
  `uat.report_title`.

## 1. CCB approval notification (batch)

`ccb-monitor` polls the configured dashboard and computes:

```
remaining = sum of Submitted counts for products listed before target_product
            in ccb.ordered_products
```

- `ccb.ordered_products` is the configured approval order (edit it for your
  environment).
- `ccb.target_product` is the product being waited for; optional
  `ccb.product_aliases` maps board labels to configured product names.
- When `remaining <= threshold` (default `3`) the monitor sends one mail, with
  edge-triggered dedupe persisted in `ccb.state_file`. It re-arms if remaining
  rises above the threshold, and `renotify_after` controls re-sends.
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
  `uat.rapid_view_id`). Issues whose status is In Development, InfoSec or UAT
  Sign-Off get a per-issue details call.
- `uat.scope.mode` selects the ticket scope:
  - `my_issues` (default) — sends the My Issues quick filter (`activeQuickFilters=95`)
    and skips hidden issues;
  - `mf_new` — Delivery Team `MF New`;
  - `mf_legacy` — Delivery Team `MF Legacy` (raw Jira value `MF` mapped by
    `delivery_team_aliases`).
  Additional scope knobs (user, project/issue type, delivery team narrowing,
  business feature, request category, product) can further restrict results.
- Per-issue response dates come from the `datesmodule` HTML using configured
  field ids (`uat.fields.planned_uat`, `uat.fields.amended_uat`,
  `uat.fields.actual_uat`, and optional `uat.fields.infosec_signoff_date`).
  Extraction reads `<time datetime="YYYY-MM-DD">` first, then falls back to
  `title`/visible text formats such as `28/Sep/26` and `22/06/2026` (numeric
  dates are parsed day-first). A valid amended date wins; otherwise planned is
  used.
- InfoSec and UAT Sign-Off tables show Developer, Actual UAT Date and InfoSec
  Sign-Off Date. The captured Jira issue screen has no InfoSec sign-off date
  field, so set `uat.fields.infosec_signoff_date` to the real field id when
  available; otherwise that column shows `—`.
- Tables no longer repeat an "Open in Jira" column; the issue key itself links
  to Jira, and a Developer column shows who the issue is assigned to.
- The dashboard includes an inline **Developer filter** in the header: choose
  any combination of assignees to show only their rows; section tables and
  summary card counts update live. The report remains self-contained with no
  external assets.
- Lookahead: tomorrow normally; when today is Friday, Saturday through Monday
  are included (Thursday naturally covers Friday). Configurable with
  `uat.weekend_lookahead`.
- Dashboard title comes from `uat.report_title`.
- Dashboard sections: UAT Miss, Going to be UAT miss — Due Today, Going to be
  UAT miss — UAT Window, No UAT Date, InfoSec — Sign-off Required, UAT
  Sign-Off, and Fetch Failed.

## Configuration to fill

`config.yaml` is tracked with safe empty placeholders for credentials,
payload values and personal identifiers. Keep real cookie/API-key/payload
values out of commits. `uat.scope.user.display_name` requires
`uat.scope.user.account_id`. Use `uat.scope.mode: my_issues | mf_new |
mf_legacy` to select the ticket scope; changing only `mode` is safe — residual
quick-filter/only-my-issues/user-account settings are ignored in MF modes.

- `jira.base_url`, `jira.user_id`, and `jira.auth.cookie` (full browser
  `Cookie` header; no bearer/refresh token is used).
- `ccb.filter_id`, `ccb.y_stat_type`, `ccb.ordered_products`,
  `ccb.target_product`, and `ccb.product_aliases`.
- `mail.endpoint`, `mail.api_key`, and `mail.payload` (fill in the `docType`
  and all eight `jsonPayload` values for your gateway).
- `uat.fields.*` (defaults match the captured field ids; set
  `infosec_signoff_date` if the field exists on your Jira screen),
  `uat.scope.mode`, `uat.scope.*`, `uat.selected_project_key`, and
  `uat.report_title`.
