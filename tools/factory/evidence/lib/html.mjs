// Renders the evidence object as one self-contained page: inline CSS, no script, works from file://.
import { LOOKS } from './uiaudit.mjs';
import { byText, esc } from './util.mjs';

const CSS = `
:root{color-scheme:light dark;--bg:#fff;--fg:#1c2128;--mut:#59636e;--line:#d1d9e0;--card:#f6f8fa;--ok:#1a7f37;--bad:#cf222e;--warn:#9a6700;--link:#0969da}
@media(prefers-color-scheme:dark){:root{--bg:#0d1117;--fg:#e6edf3;--mut:#9198a1;--line:#30363d;--card:#161b22;--ok:#3fb950;--bad:#f85149;--warn:#d29922;--link:#58a6ff}}
body{margin:0;background:var(--bg);color:var(--fg);font:14px/1.5 system-ui,sans-serif}a{color:var(--link)}
.wrap{display:grid;grid-template-columns:14rem minmax(0,1fr);gap:1.5rem;max-width:90rem;margin:0 auto;padding:1rem}
nav{position:sticky;top:1rem;align-self:start;max-height:95vh;overflow:auto}nav ul{list-style:none;margin:0;padding:0}nav a{display:block;padding:.2rem 0}
@media(max-width:800px){.wrap{display:block}nav{position:static}}
h1,h2,h3{line-height:1.25}h2{border-bottom:1px solid var(--line);padding-bottom:.25rem;margin-top:2rem}
table{border-collapse:collapse;width:100%;margin:.5rem 0}th,td{border:1px solid var(--line);padding:.3rem .5rem;text-align:left;vertical-align:top}th{background:var(--card)}
pre{background:var(--card);border:1px solid var(--line);padding:.5rem;overflow:auto;white-space:pre-wrap;word-break:break-word}
.card,.box,details{background:var(--card);border:1px solid var(--line);border-radius:6px;padding:.5rem .75rem;margin:.5rem 0}
.box{border-left:4px solid var(--warn)}.notice{color:var(--warn);font-weight:600}
.passed,.pass{color:var(--ok)}.failed,.fail,.gap{color:var(--bad);font-weight:700}.flaky,.skipped,.warn{color:var(--warn)}
.thumbs{display:flex;flex-wrap:wrap;gap:.5rem;list-style:none;padding:0;margin:.25rem 0}.thumbs img{max-width:9rem;max-height:7rem;border:1px solid var(--line);display:block}
.missing{color:var(--bad)}code{font-family:ui-monospace,monospace;font-size:.9em}.num{text-align:right;white-space:nowrap}
`;

const dash = (v) => (v === null || v === undefined || v === '' ? 'unknown' : esc(v));
const dur = (ms) => (ms === null ? 'unknown' : ms >= 10000 ? (ms / 1000).toFixed(1) + ' s' : ms + ' ms');
const where = (t) => `${t.file}${t.line ? ':' + t.line : ''}`;
const badge = (s) => `<span class="${esc(s)}">${esc(s)}</span>`;
const list = (items) => (items.length ? esc(items.join(', ')) : '-');
const section = (id, title, body) => `<section id="${id}"><h2>${esc(title)}</h2>\n${body}\n</section>`;
const table = (head, rows) => `<table><thead><tr>${head.map((h) => `<th>${h}</th>`).join('')}</tr></thead><tbody>\n${rows.map((r) => `<tr>${r.map((c) => `<td>${c}</td>`).join('')}</tr>`).join('\n')}\n</tbody></table>`;
const details = (summary, body, open = false) => `<details${open ? ' open' : ''}><summary>${summary}</summary>${body}</details>`;

function attachmentItem(a) {
  const label = esc(a.name || a.path);
  const image = a.contentType.startsWith('image/');
  if (a.state === 'missing') return `<li class="missing">${image ? 'missing screenshot' : 'missing attachment'}: <code>${esc(a.path)}</code></li>`;
  if (!image) return `<li><a href="${esc(a.href)}">${label}</a> (${esc(a.contentType || 'file')})</li>`;
  return `<li><a href="${esc(a.href)}"><img loading="lazy" src="${esc(a.href)}" alt="${label}"></a></li>`;
}
const attachmentList = (list) => (list.length ? `<ul class="thumbs">${list.map(attachmentItem).join('')}</ul>` : '');

function header(ev) {
  const rev = ev.revision;
  return `<header><h1>Test evidence</h1>
<p>Revision: <code>${dash(rev.sha)}</code> · branch: <code>${dash(rev.branch)}</code> · generated ${esc(ev.generatedAt)}</p>
<p>Scope: ${ev.scope ? esc(ev.scope) : 'unknown'}</p></header>`;
}

function summary(ev) {
  const t = ev.totals, inv = ev.inventory;
  const rows = [['Tests', t.tests], ['Passed', t.passed], ['Failed (unexpected)', t.failed], ['Skipped', t.skipped], ['Flaky', t.flaky],
    ['Shards', t.shards], ['Wall time (longest shard)', dur(t.wallMs)], ['Summed shard time', dur(t.summedMs)]];
  const gaps = inv.rows.length ? `<p class="${inv.gaps ? 'gap' : 'pass'}">UI state coverage gaps: ${inv.gaps} of ${inv.rows.length} screens.</p>` : '';
  const verdict = ev.uiauditVerdict ? `<p>UI audit verdict: ${badge(ev.uiauditVerdict.toLowerCase())}</p>` : '';
  return section('summary', 'Totals', `${table(['Measure', 'Value'], rows.map(([k, v]) => [esc(k), String(v === 'unknown' ? v : esc(v))]))}${gaps}${verdict}`);
}

function failures(ev) {
  const bad = ev.tests.filter((t) => t.status === 'failed' || t.status === 'flaky')
    .sort((a, b) => (a.status === b.status ? byText('file', 'line', 'title')(a, b) : a.status === 'failed' ? -1 : 1));
  const items = bad.map((t) => `<article class="card"><h3>${esc(where(t))} - ${esc(t.title)}</h3>
<p>${badge(t.status)} · retries: ${t.retries} · ${dur(t.durationMs)} · shard ${t.shard + 1}</p>
${t.error ? `<pre>${esc(t.error)}</pre>` : '<p>No error message recorded.</p>'}${attachmentList(t.attachments)}</article>`);
  return section('failures', 'Failures and flaky tests', items.length ? items.join('\n') : ev.totals.tests ? '<p class="pass">No failed or flaky tests.</p>' : '<p>No e2e results were given.</p>');
}

function slowest(ev) {
  const top = ev.tests.filter((t) => t.status !== 'skipped').sort((a, b) => b.durationMs - a.durationMs || byText('file', 'line', 'title')(a, b)).slice(0, 15);
  const body = top.length ? table(['Test', 'Status', 'Duration'], top.map((t) => [`${esc(where(t))} - ${esc(t.title)}`, badge(t.status), `<span class="num">${dur(t.durationMs)}</span>`])) : '<p>No timing data.</p>';
  return section('slowest', 'Slowest 15 tests', body);
}

function specsTable(ev) {
  const noMatrix = ev.inventory.hasMatrix ? '' : '<p class="notice">No matrix was given, so the area and backlog columns are unknown.</p>';
  const rows = ev.specs.map((s) => [esc(s.file), String(s.tests), badge(s.status), `<span class="num">${dur(s.durationMs)}</span>`, s.areas ? list(s.areas) : 'unknown', s.backlog ? list(s.backlog) : 'unknown']);
  return section('specs', 'Specs', noMatrix + (rows.length ? table(['Spec', 'Tests', 'Status', 'Duration', 'Area(s)', 'Backlog'], rows) : '<p>No e2e specs.</p>'));
}

function lookCell(l) {
  if (l.status !== 'checked') return `<span class="gap">${esc(l.status === 'none' ? 'not captured' : l.status)}</span>`;
  const state = l.errors ? `<span class="fail">fail</span>` : `<span class="pass">pass</span>`;
  return `${state} ${l.errors} err, ${l.warnings} warn`;
}

function inventoryRow(r, inv) {
  const cells = [`<a id="screen-${esc(r.id)}"></a><code>${esc(r.id)}</code>`];
  if (inv.hasMatrix) cells.push(r.areas ? list(r.areas) : '-');
  if (inv.hasUiaudit) {
    const got = LOOKS.filter((k) => r.looks[k].status === 'checked').length;
    cells.push(`${got} of 4`, LOOKS.map((k) => `${esc(k)}: ${lookCell(r.looks[k])}`).join('<br>'));
  }
  if (inv.hasMatrix) cells.push(r.specs.length ? r.specs.map((s) => `<code>${esc(s.spec)}</code> ${badge(s.status)}`).join('<br>') : '-');
  const shots = LOOKS.filter((k) => r.looks[k].shot).map((k) => `<li><a href="${esc(r.looks[k].shot.href)}" title="${esc(k)}"><img loading="lazy" src="${esc(r.looks[k].shot.href)}" alt="${esc(r.id)} ${esc(k)}"></a></li>`);
  const e2e = r.e2eShots.slice(0, 6).map((h) => `<li><a href="${esc(h)}"><img loading="lazy" src="${esc(h)}" alt="e2e screenshot for ${esc(r.id)}"></a></li>`);
  cells.push(shots.length || e2e.length ? `<ul class="thumbs">${shots.join('')}${e2e.join('')}</ul>${r.e2eShots.length > 6 ? `+${r.e2eShots.length - 6} more e2e screenshots` : ''}` : '-');
  cells.push(r.gaps.length ? `<span class="gap">COVERAGE GAP</span><ul>${r.gaps.map((g) => `<li>${esc(g)}</li>`).join('')}</ul>` : 'ok');
  return cells;
}

function inventory(ev) {
  const inv = ev.inventory;
  const notes = [];
  if (!inv.hasMatrix) notes.push('No matrix was given: the area and linked-spec columns are left out, and a screen without an e2e spec cannot be flagged.');
  if (!inv.hasUiaudit) notes.push('No uiaudit folder was given: looks captured, uiaudit results and screenshots are left out.');
  const head = ['Screen', ...(inv.hasMatrix ? ['Areas'] : []), ...(inv.hasUiaudit ? ['Looks captured', 'uiaudit result per look'] : []), ...(inv.hasMatrix ? ['e2e specs'] : []), 'Screenshots', 'Coverage'];
  const body = inv.rows.length ? table(head, inv.rows.map((r) => inventoryRow(r, inv))) : '<p>No screens known: give a matrix or a uiaudit folder.</p>';
  const top = inv.rows.length ? `<p class="${inv.gaps ? 'gap' : 'pass'}">${inv.gaps} coverage gap(s) in ${inv.rows.length} screens.</p>` : '';
  return section('inventory', 'UI state inventory', notes.map((n) => `<p class="notice">${esc(n)}</p>`).join('') + top + body);
}

function passedShots(ev) {
  const tests = ev.tests.filter((t) => t.status === 'passed' && t.attachments.some((a) => a.contentType.startsWith('image/')));
  if (!tests.length) return section('passed-shots', 'Screenshots of passing tests', '<p class="notice">No screenshots of passing tests: run e2e with E2E_EVIDENCE=1 to attach them.</p>');
  const items = tests.map((t) => details(`${esc(where(t))} - ${esc(t.title)}`, attachmentList(t.attachments.filter((a) => a.contentType.startsWith('image/')))));
  return section('passed-shots', 'Screenshots of passing tests', `<p>${tests.length} passing test(s) with screenshots.</p>${items.join('\n')}`);
}

function fidelity(ev) {
  const f = ev.fidelity;
  if (!f.registry) return section('fidelity', 'Approved design fidelity', '<p class="notice">No docs/prototypes/registry.json: unknown.</p>');
  const rows = f.screens.map((s) => [`<code>${esc(s.slug)}</code>`, esc(s.prototype ?? 'unknown'), esc(s.attestationPath ?? 'none registered'),
    s.attestation === 'present' ? '<span class="pass">present</span>' : '<span class="gap">missing</span>', s.recorded ? esc(s.recorded) + ' (as written in the file)' : '-']);
  const body = rows.length ? table(['Screen', 'Prototype', 'Attestation file', 'Attestation', 'Recorded'], rows) : '<p>No registered screens.</p>';
  return section('fidelity', 'Approved design fidelity', `<p>${f.screens.length} registered screen(s). This report only checks that the attestation file exists; it does not compare any pixels.</p>${body}`);
}

function unobservable(ev) {
  return section('not-verified', 'Not verified / unobservable', `<div class="box"><ul>${ev.notVerified.map((n) => `<li>${esc(n)}</li>`).join('')}</ul></div>`);
}

const NAV = [['summary', 'Totals'], ['failures', 'Failures and flaky'], ['slowest', 'Slowest tests'], ['specs', 'Specs'], ['inventory', 'UI state inventory'],
  ['passed-shots', 'Passing-test screenshots'], ['fidelity', 'Design fidelity'], ['not-verified', 'Not verified']];

export function renderHtml(ev) {
  const nav = `<nav aria-label="Contents"><h2>Contents</h2><ul>${NAV.map(([id, t]) => `<li><a href="#${id}">${esc(t)}</a></li>`).join('')}</ul></nav>`;
  const main = [header(ev), summary(ev), failures(ev), slowest(ev), specsTable(ev), inventory(ev), passedShots(ev), fidelity(ev), unobservable(ev)].join('\n');
  return `<!doctype html>\n<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Test evidence ${esc(ev.revision.sha ?? '')}</title><style>${CSS}</style></head>
<body><div class="wrap">${nav}<main>\n${main}\n</main></div></body></html>\n`;
}
