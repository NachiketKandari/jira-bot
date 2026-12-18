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
  --purple: #5925dc;
  --purple-bg: #f4f3ff;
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
main { max-width: 1600px; margin: 0 auto; }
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
.filter-panel { margin-top: 14px; border: 1px solid var(--border); border-radius: 6px; padding: 10px 12px; background: #fbfcfd; }
.filter-search-row { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; }
.filter-search-row label { font-weight: 600; color: var(--text); }
.filter-search-row input { border: 1px solid var(--border); border-radius: 4px; padding: 5px 8px; min-width: 260px; font-size: 13px; }
.filter-groups { display: grid; grid-template-columns: repeat(auto-fit, minmax(220px, 1fr)); gap: 8px 14px; margin-top: 10px; }
.filter-group { border: 1px solid var(--border); border-radius: 5px; padding: 6px 9px; background: var(--card); }
.filter-group summary { cursor: pointer; font-weight: 600; color: var(--text); }
.filter-group-name { color: var(--muted); font-weight: 400; font-size: 12px; }
.filter-options { display: flex; flex-direction: column; gap: 4px; margin-top: 8px; max-height: 220px; overflow: auto; }
.filter-option { display: flex; align-items: center; gap: 6px; font-weight: 400; cursor: pointer; color: var(--text); }
.filter-count { color: var(--muted); font-size: 12px; }
.filter-actions { margin-top: 8px; display: flex; gap: 6px; }
.filter-actions button { border: 1px solid var(--border); background: var(--card); color: var(--text); border-radius: 4px; padding: 3px 8px; cursor: pointer; font-size: 12px; }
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
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: 12px;
  margin-bottom: 20px;
}
.card {
  background: var(--card);
  border: 1px solid var(--border);
  border-top: 4px solid var(--border);
  border-radius: 8px;
  padding: 12px 14px;
}
.card .label { font-size: 11px; font-weight: 600; text-transform: uppercase; letter-spacing: 0.03em; color: var(--muted); }
.card .count { font-size: 26px; font-weight: 700; margin-top: 4px; }
.card.total { border-top-color: var(--slate); background: var(--slate-bg); }
.card.total .count, .card.total .label { color: var(--slate); }
.card.miss { border-top-color: var(--red); background: var(--red-bg); }
.card.miss .count, .card.miss .label { color: var(--red); }
.card.today { border-top-color: var(--orange); background: var(--orange-bg); }
.card.today .count, .card.today .label { color: var(--orange); }
.card.window { border-top-color: var(--blue); background: var(--blue-bg); }
.card.window .count, .card.window .label { color: var(--blue); }
.card.future { border-top-color: var(--purple); background: var(--purple-bg); }
.card.future .count, .card.future .label { color: var(--purple); }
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
.breakdown-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(320px, 1fr)); gap: 18px; }
.breakdown-grid h3 { margin: 0 0 4px; font-size: 15px; }
.table-wrap { overflow-x: auto; }
table { width: 100%; border-collapse: collapse; font-size: 13px; }
th, td { padding: 7px 9px; border-bottom: 1px solid var(--border); text-align: left; vertical-align: top; }
thead th { background: #f8fafc; font-size: 11px; text-transform: uppercase; letter-spacing: 0.02em; color: var(--muted); white-space: nowrap; }
tbody tr:last-child td { border-bottom: none; }
tbody tr:hover { background: #fafbfc; }
td.key { white-space: nowrap; font-weight: 600; }
td.summary { min-width: 220px; }
td.date { white-space: nowrap; font-variant-numeric: tabular-nums; }
td.delta { white-space: nowrap; }
td.empty { color: var(--muted); font-style: italic; padding: 14px 10px; }
.summary-table td:not(:first-child), .summary-table th:not(:first-child) { text-align: right; font-variant-numeric: tabular-nums; }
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
.notes { margin-top: 4px; color: var(--muted); font-size: 12px; font-weight: 400; white-space: normal; }
.note-item { display: block; }
.ok { color: var(--green); }
.overdue { color: var(--red); font-weight: 600; }
.due-today { color: var(--orange); font-weight: 600; }
footer { margin-top: 24px; color: var(--muted); font-size: 12px; text-align: center; }
@media print {
  body { background: #fff; padding: 0; font-size: 11px; }
  .filter-panel { display: none; }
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
{{$filters := filterGroups .}}
<header class="page-header">
  <h1>{{.Title}}</h1>
  <div class="meta">
    <span>Generated: <strong>{{formatTime .GeneratedAt}}</strong></span>
    <span>Today: <strong>{{.Today}}</strong></span>
    <span>Lookahead window: <strong>{{.WindowLabel}}</strong></span>
    {{if .ScopeLabel}}<span>Scope: <strong>{{.ScopeLabel}}</strong></span>{{end}}
    {{if $filters}}<span class="print-only">Filters: <strong id="filter-print-summary">All</strong></span>{{end}}
  </div>
  {{if $filters}}
  <div class="filter-panel" id="report-filters" role="group" aria-label="Filter issues" hidden>
    <div class="filter-search-row">
      <label for="filter-search">Search</label>
      <input type="search" id="filter-search" placeholder="Key, summary, developer, team, status...">
    </div>
    <div class="filter-groups">
      {{range $filters}}
      {{$group := .}}
      <details class="filter-group" data-filter-group="{{.Key}}"{{if eq .Key "assignee"}} open{{end}}>
        <summary>{{.Label}} <span class="filter-group-name">({{len .Options}})</span></summary>
        <div class="filter-options">
          {{range .Options}}
          <label class="filter-option"><input type="checkbox" class="filter-checkbox" data-filter="{{$group.Key}}" value="{{.Value}}" checked> <span>{{.Label}}</span> <span class="filter-count">({{.Count}})</span></label>
          {{end}}
        </div>
        <div class="filter-actions">
          <button type="button" class="filter-action" data-filter-action="all" data-filter="{{.Key}}">Select all</button>
          <button type="button" class="filter-action" data-filter-action="none" data-filter="{{.Key}}">Clear all</button>
        </div>
      </details>
      {{end}}
    </div>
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
  <div class="card total"><div class="label">All Scoped Issues</div><div class="count" data-count-section="all-issues">{{.Counts.Total}}</div></div>
  <div class="card total"><div class="label">In Development</div><div class="count" data-count-stage="in_development">{{.Counts.InDevelopment}}</div></div>
  <div class="card miss"><div class="label">UAT Miss</div><div class="count" data-count-section="uat-miss">{{.Counts.UATMiss}}</div></div>
  <div class="card today"><div class="label">Due Today</div><div class="count" data-count-section="due-today">{{.Counts.DueToday}}</div></div>
  <div class="card window"><div class="label">UAT Window</div><div class="count" data-count-section="uat-window">{{.Counts.UATWindow}}</div></div>
  <div class="card future"><div class="label">Future UAT</div><div class="count" data-count-section="future-uat">{{.Counts.FutureUAT}}</div></div>
  <div class="card nodate"><div class="label">No UAT Date</div><div class="count" data-count-section="no-uat-date">{{.Counts.NoUATDate}}</div></div>
  <div class="card infosec"><div class="label">InfoSec</div><div class="count" data-count-section="infosec">{{.Counts.InfoSec}}</div></div>
  <div class="card signoff"><div class="label">UAT Sign-Off</div><div class="count" data-count-section="uat-sign-off">{{.Counts.UATSignOff}}</div></div>
  <div class="card failed"><div class="label">Fetch Failed</div><div class="count" data-count-section="fetch-failed">{{.Counts.FetchFailed}}</div></div>
</div>

{{if or .StatusCounts .TeamCounts}}
<section class="report-section" id="breakdowns">
  <h2>Manager Breakdown</h2>
  <p class="section-note">All scoped issues grouped by workflow status and delivery team. Counts follow the active filters.</p>
  <div class="breakdown-grid">
    {{if .StatusCounts}}
    <div>
      <h3>Status Breakdown</h3>
      <div class="table-wrap">
      <table class="summary-table">
        <thead><tr><th scope="col">Status</th><th scope="col">Count</th></tr></thead>
        <tbody>
          {{range .StatusCounts}}
          <tr><td>{{.Status}}</td><td data-count-status="{{.Status}}">{{.Count}}</td></tr>
          {{end}}
        </tbody>
      </table>
      </div>
    </div>
    {{end}}
    {{if .TeamCounts}}
    <div>
      <h3>Delivery Team Breakdown</h3>
      <div class="table-wrap">
      <table class="summary-table">
        <thead><tr><th scope="col">Delivery Team</th><th scope="col">Total</th><th scope="col">In Development</th><th scope="col">InfoSec</th><th scope="col">UAT Sign-Off</th><th scope="col">Other</th></tr></thead>
        <tbody>
          {{range .TeamCounts}}
          <tr>
            <td>{{.Team}}</td>
            <td data-team-count="{{.Team}}" data-team-stage="total">{{.Total}}</td>
            <td data-team-count="{{.Team}}" data-team-stage="in_development">{{.InDevelopment}}</td>
            <td data-team-count="{{.Team}}" data-team-stage="infosec">{{.InfoSec}}</td>
            <td data-team-count="{{.Team}}" data-team-stage="uat_sign_off">{{.UATSignOff}}</td>
            <td data-team-count="{{.Team}}" data-team-stage="other">{{.Other}}</td>
          </tr>
          {{end}}
        </tbody>
      </table>
      </div>
    </div>
    {{end}}
  </div>
</section>
{{end}}

<section class="report-section" id="all-issues">
  <h2>All Scoped Issues</h2>
  <p class="section-note">Complete manager view: every scoped issue across statuses, teams, UAT dates and workflows.</p>
  {{template "allIssuesTable" .AllIssues}}
</section>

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

<section class="report-section" id="future-uat">
  <h2>Future UAT (In Development)</h2>
  <p class="section-note">In Development issues whose effective UAT date is beyond the lookahead window.</p>
  {{template "issueTable" .FutureUAT}}
</section>

<section class="report-section" id="no-uat-date">
  <h2>No UAT Date (In Development)</h2>
  <p class="section-note">In Development issues with no valid planned or amended UAT date.</p>
  {{template "issueTable" .NoUATDate}}
</section>

<section class="report-section" id="infosec">
  <h2>InfoSec — Sign-off Required</h2>
  <p class="section-note">All InfoSec issues enriched with developer, delivery team, UAT dates, InfoSec status and sign-off date.</p>
  {{template "boardTable" .InfoSec}}
</section>

<section class="report-section" id="uat-sign-off">
  <h2>UAT Sign-Off</h2>
  <p class="section-note">All UAT Sign-Off issues enriched with developer, delivery team, UAT dates, InfoSec status and sign-off date.</p>
  {{template "boardTable" .UATSignOff}}
</section>

<section class="report-section" id="fetch-failed">
  <h2>Fetch Failed</h2>
  {{if .FetchFailed}}
  <p class="section-note">Per-issue details could not be fetched or parsed for these issues.</p>
  {{else}}
  <p class="section-note">Per-issue details were fetched and parsed for all tracked issues.</p>
  {{end}}
  {{template "failureTable" (failureData $.BaseURL .FetchFailed)}}
</section>

<footer>{{.Title}} — generated automatically from Jira board data.</footer>
</main>
{{if $filters}}
<script>
(function () {
  var panel = document.getElementById('report-filters');
  if (!panel) return;
  var checkboxes = Array.prototype.slice.call(document.querySelectorAll('.filter-checkbox'));
  if (!checkboxes.length) return;
  panel.hidden = false;
  var rows = Array.prototype.slice.call(document.querySelectorAll('tr[data-assignee]'));
  var allRows = Array.prototype.slice.call(document.querySelectorAll('#all-issues tbody tr[data-assignee]'));
  var search = document.getElementById('filter-search');
  var printSummary = document.getElementById('filter-print-summary');
  var keys = ['assignee', 'team', 'status', 'type', 'priority', 'feature', 'category', 'product'];
  var groupLabels = {
    assignee: 'Developer',
    team: 'Delivery Team',
    status: 'Status',
    type: 'Issue Type',
    priority: 'Priority',
    feature: 'Business Feature',
    category: 'Request Category',
    product: 'Product'
  };
  var groups = {};
  keys.forEach(function (key) { groups[key] = []; });
  checkboxes.forEach(function (box) {
    var key = box.getAttribute('data-filter');
    if (!groups[key]) groups[key] = [];
    groups[key].push(box);
  });

  function applyFilters() {
    var active = {};
    var summaryParts = [];
    var filtered = false;
    keys.forEach(function (key) {
      var boxes = groups[key];
      if (!boxes || !boxes.length) return;
      var selected = Object.create(null);
      var selectedCount = 0;
      boxes.forEach(function (box) {
        if (box.checked) {
          selected[box.value] = true;
          selectedCount++;
        }
      });
      active[key] = selected;
      if (selectedCount !== boxes.length) {
        filtered = true;
        var text = selectedCount === 0 ? 'None' : selectedCount + '/' + boxes.length;
        summaryParts.push(groupLabels[key] + ': ' + text);
      }
    });
    var query = search ? search.value.trim() : '';
    var lowerQuery = query.toLowerCase();
    if (lowerQuery) filtered = true;

    rows.forEach(function (row) {
      var show = true;
      for (var i = 0; i < keys.length; i++) {
        var key = keys[i];
        if (!active[key]) continue;
        var value = row.getAttribute('data-' + key) || '';
        if (!active[key][value]) {
          show = false;
          break;
        }
      }
      if (show && lowerQuery) {
        var haystack = (row.getAttribute('data-search') || row.textContent || '').toLowerCase();
        if (haystack.indexOf(lowerQuery) === -1) show = false;
      }
      row.hidden = !show;
    });

    if (printSummary) {
      var summary = 'All';
      if (filtered) {
        var parts = summaryParts.slice();
        if (query) parts.push('Search: ' + query);
        summary = parts.join('; ');
      }
      printSummary.textContent = summary;
    }

    document.querySelectorAll('[data-count-section]').forEach(function (el) {
      var section = document.getElementById(el.getAttribute('data-count-section'));
      var count = section ? section.querySelectorAll('tbody tr[data-assignee]:not([hidden])').length : 0;
      el.textContent = String(count);
    });
    document.querySelectorAll('[data-count-status]').forEach(function (el) {
      var status = el.getAttribute('data-count-status');
      var count = 0;
      allRows.forEach(function (row) {
        if (!row.hidden && row.getAttribute('data-status') === status) count++;
      });
      el.textContent = String(count);
    });
    document.querySelectorAll('[data-count-stage]').forEach(function (el) {
      var stage = el.getAttribute('data-count-stage');
      var count = 0;
      allRows.forEach(function (row) {
        if (!row.hidden && row.getAttribute('data-stage') === stage) count++;
      });
      el.textContent = String(count);
    });
    document.querySelectorAll('[data-team-count]').forEach(function (el) {
      var team = el.getAttribute('data-team-count');
      var stage = el.getAttribute('data-team-stage');
      var count = 0;
      allRows.forEach(function (row) {
        if (row.hidden || row.getAttribute('data-team') !== team) return;
        if (stage === 'total' || row.getAttribute('data-stage') === stage) count++;
      });
      el.textContent = String(count);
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
          td.textContent = 'No issues match selected filters';
          empty.appendChild(td);
          tbody.appendChild(empty);
        }
      } else if (empty) {
        empty.remove();
      }
    });
  }

  checkboxes.forEach(function (box) { box.addEventListener('change', applyFilters); });
  document.querySelectorAll('[data-filter-action]').forEach(function (button) {
    button.addEventListener('click', function () {
      var key = button.getAttribute('data-filter');
      var action = button.getAttribute('data-filter-action');
      (groups[key] || []).forEach(function (box) { box.checked = action === 'all'; });
      applyFilters();
    });
  });
  if (search) {
    search.addEventListener('input', applyFilters);
    search.addEventListener('change', applyFilters);
  }
  applyFilters();
})();
</script>
{{end}}
</body>
</html>
{{define "rowAttrs"}}data-assignee="{{developerName .AssigneeName .Assignee}}" data-team="{{dimensionValue .DeliveryTeam}}" data-status="{{dimensionValue .Status}}" data-stage="{{.Stage}}" data-type="{{dimensionValue .IssueType}}" data-priority="{{dimensionValue .Priority}}" data-feature="{{dimensionValue .BusinessFeature}}" data-category="{{dimensionValue .RequestCategory}}" data-product="{{dimensionValue .Product}}" data-search="{{searchText .}}"{{end}}
{{define "failureAttrs"}}data-assignee="{{developerName .AssigneeName .Assignee}}" data-team="{{dimensionValue .DeliveryTeam}}" data-status="{{dimensionValue .Status}}" data-stage="{{.Stage}}" data-type="{{dimensionValue .IssueType}}" data-priority="{{dimensionValue .Priority}}" data-feature="{{dimensionValue .BusinessFeature}}" data-category="{{dimensionValue .RequestCategory}}" data-product="{{dimensionValue .Product}}" data-search="{{failureSearchText .}}"{{end}}
{{define "effectiveCell"}}
        {{if .HasEffective}}{{.EffectiveUAT}}{{if .EffectiveSource}} <span class="badge badge-{{.EffectiveSource}}">{{sourceLabel .EffectiveSource}}</span>{{end}}{{else}}—{{end}}
        {{if .Notes}}<div class="notes">{{range .Notes}}<span class="note-item">{{.}}</span>{{end}}</div>{{end}}
{{end}}
{{define "deltaCell"}}<td class="delta{{if lt .DeltaDays 0}} overdue{{else if eq .DeltaDays 0}} due-today{{end}}">{{if .HasEffective}}{{deltaText .}}{{else}}—{{end}}</td>{{end}}
{{define "allIssuesTable"}}
<div class="table-wrap">
<table>
  <thead>
    <tr>
      <th scope="col">Key</th>
      <th scope="col">Summary</th>
      <th scope="col">Status</th>
      <th scope="col">Developer</th>
      <th scope="col">Issue Type</th>
      <th scope="col">Priority</th>
      <th scope="col">Story Points</th>
      <th scope="col">Delivery Team</th>
      <th scope="col">Epic</th>
      <th scope="col">Planned UAT</th>
      <th scope="col">Amended UAT</th>
      <th scope="col">Actual UAT Date</th>
      <th scope="col">Effective UAT</th>
      <th scope="col">Delta</th>
      <th scope="col">InfoSec Status</th>
      <th scope="col">InfoSec Sign-Off Date</th>
      <th scope="col">Request Category</th>
      <th scope="col">Business Feature</th>
      <th scope="col">Product</th>
    </tr>
  </thead>
  <tbody>
    {{if .}}
    {{range .}}
    <tr {{template "rowAttrs" .}}>
      <td class="key"><a href="{{.JiraURL}}" target="_blank" rel="noopener noreferrer">{{.Key}}</a></td>
      <td class="summary">{{if .Summary}}{{.Summary}}{{else}}—{{end}}</td>
      <td>{{orDash .Status}}</td>
      <td class="assignee">{{developerName .AssigneeName .Assignee}}</td>
      <td>{{orDash .IssueType}}</td>
      <td>{{orDash .Priority}}</td>
      <td>{{orDash .StoryPoints}}</td>
      <td>{{orDash .DeliveryTeam}}</td>
      <td>{{orDash .Epic}}</td>
      <td class="date">{{orDash .PlannedUAT}}</td>
      <td class="date">{{orDash .AmendedUAT}}</td>
      <td class="date">{{orDash .ActualUAT}}</td>
      <td class="date">{{template "effectiveCell" .}}</td>
      {{template "deltaCell" .}}
      <td>{{orDash .InfoSecStatus}}</td>
      <td class="date">{{orDash .InfoSecSignOffDate}}</td>
      <td>{{orDash .RequestCategory}}</td>
      <td>{{orDash .BusinessFeature}}</td>
      <td>{{orDash .Product}}</td>
    </tr>
    {{end}}
    {{else}}
    <tr><td class="empty" colspan="19">None</td></tr>
    {{end}}
  </tbody>
</table>
</div>
{{end}}
{{define "issueTable"}}
<div class="table-wrap">
<table>
  <thead>
    <tr>
      <th scope="col">Key</th>
      <th scope="col">Summary</th>
      <th scope="col">Developer</th>
      <th scope="col">Issue Type</th>
      <th scope="col">Priority</th>
      <th scope="col">Delivery Team</th>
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
    <tr {{template "rowAttrs" .}}>
      <td class="key"><a href="{{.JiraURL}}" target="_blank" rel="noopener noreferrer">{{.Key}}</a></td>
      <td class="summary">{{if .Summary}}{{.Summary}}{{else}}—{{end}}</td>
      <td class="assignee">{{developerName .AssigneeName .Assignee}}</td>
      <td>{{orDash .IssueType}}</td>
      <td>{{orDash .Priority}}</td>
      <td>{{orDash .DeliveryTeam}}</td>
      <td>{{.Status}}</td>
      <td class="date">{{orDash .PlannedUAT}}</td>
      <td class="date">{{orDash .AmendedUAT}}</td>
      <td class="date">{{orDash .ActualUAT}}</td>
      <td class="date">{{template "effectiveCell" .}}</td>
      {{template "deltaCell" .}}
    </tr>
    {{end}}
    {{else}}
    <tr><td class="empty" colspan="12">None</td></tr>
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
      <th scope="col">Issue Type</th>
      <th scope="col">Priority</th>
      <th scope="col">Delivery Team</th>
      <th scope="col">Status</th>
      <th scope="col">Planned UAT</th>
      <th scope="col">Amended UAT</th>
      <th scope="col">Actual UAT Date</th>
      <th scope="col">Effective UAT</th>
      <th scope="col">InfoSec Status</th>
      <th scope="col">InfoSec Sign-Off Date</th>
    </tr>
  </thead>
  <tbody>
    {{if .}}
    {{range .}}
    <tr {{template "rowAttrs" .}}>
      <td class="key"><a href="{{.JiraURL}}" target="_blank" rel="noopener noreferrer">{{.Key}}</a></td>
      <td class="summary">{{summaryLabel .Summary}}</td>
      <td class="assignee">{{developerName .AssigneeName .Assignee}}</td>
      <td>{{orDash .IssueType}}</td>
      <td>{{orDash .Priority}}</td>
      <td>{{orDash .DeliveryTeam}}</td>
      <td>{{.Status}}</td>
      <td class="date">{{orDash .PlannedUAT}}</td>
      <td class="date">{{orDash .AmendedUAT}}</td>
      <td class="date">{{orDash .ActualUAT}}</td>
      <td class="date">{{template "effectiveCell" .}}</td>
      <td>{{orDash .InfoSecStatus}}</td>
      <td class="date">{{orDash .InfoSecSignOffDate}}</td>
    </tr>
    {{end}}
    {{else}}
    <tr><td class="empty" colspan="13">None</td></tr>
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
      <th scope="col">Delivery Team</th>
      <th scope="col">Status</th>
      <th scope="col">Error</th>
    </tr>
  </thead>
  <tbody>
    {{if .Failures}}
    {{range .Failures}}
    <tr {{template "failureAttrs" .}}>
      <td class="key"><a href="{{jiraLink $.BaseURL .Key}}" target="_blank" rel="noopener noreferrer">{{.Key}}</a></td>
      <td class="summary">{{if .Summary}}{{.Summary}}{{else}}—{{end}}</td>
      <td class="assignee">{{developerName .AssigneeName .Assignee}}</td>
      <td>{{orDash .DeliveryTeam}}</td>
      <td>{{orDash .Status}}</td>
      <td>{{.Error}}</td>
    </tr>
    {{end}}
    {{else}}
    <tr><td class="empty" colspan="6">None</td></tr>
    {{end}}
  </tbody>
</table>
</div>
{{end}}
`
