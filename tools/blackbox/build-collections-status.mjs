#!/usr/bin/env node
// Builds docs/blackbox/collections-status-explorer.html from docs/blackbox/COLLECTIONS-STATUS.md.
// `--check` builds in memory, runs the content checks and exits 1 when a check fails or the committed file differs.
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..')
const dir = path.join(root, 'docs', 'blackbox')
const inputFile = path.join(dir, 'COLLECTIONS-STATUS.md')
const outputFile = path.join(dir, 'collections-status-explorer.html')
const catalogueFile = path.join(root, 'internal', 'blackbox', 'catalogue.go')
const backlogFile = path.join(root, 'docs', 'BACKLOG.md')

export const STATUSES = ['DONE', 'IN PROGRESS', 'PENDING']
export const COLUMNS = ['#', 'Collection', 'Source', 'What it is', 'Status', 'Why pending / what it waits on', 'Release', 'Evidence']
const SYMBOL = { DONE: '\u2714', 'IN PROGRESS': '\u25d0', PENDING: '\u25cb' }

export function esc(s) {
  return String(s).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]))
}

// Inline markdown: `code` and **bold** only.
export function inlineMd(s) {
  const input = String(s)
  const re = /(\*\*[^*]+\*\*|`[^`]+`)/g
  let out = ''
  let last = 0
  let m
  while ((m = re.exec(input)) !== null) {
    if (m.index > last) out += esc(input.slice(last, m.index))
    const tok = m[0]
    out += tok.startsWith('`') ? '<code>' + esc(tok.slice(1, -1)) + '</code>' : '<strong>' + esc(tok.slice(2, -2)) + '</strong>'
    last = re.lastIndex
  }
  if (last < input.length) out += esc(input.slice(last))
  return out
}

function splitRow(line) {
  let t = line.trim()
  if (t.startsWith('|')) t = t.slice(1)
  if (t.endsWith('|') && !t.endsWith('\\|')) t = t.slice(0, -1)
  const cells = []
  let cur = ''
  for (let i = 0; i < t.length; i++) {
    if (t[i] === '\\' && t[i + 1] === '|') {
      cur += '|'
      i++
    } else if (t[i] === '|') {
      cells.push(cur.trim())
      cur = ''
    } else cur += t[i]
  }
  cells.push(cur.trim())
  return cells
}

// Reads the markdown into { title, top, claimed, rows, notVerified }.
export function parseMarkdown(mdRaw) {
  const md = String(mdRaw).replace(/\r\n/g, '\n')
  const lines = md.split('\n')
  const titleLine = lines.find((l) => l.startsWith('# '))
  const title = titleLine ? titleLine.slice(2).trim() : 'Collections status'
  const top = []
  for (const l of lines) {
    if (l.startsWith('## ')) break
    if (l.startsWith('- **')) top.push(l.slice(2).trim())
  }
  let claimed = null
  const cm = md.match(/DONE (\d+), IN PROGRESS (\d+), PENDING (\d+)/)
  if (cm) claimed = { DONE: +cm[1], 'IN PROGRESS': +cm[2], PENDING: +cm[3] }
  const howMany = md.match(/\*\*How many:\*\* (\d+) collections/)
  const claimedTotal = howMany ? +howMany[1] : null
  const rows = []
  let inTable = false
  let header = null
  for (const l of lines) {
    if (l.startsWith('## ')) inTable = false
    if (!l.startsWith('|')) continue
    const cells = splitRow(l)
    if (cells[0] === '#' && cells[1] === 'Collection') {
      header = cells
      inTable = true
      continue
    }
    if (!inTable) continue
    if (/^-+$/.test(cells[0].replace(/:/g, ''))) continue
    rows.push({
      n: cells[0],
      collection: cells[1] ?? '',
      source: cells[2] ?? '',
      what: cells[3] ?? '',
      status: cells[4] ?? '',
      why: cells[5] ?? '',
      release: cells[6] ?? '',
      evidence: cells[7] ?? '',
      cellCount: cells.length,
    })
  }
  return { title, top, claimed, claimedTotal, rows, header }
}

export function parseCatalogueIds(goText) {
  const ids = []
  const re = /\{ID:\s*"([^"]+)"/g
  let m
  while ((m = re.exec(goText)) !== null) ids.push(m[1])
  return ids
}

export function backlogIds(text) {
  const ids = new Set()
  const re = /\*\*(BL-\d+[a-z]?)\*\*/g
  let m
  while ((m = re.exec(text)) !== null) ids.add(m[1])
  return ids
}

export function countStatuses(rows) {
  const c = { DONE: 0, 'IN PROGRESS': 0, PENDING: 0 }
  for (const r of rows) if (c[r.status] !== undefined) c[r.status]++
  return c
}

// Returns a list of problems (empty when everything holds).
export function validate(model, catalogueIds, backlogText, mdRaw) {
  const errors = []
  const { rows } = model
  if (!model.header || model.header.join('|') !== COLUMNS.join('|')) errors.push('table header is not the required columns')
  if (rows.length === 0) errors.push('no table rows found')
  for (const r of rows) {
    const where = `row ${r.n} (${r.collection})`
    if (r.cellCount !== COLUMNS.length) errors.push(`${where}: has ${r.cellCount} cells, needs ${COLUMNS.length}`)
    if (!STATUSES.includes(r.status)) errors.push(`${where}: status "${r.status}" is not DONE, IN PROGRESS or PENDING`)
    if (r.status === 'PENDING' && !r.why.trim()) errors.push(`${where}: PENDING without a reason`)
    if (!r.release.trim()) errors.push(`${where}: empty release`)
    if (!r.evidence.trim()) errors.push(`${where}: empty evidence`)
  }
  // every collector id appears exactly once, in a Collection cell
  for (const id of catalogueIds) {
    const hits = rows.filter((r) => r.collection.includes('`' + id + '`')).length
    if (hits !== 1) errors.push(`collector id ${id} appears ${hits} times in the Collection column, needs exactly 1`)
  }
  // every BL id exists in the backlog
  const known = backlogIds(backlogText)
  const used = new Set(String(mdRaw).match(/BL-\d+[a-z]?\b/g) || [])
  for (const id of [...used].sort()) if (!known.has(id)) errors.push(`${id} is not in docs/BACKLOG.md`)
  // counts in the top block
  const actual = countStatuses(rows)
  if (!model.claimed) errors.push('top block has no "DONE n, IN PROGRESS n, PENDING n" line')
  else
    for (const s of STATUSES)
      if (model.claimed[s] !== actual[s]) errors.push(`top block says ${s} ${model.claimed[s]} but the table has ${actual[s]}`)
  if (model.claimedTotal !== rows.length) errors.push(`top block says ${model.claimedTotal} collections but the table has ${rows.length}`)
  return errors
}

export function sourcesOf(rows) {
  return [...new Set(rows.map((r) => r.source))].sort((a, b) => a.localeCompare(b))
}

function statusBadge(status) {
  const cls = status === 'DONE' ? 'done' : status === 'IN PROGRESS' ? 'prog' : 'pend'
  return `<span class="badge ${cls}"><span aria-hidden="true">${SYMBOL[status] || '?'}</span> ${esc(status)}</span>`
}

function renderRow(r, i) {
  const id = 'r' + i
  const why = r.why.trim() ? inlineMd(r.why) : '<span class="none">Nothing pending.</span>'
  const hay = [r.n, r.collection, r.source, r.what, r.status, r.why, r.release, r.evidence].join(' ').toLowerCase()
  return `<tr class="item" data-status="${esc(r.status)}" data-source="${esc(r.source)}" data-hay="${esc(hay)}">
<td class="num">${esc(r.n)}</td>
<td class="name"><button type="button" class="toggle" aria-expanded="false" aria-controls="${id}"><span class="chev" aria-hidden="true">\u25b8</span> ${inlineMd(r.collection)}</button></td>
<td>${esc(r.source)}</td>
<td>${statusBadge(r.status)}</td>
<td>${inlineMd(r.release)}</td>
</tr>
<tr class="detail" id="${id}" data-for-status="${esc(r.status)}" data-for-source="${esc(r.source)}" hidden>
<td></td>
<td colspan="4"><dl>
<dt>What it is</dt><dd>${inlineMd(r.what)}</dd>
<dt>Why pending</dt><dd>${why}</dd>
<dt>Release</dt><dd>${inlineMd(r.release)}</dd>
<dt>Evidence</dt><dd>${inlineMd(r.evidence)}</dd>
</dl></td>
</tr>`
}

export function buildHtml(model) {
  const { rows } = model
  const counts = countStatuses(rows)
  const total = rows.length
  const sources = sourcesOf(rows)
  const pct = (n) => (total ? ((n * 100) / total).toFixed(2) : '0')
  const chips = [
    `<button type="button" class="chip" data-status="" aria-pressed="true">All <span class="cnt">${total}</span></button>`,
    ...STATUSES.map(
      (s) =>
        `<button type="button" class="chip" data-status="${esc(s)}" aria-pressed="false"><span aria-hidden="true">${SYMBOL[s]}</span> ${esc(s)} <span class="cnt">${counts[s]}</span></button>`,
    ),
  ].join('\n')
  const bar = STATUSES.map((s) => {
    const cls = s === 'DONE' ? 'done' : s === 'IN PROGRESS' ? 'prog' : 'pend'
    return counts[s] ? `<span class="seg ${cls}" style="width:${pct(counts[s])}%"><span aria-hidden="true">${SYMBOL[s]}</span> ${counts[s]}</span>` : ''
  }).join('')
  const tiles = STATUSES.map((s) => {
    const cls = s === 'DONE' ? 'done' : s === 'IN PROGRESS' ? 'prog' : 'pend'
    return `<div class="tile ${cls}"><div class="big">${counts[s]}</div><div class="lbl"><span aria-hidden="true">${SYMBOL[s]}</span> ${esc(s)}</div></div>`
  }).join('\n')
  const plain = model.top.map((t) => `<p>${inlineMd(t)}</p>`).slice(0, 3).join('\n')
  return `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${esc(model.title)}</title>
<style>
:root{
  --bg:#f6f7f9;
  --card:#fff;
  --ink:#1b1f24;
  --mute:#525c66;
  --line:#dde1e6;
  --accent:#2248b5;
  --accent-bg:#e8eefc;
  --hi:#a51d14;
  --hib:#fbe4e2;
  --md:#8a5300;
  --mdb:#fdf1db;
  --lo:#146636;
  --lob:#e3f4ea;
  --code-bg:#eff1f5;
}
@media (prefers-color-scheme:dark){
  :root{
    --bg:#14171b;
    --card:#1d2127;
    --ink:#e8eaed;
    --mute:#9aa3ad;
    --line:#2d333b;
    --accent:#8ab0ff;
    --accent-bg:#1c2944;
    --hi:#f2736b;
    --hib:#3d1b18;
    --md:#e3a53a;
    --mdb:#3a2c10;
    --lo:#4cc27d;
    --lob:#12301f;
    --code-bg:#262c34;
  }
}
*{box-sizing:border-box}
body{margin:0;background:var(--bg);color:var(--ink);font:15px/1.55 system-ui,-apple-system,Segoe UI,Roboto,sans-serif}
header,main,footer{max-width:1360px;margin:auto;padding:16px 24px}
header{padding-bottom:8px}
h1{font-size:1.45rem;margin:0 0 4px;line-height:1.25}
.sub{color:var(--mute);margin:0}
a{color:var(--accent)}
a:focus-visible,button:focus-visible,select:focus-visible,input:focus-visible{outline:3px solid var(--accent);outline-offset:2px}
code{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;font-size:.9em;background:var(--code-bg);padding:1px 5px;border-radius:4px}
.summary-box{background:var(--card);border:1px solid var(--line);border-left:5px solid var(--accent);border-radius:10px;padding:16px 20px;margin:12px 0 14px}
.summary-box p{margin:0 0 6px}
.tiles{display:grid;grid-template-columns:repeat(3,1fr);gap:10px;margin:12px 0}
.tile{border:1px solid var(--line);border-radius:10px;padding:10px 14px;background:var(--card)}
.tile .big{font-size:2.6rem;font-weight:700;line-height:1.1}
.tile .lbl{font-weight:700;letter-spacing:.03em}
.tile.done{background:var(--lob);color:var(--lo)}
.tile.prog{background:var(--mdb);color:var(--md)}
.tile.pend{background:var(--hib);color:var(--hi)}
.bar{display:flex;height:30px;border-radius:8px;overflow:hidden;border:1px solid var(--line);margin:4px 0 2px}
.seg{display:flex;align-items:center;justify-content:center;font-weight:700;white-space:nowrap;overflow:hidden}
.seg.done{background:var(--lob);color:var(--lo)}
.seg.prog{background:var(--mdb);color:var(--md);border-left:2px solid var(--card);border-right:2px solid var(--card)}
.seg.pend{background:var(--hib);color:var(--hi)}
.filters{display:flex;flex-wrap:wrap;gap:10px;align-items:center;margin:14px 0 8px}
.chip{font:inherit;border:1px solid var(--line);background:var(--card);color:var(--ink);border-radius:999px;padding:5px 14px;cursor:pointer}
.chip[aria-pressed="true"]{background:var(--accent-bg);border-color:var(--accent);color:var(--accent);font-weight:700}
.cnt{display:inline-block;min-width:1.6em;text-align:center;background:var(--code-bg);border-radius:999px;padding:0 6px;margin-left:4px}
select,input[type=search]{font:inherit;color:var(--ink);background:var(--card);border:1px solid var(--line);border-radius:8px;padding:6px 10px}
input[type=search]{min-width:280px}
label{color:var(--mute);font-size:.9rem}
#showing{font-weight:700;margin:6px 0 8px}
table{width:100%;border-collapse:collapse;background:var(--card);border:1px solid var(--line);border-radius:10px}
th,td{text-align:left;padding:8px 10px;border-bottom:1px solid var(--line);vertical-align:top}
th{font-size:.8rem;text-transform:uppercase;letter-spacing:.04em;color:var(--mute);position:sticky;top:0;background:var(--card)}
td.num{color:var(--mute);width:48px}
.toggle{font:inherit;background:none;border:0;color:var(--ink);text-align:left;cursor:pointer;padding:2px 4px;border-radius:4px}
.toggle:hover{background:var(--accent-bg)}
.chev{display:inline-block;width:1em;color:var(--accent)}
.toggle[aria-expanded="true"] .chev{transform:rotate(90deg)}
.badge{display:inline-block;font-weight:700;border-radius:6px;padding:1px 8px;white-space:nowrap;border:1px solid currentColor}
.badge.done{background:var(--lob);color:var(--lo)}
.badge.prog{background:var(--mdb);color:var(--md)}
.badge.pend{background:var(--hib);color:var(--hi)}
tr.detail td{background:var(--bg)}
dl{margin:0;display:grid;grid-template-columns:140px 1fr;gap:4px 14px}
dt{font-weight:700;color:var(--mute)}
dd{margin:0}
.none{color:var(--mute)}
.top-link{margin:6px 0 0}
</style>
</head>
<body>
<header>
<h1>${esc(model.title)}</h1>
<p class="sub">${model.top[3] ? inlineMd(model.top[3]) : ''}</p>
<p class="top-link">Source of truth: <a href="COLLECTIONS-STATUS.md">COLLECTIONS-STATUS.md</a></p>
</header>
<main>
<section class="summary-box" aria-labelledby="sum-h">
<h2 id="sum-h" style="font-size:1.1rem;margin:0 0 8px">Summary</h2>
${plain}
<div class="tiles">
${tiles}
</div>
<div class="bar" role="img" aria-label="DONE ${counts.DONE}, IN PROGRESS ${counts['IN PROGRESS']}, PENDING ${counts.PENDING} of ${total}">${bar}</div>
</section>
<section aria-labelledby="list-h">
<h2 id="list-h" style="font-size:1.1rem;margin:0">Collections</h2>
<div class="filters">
<div role="group" aria-label="Filter by status" style="display:flex;gap:8px;flex-wrap:wrap">
${chips}
</div>
<label for="src">Source <select id="src"><option value="">All sources</option>${sources.map((s) => `<option value="${esc(s)}">${esc(s)}</option>`).join('')}</select></label>
<label for="q">Search <input id="q" type="search" placeholder="Name, id, BL number, words"></label>
<button type="button" class="chip" id="expand" aria-pressed="false">Show all details</button>
</div>
<p id="showing" role="status" aria-live="polite">Showing ${total} of ${total}</p>
<table id="tbl">
<thead><tr><th scope="col">#</th><th scope="col">Collection (select to open details)</th><th scope="col">Source</th><th scope="col">Status</th><th scope="col">Release</th></tr></thead>
<tbody>
${rows.map(renderRow).join('\n')}
</tbody>
</table>
<p id="empty" hidden>No collection matches these filters.</p>
</section>
</main>
<footer><p class="sub">Generated from COLLECTIONS-STATUS.md. Do not edit by hand: run <code>node tools/blackbox/build-collections-status.mjs</code>.</p></footer>
<script>
(function () {
  var total = ${total};
  var status = '';
  var items = Array.prototype.slice.call(document.querySelectorAll('tr.item'));
  var chips = Array.prototype.slice.call(document.querySelectorAll('.chip[data-status]'));
  var src = document.getElementById('src');
  var q = document.getElementById('q');
  var showing = document.getElementById('showing');
  var empty = document.getElementById('empty');
  var expand = document.getElementById('expand');
  function detailOf(tr) { return tr.nextElementSibling; }
  function apply() {
    var text = q.value.trim().toLowerCase();
    var words = text ? text.split(/\\s+/) : [];
    var n = 0;
    items.forEach(function (tr) {
      var ok = (!status || tr.getAttribute('data-status') === status) &&
        (!src.value || tr.getAttribute('data-source') === src.value);
      if (ok) {
        var hay = tr.getAttribute('data-hay');
        for (var i = 0; i < words.length; i++) if (hay.indexOf(words[i]) < 0) { ok = false; break; }
      }
      tr.hidden = !ok;
      var d = detailOf(tr);
      var open = tr.querySelector('.toggle').getAttribute('aria-expanded') === 'true';
      d.hidden = !(ok && open);
      if (ok) n++;
    });
    showing.textContent = 'Showing ' + n + ' of ' + total;
    empty.hidden = n !== 0;
  }
  chips.forEach(function (c) {
    c.addEventListener('click', function () {
      status = c.getAttribute('data-status');
      chips.forEach(function (o) { o.setAttribute('aria-pressed', o === c ? 'true' : 'false'); });
      apply();
    });
  });
  src.addEventListener('change', apply);
  q.addEventListener('input', apply);
  items.forEach(function (tr) {
    var b = tr.querySelector('.toggle');
    b.addEventListener('click', function () {
      b.setAttribute('aria-expanded', b.getAttribute('aria-expanded') === 'true' ? 'false' : 'true');
      apply();
    });
  });
  expand.addEventListener('click', function () {
    var open = expand.getAttribute('aria-pressed') !== 'true';
    expand.setAttribute('aria-pressed', open ? 'true' : 'false');
    expand.textContent = open ? 'Hide all details' : 'Show all details';
    items.forEach(function (tr) { tr.querySelector('.toggle').setAttribute('aria-expanded', open ? 'true' : 'false'); });
    apply();
  });
  apply();
})();
</script>
</body>
</html>
`
}

export function checkAll(md, catalogueText, backlogText) {
  const model = parseMarkdown(md)
  const errors = validate(model, parseCatalogueIds(catalogueText), backlogText, md)
  return { model, errors }
}

function main() {
  const md = fs.readFileSync(inputFile, 'utf8')
  const { model, errors } = checkAll(md, fs.readFileSync(catalogueFile, 'utf8'), fs.readFileSync(backlogFile, 'utf8'))
  const counts = countStatuses(model.rows)
  const summary = `${model.rows.length} collections (DONE ${counts.DONE}, IN PROGRESS ${counts['IN PROGRESS']}, PENDING ${counts.PENDING})`
  if (process.argv.includes('--check')) {
    if (errors.length) {
      for (const e of errors) console.error('error: ' + e)
      process.exit(1)
    }
    const out = buildHtml(model)
    if (!fs.existsSync(outputFile) || fs.readFileSync(outputFile, 'utf8') !== out) {
      console.error('docs/blackbox/collections-status-explorer.html is out of date: run node tools/blackbox/build-collections-status.mjs')
      process.exit(1)
    }
    console.log('ok: ' + summary)
    return
  }
  if (errors.length) {
    for (const e of errors) console.error('error: ' + e)
    process.exit(1)
  }
  fs.writeFileSync(outputFile, buildHtml(model), 'utf8')
  console.log('wrote docs/blackbox/collections-status-explorer.html: ' + summary)
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main()
}
