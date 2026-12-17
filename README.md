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
- `internal/uat` — board parsing, In-Development-only per-issue date extraction
  (Planned/Amended UAT), Friday/weekend lookahead, categories.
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
  `uat.rapid_view_id`). Only issues whose status is exactly
  `uat.statuses.in_development` get a per-issue call.
- Per-issue response dates come from the `datesmodule` HTML using configured
  field ids (`uat.fields.planned_uat`, `uat.fields.amended_uat`). Extraction
  reads `<time datetime="YYYY-MM-DD">` first, then falls back to `title`/visible
  text formats such as `28/Sep/26` and `22/06/2026` (numeric dates are parsed
  day-first). A valid amended date wins; otherwise planned is used.
- The dashboard also shows Actual UAT Date (`uat.fields.actual_uat`) when
  present.
- Optional `uat.scope` restricts the report by user (`user.account_id`, with
  optional `user.display_name`), only-my-issues
  (`quick_filters.only_my_issues` + `only_my_issues: true`), project/issue
  type, delivery team (`delivery_team` with `delivery_team_aliases`), business
  feature, request category, or product. Empty/false/[] means no restriction.
  Scope details are shown in the dashboard header; malformed scope values
  fail config validation.
- `InfoSec` and `UAT Sign-Off` issues are listed from board data only — no
  per-issue calls are made for them.
- Lookahead: tomorrow normally; when today is Friday, Saturday through Monday
  are included (Thursday naturally covers Friday). Configurable with
  `uat.weekend_lookahead`.
- Dashboard title comes from `uat.report_title`.
- Dashboard sections: UAT Miss, Going to be UAT miss — Due Today, Going to be
  UAT miss — UAT Window, No UAT Date, InfoSec — Sign-off Required, UAT
  Sign-Off, and In Development — Fetch Failed.

## Configuration to fill

`config.yaml` is tracked with safe empty placeholders for credentials,
payload values and personal identifiers. Keep real cookie/API-key/payload
values out of commits. `uat.scope.user.display_name` requires
`uat.scope.user.account_id`; `uat.scope.quick_filters.only_my_issues` requires
`uat.scope.user.only_my_issues: true`.

- `jira.base_url`, `jira.user_id`, and `jira.auth.cookie` (full browser
  `Cookie` header; no bearer/refresh token is used).
- `ccb.filter_id`, `ccb.y_stat_type`, `ccb.ordered_products`,
  `ccb.target_product`, and `ccb.product_aliases`.
- `mail.endpoint`, `mail.api_key`, and `mail.payload` (fill in the `docType`
  and all eight `jsonPayload` values for your gateway).
- `uat.fields.*` (defaults match the captured field ids), `uat.scope.*`
  (user, project/issue type, delivery team, business feature, request
  category, product, only-my-issues), `uat.selected_project_key`, and
  `uat.report_title`.
