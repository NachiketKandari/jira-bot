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
.assignee-filter { margin-top: 14px; }
.assignee-filter details { border: 1px solid var(--border); border-radius: 6px; padding: 8px 12px; background: #fbfcfd; }
.assignee-filter summary { cursor: pointer; font-weight: 600; color: var(--text); }
.assignee-options { display: flex; flex-wrap: wrap; gap: 6px 16px; margin-top: 10px; }
.assignee-option { display: inline-flex; align-items: center; gap: 6px; font-weight: 400; cursor: pointer; color: var(--text); }
.assignee-count { color: var(--muted); font-size: 12px; }
.assignee-actions { margin-top: 10px; display: flex; gap: 8px; }
.assignee-actions button { border: 1px solid var(--border); background: var(--card); color: var(--text); border-radius: 4px; padding: 4px 10px; cursor: pointer; font-size: 12px; }
tr[hidden] { display: none !important; }
.sr-only { position: absolute; width: 1px; height: 1px; padding: 0; margin: -1px; overflow: hidden; clip: rect(0, 0, 0, 0); white-space: nowrap; border: 0; }
.print-only { display: none; }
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
  .assignee-filter { display: none; }
  .print-only { display: inline; }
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
{{$assignees := assigneeOptions .}}
<header class="page-header">
  <h1>{{.Title}}</h1>
  <div class="meta">
    <span>Generated: <strong>{{formatTime .GeneratedAt}}</strong></span>
    <span>Today: <strong>{{.Today}}</strong></span>
    <span>Lookahead window: <strong>{{.WindowLabel}}</strong></span>
    {{if .ScopeLabel}}<span>Scope: <strong>{{.ScopeLabel}}</strong></span>{{end}}
    {{if $assignees}}<span class="print-only">Developer filter: <strong id="assignee-print-label">All</strong></span>{{end}}
  </div>
  {{if $assignees}}
  <div class="assignee-filter" id="assignee-filter" role="group" aria-label="Filter by developer" hidden>
    <details>
      <summary>Developer filter: <strong id="assignee-filter-label" aria-live="polite">All</strong></summary>
      <div class="assignee-options">
        {{range $assignees}}
        <label class="assignee-option"><input type="checkbox" class="assignee-checkbox" value="{{.Value}}" checked> <span>{{.Label}}</span> <span class="assignee-count">({{.Count}})</span></label>
        {{end}}
      </div>
      <div class="assignee-actions">
        <button type="button" id="assignee-select-all">Select all</button>
        <button type="button" id="assignee-select-none">Clear all</button>
      </div>
    </details>
  </div>
  {{end}}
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
  <div class="card miss"><div class="label">UAT Miss</div><div class="count" data-count-section="uat-miss">{{.Counts.UATMiss}}</div></div>
  <div class="card today"><div class="label">Going to be UAT miss - Due Today</div><div class="count" data-count-section="due-today">{{.Counts.DueToday}}</div></div>
  <div class="card window"><div class="label">UAT Window (tomorrow / weekend + Monday)</div><div class="count" data-count-section="uat-window">{{.Counts.UATWindow}}</div></div>
  <div class="card nodate"><div class="label">No UAT Date</div><div class="count" data-count-section="no-uat-date">{{.Counts.NoUATDate}}</div></div>
  <div class="card infosec"><div class="label">InfoSec</div><div class="count" data-count-section="infosec">{{.Counts.InfoSec}}</div></div>
  <div class="card signoff"><div class="label">UAT Sign-Off</div><div class="count" data-count-section="uat-sign-off">{{.Counts.UATSignOff}}</div></div>
  <div class="card failed"><div class="label">Fetch Failed</div><div class="count" data-count-section="fetch-failed">{{.Counts.FetchFailed}}</div></div>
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
  <p class="section-note">Per-issue details fetched for Actual UAT Date, InfoSec Sign-Off Date and Developer.</p>
  {{template "boardTable" .InfoSec}}
</section>

<section class="report-section" id="uat-sign-off">
  <h2>UAT Sign-Off</h2>
  <p class="section-note">Per-issue details fetched for Actual UAT Date, InfoSec Sign-Off Date and Developer.</p>
  {{template "boardTable" .UATSignOff}}
</section>

{{if .FetchFailed}}
<section class="report-section" id="fetch-failed">
  <h2>Fetch Failed</h2>
  <p class="section-note">Per-issue details could not be fetched or parsed for these issues.</p>
  {{template "failureTable" (failureData $.BaseURL .FetchFailed)}}
</section>
{{else}}
<section class="report-section" id="fetch-failed">
  <h2>Fetch Failed</h2>
  <p class="section-note">Per-issue details were fetched and parsed for all tracked issues.</p>
  {{template "failureTable" (failureData $.BaseURL .FetchFailed)}}
</section>
{{end}}

<footer>{{.Title}} — generated automatically from Jira board data.</footer>
</main>
{{if $assignees}}
<script>
(function () {
  var boxes = Array.prototype.slice.call(document.querySelectorAll('.assignee-checkbox'));
  if (!boxes.length) return;
  var filter = document.getElementById('assignee-filter');
  if (filter) filter.hidden = false;
  var rows = Array.prototype.slice.call(document.querySelectorAll('tr[data-assignee]'));
  var label = document.getElementById('assignee-filter-label');
  var printLabel = document.getElementById('assignee-print-label');
  var selectAll = document.getElementById('assignee-select-all');
  var selectNone = document.getElementById('assignee-select-none');

  function applyFilter() {
    var selected = Object.create(null);
    var selectedCount = 0;
    boxes.forEach(function (box) {
      if (box.checked) {
        selected[box.value] = true;
        selectedCount++;
      }
    });
    var labelText = 'All';
    if (selectedCount === 0) {
      labelText = 'None';
    } else if (selectedCount !== boxes.length) {
      labelText = selectedCount + ' of ' + boxes.length + ' selected';
    }
    if (label) label.textContent = labelText;
    if (printLabel) printLabel.textContent = labelText;
    rows.forEach(function (row) {
      row.hidden = !selected[row.getAttribute('data-assignee')];
    });
    document.querySelectorAll('[data-count-section]').forEach(function (el) {
      var section = document.getElementById(el.getAttribute('data-count-section'));
      var visible = section ? section.querySelectorAll('tr[data-assignee]:not([hidden])').length : 0;
      el.textContent = String(visible);
    });
    document.querySelectorAll('table').forEach(function (table) {
      var tbody = table.querySelector('tbody');
      if (!tbody) return;
      var dataRows = tbody.querySelectorAll('tr[data-assignee]');
      if (!dataRows.length) return;
      var visible = tbody.querySelectorAll('tr[data-assignee]:not([hidden])').length;
      var empty = tbody.querySelector('tr.filter-empty');
      if (visible === 0) {
        if (!empty) {
          empty = document.createElement('tr');
          empty.className = 'filter-empty';
          var td = document.createElement('td');
          td.className = 'empty';
          td.colSpan = table.querySelectorAll('thead th').length;
          td.textContent = 'No issues match selected developers';
          empty.appendChild(td);
          tbody.appendChild(empty);
        }
      } else if (empty) {
        empty.remove();
      }
    });
  }

  boxes.forEach(function (box) { box.addEventListener('change', applyFilter); });
  if (selectAll) {
    selectAll.addEventListener('click', function () {
      boxes.forEach(function (box) { box.checked = true; });
      applyFilter();
    });
  }
  if (selectNone) {
    selectNone.addEventListener('click', function () {
      boxes.forEach(function (box) { box.checked = false; });
      applyFilter();
    });
  }
  applyFilter();
})();
</script>
{{end}}
</body>
</html>
{{define "issueTable"}}
<div class="table-wrap">
<table>
  <thead>
    <tr>
      <th scope="col">Key</th>
      <th scope="col">Summary</th>
      <th scope="col">Developer</th>
      <th scope="col">Status</th>
      <th scope="col">Planned UAT</th>
      <th scope="col">Amended UAT</th>
      <th scope="col">Actual UAT Date</th>
      <th scope="col">Effective UAT</th>
      <th scope="col">Delta</th>
    </tr>
  </thead>
  <tbody>
    {{if .}}
    {{range .}}
    <tr data-assignee="{{developerName .AssigneeName .Assignee}}">
      <td class="key"><a href="{{.JiraURL}}" target="_blank" rel="noopener noreferrer">{{.Key}}</a></td>
      <td class="summary">{{if .Summary}}{{.Summary}}{{else}}—{{end}}</td>
      <td class="assignee">{{developerName .AssigneeName .Assignee}}</td>
      <td>{{.Status}}</td>
      <td class="date">{{orDash .PlannedUAT}}</td>
      <td class="date">{{orDash .AmendedUAT}}</td>
      <td class="date">{{orDash .ActualUAT}}</td>
      <td class="date">
        {{if .HasEffective}}{{.EffectiveUAT}}{{if .EffectiveSource}} <span class="badge badge-{{.EffectiveSource}}">{{sourceLabel .EffectiveSource}}</span>{{end}}{{else}}—{{end}}
        {{if .Notes}}<div class="notes">{{range .Notes}}<span class="note-item">{{.}}</span>{{end}}</div>{{end}}
      </td>
      <td class="delta{{if lt .DeltaDays 0}} overdue{{else if eq .DeltaDays 0}} due-today{{end}}">{{if .HasEffective}}{{deltaText .}}{{else}}—{{end}}</td>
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
      <th scope="col">Developer</th>
      <th scope="col">Status</th>
      <th scope="col">Actual UAT Date</th>
      <th scope="col">InfoSec Sign-Off Date</th>
    </tr>
  </thead>
  <tbody>
    {{if .}}
    {{range .}}
    <tr data-assignee="{{developerName .AssigneeName .Assignee}}">
      <td class="key"><a href="{{.JiraURL}}" target="_blank" rel="noopener noreferrer">{{.Key}}</a></td>
      <td class="summary">{{summaryLabel .Summary}}</td>
      <td class="assignee">{{developerName .AssigneeName .Assignee}}</td>
      <td>{{.Status}}</td>
      <td class="date">{{orDash .ActualUAT}}</td>
      <td class="date">{{orDash .InfoSecSignOffDate}}</td>
    </tr>
    {{end}}
    {{else}}
    <tr><td class="empty" colspan="6">None</td></tr>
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
      <th scope="col">Developer</th>
      <th scope="col">Error</th>
    </tr>
  </thead>
  <tbody>
    {{if .Failures}}
    {{range .Failures}}
    <tr data-assignee="{{developerName .AssigneeName .Assignee}}">
      <td class="key"><a href="{{jiraLink $.BaseURL .Key}}" target="_blank" rel="noopener noreferrer">{{.Key}}</a></td>
      <td class="summary">{{if .Summary}}{{.Summary}}{{else}}—{{end}}</td>
      <td class="assignee">{{developerName .AssigneeName .Assignee}}</td>
      <td>{{.Error}}</td>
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
