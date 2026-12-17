package report

const pageHTML = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} — {{.Today}}</title>
<style>
:root {
  --bg: #f5f7fa;
  --card: #ffffff;
  --text: #1f2933;
  --muted: #5b6775;
  --border: #d8dee6;
  --red: #b42318;
  --red-bg: #fef3f2;
  --orange: #b54708;
  --orange-bg: #fffaeb;
  --blue: #175cd3;
  --blue-bg: #eff8ff;
  --grey: #475467;
  --grey-bg: #f2f4f7;
  --slate: #344054;
  --slate-bg: #f2f4f7;
  --green: #067647;
  --green-bg: #ecfdf3;
}
* { box-sizing: border-box; }
body {
  margin: 0;
  padding: 24px;
  background: var(--bg);
  color: var(--text);
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif;
  font-size: 14px;
  line-height: 1.45;
}
main { max-width: 1400px; margin: 0 auto; }
header.page-header {
  background: var(--card);
  border: 1px solid var(--border);
  border-radius: 8px;
  padding: 20px 24px;
  margin-bottom: 16px;
}
h1 { margin: 0 0 8px; font-size: 24px; font-weight: 700; }
.meta { display: flex; flex-wrap: wrap; gap: 8px 24px; color: var(--muted); font-size: 13px; }
.meta strong { color: var(--text); font-weight: 600; }
.warnings {
  margin-top: 16px;
  padding: 12px 16px;
  border: 1px solid #fedf89;
  border-left: 4px solid #dc6803;
  background: var(--orange-bg);
  border-radius: 6px;
  color: var(--orange);
}
.warnings strong { display: block; margin-bottom: 4px; }
.warnings ul { margin: 0; padding-left: 20px; }
.cards {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(160px, 1fr));
  gap: 12px;
  margin-bottom: 20px;
}
.card {
  background: var(--card);
  border: 1px solid var(--border);
  border-top: 4px solid var(--border);
  border-radius: 8px;
  padding: 14px 16px;
}
.card .label { font-size: 12px; font-weight: 600; text-transform: uppercase; letter-spacing: 0.03em; color: var(--muted); }
.card .count { font-size: 28px; font-weight: 700; margin-top: 4px; }
.card.miss { border-top-color: var(--red); background: var(--red-bg); }
.card.miss .count, .card.miss .label { color: var(--red); }
.card.today { border-top-color: var(--orange); background: var(--orange-bg); }
.card.today .count, .card.today .label { color: var(--orange); }
.card.window { border-top-color: var(--blue); background: var(--blue-bg); }
.card.window .count, .card.window .label { color: var(--blue); }
.card.nodate { border-top-color: var(--grey); background: var(--grey-bg); }
.card.nodate .count, .card.nodate .label { color: var(--grey); }
.card.infosec { border-top-color: var(--slate); background: var(--slate-bg); }
.card.infosec .count, .card.infosec .label { color: var(--slate); }
.card.signoff { border-top-color: var(--green); background: var(--green-bg); }
.card.signoff .count, .card.signoff .label { color: var(--green); }
.card.failed { border-top-color: var(--red); background: var(--red-bg); }
.card.failed .count, .card.failed .label { color: var(--red); }
section.report-section {
  background: var(--card);
  border: 1px solid var(--border);
  border-radius: 8px;
  padding: 18px 20px 20px;
  margin-bottom: 16px;
}
section.report-section h2 { margin: 0 0 4px; font-size: 18px; }
.section-note { margin: 0 0 12px; color: var(--muted); font-size: 13px; }
.table-wrap { overflow-x: auto; }
table { width: 100%; border-collapse: collapse; font-size: 13px; }
th, td { padding: 8px 10px; border-bottom: 1px solid var(--border); text-align: left; vertical-align: top; }
thead th { background: #f8fafc; font-size: 12px; text-transform: uppercase; letter-spacing: 0.02em; color: var(--muted); white-space: nowrap; }
tbody tr:last-child td { border-bottom: none; }
tbody tr:hover { background: #fafbfc; }
td.key { white-space: nowrap; font-weight: 600; }
td.summary { min-width: 220px; }
td.date { white-space: nowrap; font-variant-numeric: tabular-nums; }
td.delta { white-space: nowrap; }
td.empty { color: var(--muted); font-style: italic; padding: 14px 10px; }
a { color: var(--blue); text-decoration: none; }
a:hover { text-decoration: underline; }
.badge {
  display: inline-block;
  padding: 1px 6px;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 600;
  vertical-align: middle;
  border: 1px solid transparent;
}
.badge-amended { background: #fef0c7; color: #93370d; border-color: #fec84b; }
.badge-planned { background: #e0f2fe; color: #075985; border-color: #7dd3fc; }
.notes { margin-top: 4px; color: var(--muted); font-size: 12px; }
.note-item { display: block; }
.ok { color: var(--green); }
.overdue { color: var(--red); font-weight: 600; }
.due-today { color: var(--orange); font-weight: 600; }
footer { margin-top: 24px; color: var(--muted); font-size: 12px; text-align: center; }
@media print {
  body { background: #fff; padding: 0; font-size: 11px; }
  main { max-width: none; }
  header.page-header, section.report-section, .card { border-color: #999; break-inside: avoid; }
  section.report-section { break-inside: auto; }
  tr { break-inside: avoid; }
  .table-wrap { overflow: visible; }
  a { color: #000; }
}
</style>
</head>
<body>
<main>
<header class="page-header">
  <h1>{{.Title}}</h1>
  <div class="meta">
    <span>Generated: <strong>{{formatTime .GeneratedAt}}</strong></span>
    <span>Today: <strong>{{.Today}}</strong></span>
    <span>Lookahead window: <strong>{{.WindowLabel}}</strong></span>
    {{if .ScopeLabel}}<span>Scope: <strong>{{.ScopeLabel}}</strong></span>{{end}}
  </div>
  {{if .Warnings}}
  <div class="warnings" role="alert">
    <strong>Warnings</strong>
    <ul>
      {{range .Warnings}}<li>{{.}}</li>{{end}}
    </ul>
  </div>
  {{end}}
</header>

<div class="cards" aria-label="Summary counts">
  <div class="card miss"><div class="label">UAT Miss</div><div class="count">{{.Counts.UATMiss}}</div></div>
  <div class="card today"><div class="label">Going to be UAT miss - Due Today</div><div class="count">{{.Counts.DueToday}}</div></div>
  <div class="card window"><div class="label">UAT Window (tomorrow / weekend + Monday)</div><div class="count">{{.Counts.UATWindow}}</div></div>
  <div class="card nodate"><div class="label">No UAT Date</div><div class="count">{{.Counts.NoUATDate}}</div></div>
  <div class="card infosec"><div class="label">InfoSec</div><div class="count">{{.Counts.InfoSec}}</div></div>
  <div class="card signoff"><div class="label">UAT Sign-Off</div><div class="count">{{.Counts.UATSignOff}}</div></div>
  <div class="card failed"><div class="label">Fetch Failed</div><div class="count">{{.Counts.FetchFailed}}</div></div>
</div>

<section class="report-section" id="uat-miss">
  <h2>UAT Miss</h2>
  <p class="section-note">Effective UAT date already passed while In Development. In Development issues checked: {{.Counts.InDevelopment}}.</p>
  {{template "issueTable" .UATMiss}}
</section>

<section class="report-section" id="due-today">
  <h2>Going to be UAT miss — Due Today</h2>
  <p class="section-note">Effective UAT date is today while the issue is still In Development.</p>
  {{template "issueTable" .DueToday}}
</section>

<section class="report-section" id="uat-window">
  <h2>Going to be UAT miss — UAT Window (tomorrow / weekend + Monday)</h2>
  <p class="section-note">Effective UAT date falls inside the lookahead window: {{.WindowLabel}}.</p>
  {{template "issueTable" .UATWindow}}
</section>

<section class="report-section" id="no-uat-date">
  <h2>No UAT Date (In Development)</h2>
  <p class="section-note">In Development issues with no valid planned or amended UAT date.</p>
  {{template "issueTable" .NoUATDate}}
</section>

<section class="report-section" id="infosec">
  <h2>InfoSec — Sign-off Required</h2>
  <p class="section-note">Board data only; no per-issue fetch was performed for these issues. Dates: Not checked per issue.</p>
  {{template "boardTable" .InfoSec}}
</section>

<section class="report-section" id="uat-sign-off">
  <h2>UAT Sign-Off</h2>
  <p class="section-note">Board data only; no per-issue fetch was performed for these issues. Dates: Not checked per issue.</p>
  {{template "boardTable" .UATSignOff}}
</section>

{{if .FetchFailed}}
<section class="report-section" id="fetch-failed">
  <h2>In Development — Fetch Failed</h2>
  <p class="section-note">Per-issue details could not be fetched or parsed for these In Development issues.</p>
  {{template "failureTable" (failureData $.BaseURL .FetchFailed)}}
</section>
{{else}}
<section class="report-section" id="fetch-failed">
  <h2>In Development — Fetch Failed</h2>
  <p class="section-note">Per-issue details were fetched and parsed for all In Development issues.</p>
  {{template "failureTable" (failureData $.BaseURL .FetchFailed)}}
</section>
{{end}}

<footer>{{.Title}} — generated automatically from Jira board data.</footer>
</main>
</body>
</html>
{{define "issueTable"}}
<div class="table-wrap">
<table>
  <thead>
    <tr>
      <th scope="col">Key</th>
      <th scope="col">Summary</th>
      <th scope="col">Status</th>
      <th scope="col">Planned UAT</th>
      <th scope="col">Amended UAT</th>
      <th scope="col">Actual UAT</th>
      <th scope="col">Effective UAT</th>
      <th scope="col">Delta</th>
      <th scope="col">Jira</th>
    </tr>
  </thead>
  <tbody>
    {{if .}}
    {{range .}}
    <tr>
      <td class="key"><a href="{{.JiraURL}}" target="_blank" rel="noopener noreferrer">{{.Key}}</a></td>
      <td class="summary">{{if .Summary}}{{.Summary}}{{else}}—{{end}}</td>
      <td>{{.Status}}</td>
      <td class="date">{{orDash .PlannedUAT}}</td>
      <td class="date">{{orDash .AmendedUAT}}</td>
      <td class="date">{{orDash .ActualUAT}}</td>
      <td class="date">
        {{if .HasEffective}}{{.EffectiveUAT}}{{if .EffectiveSource}} <span class="badge badge-{{.EffectiveSource}}">{{sourceLabel .EffectiveSource}}</span>{{end}}{{else}}—{{end}}
        {{if .Notes}}<div class="notes">{{range .Notes}}<span class="note-item">{{.}}</span>{{end}}</div>{{end}}
      </td>
      <td class="delta{{if lt .DeltaDays 0}} overdue{{else if eq .DeltaDays 0}} due-today{{end}}">{{if .HasEffective}}{{deltaText .}}{{else}}—{{end}}</td>
      <td><a href="{{.JiraURL}}" target="_blank" rel="noopener noreferrer">Open in Jira</a></td>
    </tr>
    {{end}}
    {{else}}
    <tr><td class="empty" colspan="9">None</td></tr>
    {{end}}
  </tbody>
</table>
</div>
{{end}}
{{define "boardTable"}}
<div class="table-wrap">
<table>
  <thead>
    <tr>
      <th scope="col">Key</th>
      <th scope="col">Summary</th>
      <th scope="col">Status</th>
      <th scope="col">Jira</th>
    </tr>
  </thead>
  <tbody>
    {{if .}}
    {{range .}}
    <tr>
      <td class="key"><a href="{{.JiraURL}}" target="_blank" rel="noopener noreferrer">{{.Key}}</a></td>
      <td class="summary">{{summaryLabel .Summary}}</td>
      <td>{{.Status}}</td>
      <td><a href="{{.JiraURL}}" target="_blank" rel="noopener noreferrer">Open in Jira</a></td>
    </tr>
    {{end}}
    {{else}}
    <tr><td class="empty" colspan="4">None</td></tr>
    {{end}}
  </tbody>
</table>
</div>
{{end}}
{{define "failureTable"}}
<div class="table-wrap">
<table>
  <thead>
    <tr>
      <th scope="col">Key</th>
      <th scope="col">Summary</th>
      <th scope="col">Error</th>
      <th scope="col">Jira</th>
    </tr>
  </thead>
  <tbody>
    {{if .Failures}}
    {{range .Failures}}
    <tr>
      <td class="key"><a href="{{jiraLink $.BaseURL .Key}}" target="_blank" rel="noopener noreferrer">{{.Key}}</a></td>
      <td class="summary">{{if .Summary}}{{.Summary}}{{else}}—{{end}}</td>
      <td>{{.Error}}</td>
      <td><a href="{{jiraLink $.BaseURL .Key}}" target="_blank" rel="noopener noreferrer">Open in Jira</a></td>
    </tr>
    {{end}}
    {{else}}
    <tr><td class="empty" colspan="4">None</td></tr>
    {{end}}
  </tbody>
</table>
</div>
{{end}}
`
