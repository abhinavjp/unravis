#!/usr/bin/env node
// Builds docs/blackbox/reliability-report-explorer.html from docs/blackbox/RELIABILITY-REPORT.md.
// `--check` builds in memory and exits 1 when the committed file differs.
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..')
const dir = path.join(root, 'docs', 'blackbox')
const inputFile = path.join(dir, 'RELIABILITY-REPORT.md')
const outputFile = path.join(dir, 'reliability-report-explorer.html')

export const SUMMARY = {
  what: 'A test run of the real Blackbox recorder on a clean Windows machine in the cloud, plus the fixes that run led to.',
  why: 'The incident: SQL could not be set up because a required Windows service was never installed. The goal was to find the whole family of failures behind it, prove the fixes on a clean machine, and never claim more than was actually run.',
  takeaways: [
    'Proved on a real Windows VM: install, record, upgrade, repair after a deleted folder, and the Ask-Windows fixes (with an approval stub in place of the real prompt), including a declined prompt and a changed program being refused.',
    'The test run found real bugs and they are fixed, for example a stopped and disabled service was reported as plain stopped.',
    'Not proved: a real Windows consent prompt, a real SQL Server, a reboot, a real clean install by a person, and any remote server.',
    'Still open: a service marked for deletion while running is not flagged, no alert after a clean stop, the SQL reader does not re-arm itself, and part of the doctor plan for the command line and AI tools.',
  ],
}

export function esc(s) {
  return String(s).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]))
}

export function safeUrl(raw) {
  const u = String(raw || '').trim()
  if (/^https?:\/\//i.test(u)) return u
  return null
}

// Inline markdown renderer: **bold**, `code`, [text](url) with http(s)-only links.
export function inlineMd(s) {
  const input = String(s)
  const re = /(\*\*[^*]+\*\*|`[^`]+`|\[[^\]]+\]\([^)]+\))/g
  let out = ''
  let last = 0
  let m
  while ((m = re.exec(input)) !== null) {
    if (m.index > last) out += esc(input.slice(last, m.index))
    const tok = m[0]
    if (tok.startsWith('**') && tok.endsWith('**')) {
      out += '<strong>' + esc(tok.slice(2, -2)) + '</strong>'
    } else if (tok.startsWith('`') && tok.endsWith('`')) {
      out += '<code>' + esc(tok.slice(1, -1)) + '</code>'
    } else {
      const lm = tok.match(/^\[([^\]]+)\]\(([^)]+)\)$/)
      if (lm) {
        const href = safeUrl(lm[2])
        if (href) {
          out += '<a href="' + esc(href) + '" target="_blank" rel="noopener noreferrer">' + esc(lm[1]) + '</a>'
        } else {
          out += esc(tok)
        }
      } else {
        out += esc(tok)
      }
    }
    last = re.lastIndex
  }
  if (last < input.length) out += esc(input.slice(last))
  return out
}

function splitTableRow(line) {
  let trimmed = line.trim()
  if (trimmed.startsWith('|')) trimmed = trimmed.slice(1)
  if (trimmed.endsWith('|') && !trimmed.endsWith('\\|')) trimmed = trimmed.slice(0, -1)
  const cells = []
  let cur = ''
  for (let i = 0; i < trimmed.length; i++) {
    const ch = trimmed[i]
    if (ch === '\\' && i + 1 < trimmed.length && trimmed[i + 1] === '|') {
      cur += '|'
      i++
    } else if (ch === '|') {
      cells.push(cur.trim())
      cur = ''
    } else {
      cur += ch
    }
  }
  cells.push(cur.trim())
  return cells
}

function isTableSeparator(line) {
  const cells = splitTableRow(line)
  return cells.length > 0 && cells.every((c) => /^:?-{3,}:?$/.test(c))
}

function sectionIdFromHeading(heading) {
  const m = heading.trim().match(/^(\d+)\./)
  if (!m) throw new Error(`Section heading missing leading number: "${heading}"`)
  return 's' + m[1]
}

function parseBlocks(lines, sectionHeading) {
  const blocks = []
  let i = 0
  while (i < lines.length) {
    const line = lines[i]
    if (line.trim() === '') {
      i++
      continue
    }

    // Pipe table
    if (line.trim().startsWith('|')) {
      if (i + 1 >= lines.length || !isTableSeparator(lines[i + 1])) {
        throw new Error(`Malformed table in "${sectionHeading}": missing separator row after "${line}"`)
      }
      const headers = splitTableRow(line)
      i += 2
      const rows = []
      while (i < lines.length && lines[i].trim().startsWith('|')) {
        const row = splitTableRow(lines[i])
        if (row.length !== headers.length) {
          throw new Error(
            `Table column mismatch in "${sectionHeading}": expected ${headers.length}, got ${row.length} in "${lines[i]}"`,
          )
        }
        rows.push(row)
        i++
      }
      if (rows.length === 0) {
        throw new Error(`Empty table in "${sectionHeading}"`)
      }
      blocks.push({ type: 'table', headers, rows })
      continue
    }

    // Numbered list
    const olMatch = line.match(/^(\d+)\.\s+(.*)$/)
    if (olMatch) {
      const items = []
      while (i < lines.length) {
        if (lines[i].trim() === '') {
          // Keep consecutive numbered items together across a blank line
          let j = i + 1
          while (j < lines.length && lines[j].trim() === '') j++
          if (j < lines.length && /^\d+\.\s+/.test(lines[j])) {
            i = j
            continue
          }
          break
        }
        const m = lines[i].match(/^(\d+)\.\s+(.*)$/)
        if (!m) break
        let text = m[2].trim()
        i++
        while (i < lines.length && lines[i].trim() !== '' && /^\s+/.test(lines[i])) {
          text += ' ' + lines[i].trim()
          i++
        }
        items.push({ num: Number(m[1]), text })
      }
      blocks.push({ type: 'ol', items })
      continue
    }

    // Bullet list
    const ulMatch = line.match(/^-\s+(.*)$/)
    if (ulMatch) {
      const items = []
      while (i < lines.length) {
        if (lines[i].trim() === '') {
          let j = i + 1
          while (j < lines.length && lines[j].trim() === '') j++
          if (j < lines.length && /^-\s+/.test(lines[j])) {
            i = j
            continue
          }
          break
        }
        const m = lines[i].match(/^-\s+(.*)$/)
        if (!m) break
        let text = m[1].trim()
        i++
        while (i < lines.length && lines[i].trim() !== '' && /^\s+/.test(lines[i])) {
          text += ' ' + lines[i].trim()
          i++
        }
        items.push(text)
      }
      blocks.push({ type: 'ul', items })
      continue
    }

    // Plain paragraph
    const para = [line.trim()]
    i++
    while (
      i < lines.length &&
      lines[i].trim() !== '' &&
      !lines[i].trim().startsWith('|') &&
      !/^\d+\.\s+/.test(lines[i]) &&
      !/^-\s+/.test(lines[i])
    ) {
      para.push(lines[i].trim())
      i++
    }
    blocks.push({ type: 'p', text: para.join(' ') })
  }
  return blocks
}

export function parseMarkdown(md) {
  const normalized = String(md).replace(/\r\n/g, '\n')
  const lines = normalized.split('\n')

  let i = 0
  while (i < lines.length && lines[i].trim() === '') i++
  if (i >= lines.length || !lines[i].startsWith('# ')) {
    throw new Error('Markdown must start with a "# " title heading')
  }
  const title = lines[i].slice(2).trim()
  if (!title) throw new Error('Title heading is empty')
  i++

  const introLines = []
  while (i < lines.length && !lines[i].startsWith('## ')) {
    introLines.push(lines[i])
    i++
  }
  const intro = []
  let pBuf = []
  for (const l of introLines) {
    if (l.trim() === '') {
      if (pBuf.length) {
        intro.push(pBuf.join(' '))
        pBuf = []
      }
    } else {
      pBuf.push(l.trim())
    }
  }
  if (pBuf.length) intro.push(pBuf.join(' '))

  const sections = []
  const seenIds = new Set()
  while (i < lines.length) {
    if (!lines[i].startsWith('## ')) {
      throw new Error(`Expected "## " heading, got "${lines[i]}"`)
    }
    const heading = lines[i].slice(3).trim()
    const id = sectionIdFromHeading(heading)
    if (seenIds.has(id)) throw new Error(`Duplicate section id "${id}"`)
    seenIds.add(id)
    i++
    const bodyLines = []
    while (i < lines.length && !lines[i].startsWith('## ')) {
      bodyLines.push(lines[i])
      i++
    }
    sections.push({
      id,
      heading,
      blocks: parseBlocks(bodyLines, heading),
    })
  }

  if (sections.length === 0) throw new Error('Markdown has no "## " sections')

  return { title, intro, sections, md: normalized }
}

// Independent raw-source line counter (for build-time self-check).
export function countSource(md) {
  const lines = String(md).replace(/\r\n/g, '\n').split('\n')
  const firstSection = lines.findIndex((l) => l.startsWith('## '))
  if (firstSection === -1) throw new Error('No "## " sections found in source markdown')

  let tableRows = 0
  let olItems = 0
  let ulItems = 0
  let paragraphs = 0

  let i = firstSection
  while (i < lines.length) {
    const l = lines[i]
    if (l.startsWith('## ') || l.trim() === '') {
      i++
      continue
    }
    if (l.trim().startsWith('|')) {
      // header + separator + body rows
      i++ // header
      if (i < lines.length && l.trim().startsWith('|') && isTableSeparator(lines[i])) i++
      while (i < lines.length && lines[i].trim().startsWith('|')) {
        tableRows++
        i++
      }
      continue
    }
    if (/^\d+\.\s+/.test(l)) {
      olItems++
      i++
      while (i < lines.length && lines[i].trim() !== '' && /^\s+/.test(lines[i])) i++
      continue
    }
    if (/^-\s+/.test(l)) {
      ulItems++
      i++
      while (i < lines.length && lines[i].trim() !== '' && /^\s+/.test(lines[i])) i++
      continue
    }
    paragraphs++
    i++
    while (
      i < lines.length &&
      lines[i].trim() !== '' &&
      !lines[i].startsWith('## ') &&
      !lines[i].trim().startsWith('|') &&
      !/^\d+\.\s+/.test(lines[i]) &&
      !/^-\s+/.test(lines[i])
    ) {
      i++
    }
  }

  return {
    tableRows,
    olItems,
    ulItems,
    paragraphs,
    total: tableRows + olItems + ulItems + paragraphs,
  }
}

export function countModel(model) {
  let tableRows = 0
  let olItems = 0
  let ulItems = 0
  let paragraphs = 0
  for (const s of model.sections) {
    for (const b of s.blocks) {
      if (b.type === 'table') tableRows += b.rows.length
      else if (b.type === 'ol') olItems += b.items.length
      else if (b.type === 'ul') ulItems += b.items.length
      else if (b.type === 'p') paragraphs += 1
      else throw new Error(`Unknown block type: ${b.type}`)
    }
  }
  return {
    tableRows,
    olItems,
    ulItems,
    paragraphs,
    total: tableRows + olItems + ulItems + paragraphs,
  }
}

// Pure item counter shared by build-time self-check and the embedded page footer.
export function countRendered(model) {
  let n = 0
  for (const s of model.sections) {
    for (const b of s.blocks) {
      if (b.type === 'table') n += b.rows.length
      else if (b.type === 'ol') n += b.items.length
      else if (b.type === 'ul') n += b.items.length
      else if (b.type === 'p') n += 1
    }
  }
  return n
}

export function assertCountsMatch(md, model) {
  const src = countSource(md)
  const mod = countModel(model)
  const ren = countRendered(model)
  for (const k of ['tableRows', 'olItems', 'ulItems', 'paragraphs', 'total']) {
    if (src[k] !== mod[k]) {
      throw new Error(`Self-check failed on ${k}: source=${src[k]} model=${mod[k]}`)
    }
  }
  if (ren !== src.total) {
    throw new Error(`Self-check failed on rendered count: source=${src.total} rendered=${ren}`)
  }
  return src
}

export function buildHtml(model) {
  const payload = JSON.stringify({ model, summary: SUMMARY }).replace(/</g, '\\u003c')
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
body{
  margin:0;
  background:var(--bg);
  color:var(--ink);
  font:15px/1.55 system-ui,-apple-system,Segoe UI,Roboto,sans-serif;
}
header,main,footer{max-width:1180px;margin:auto;padding:16px 24px}
header{padding-bottom:8px}
h1{font-size:1.45rem;margin:0 0 4px;line-height:1.25}
.sub{color:var(--mute);margin:0}
a{color:var(--accent)}
a:focus-visible,button:focus-visible,select:focus-visible,pre:focus-visible{
  outline:3px solid var(--accent);
  outline-offset:2px;
}
code{
  font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;
  font-size:.9em;
  background:var(--code-bg);
  padding:1px 5px;
  border-radius:4px;
}
.summary-box{
  background:var(--card);
  border:1px solid var(--line);
  border-left:5px solid var(--accent);
  border-radius:10px;
  padding:16px 20px;
  margin:12px 0 14px;
}
.summary-box h2{font-size:1.1rem;margin:0 0 10px}
.summary-grid{display:grid;grid-template-columns:1fr 1fr;gap:12px 24px;margin-bottom:10px}
.summary-label{font-size:.8rem;font-weight:700;text-transform:uppercase;letter-spacing:.04em;color:var(--mute);margin:0 0 2px}
.summary-box p{margin:0}
.summary-box ul{margin:4px 0 0;padding-left:20px}
.summary-box li{margin:4px 0}
.tiles{
  display:grid;
  grid-template-columns:repeat(4,1fr);
  gap:10px;
  margin:0 0 16px;
}
.tile{
  display:flex;
  flex-direction:column;
  align-items:flex-start;
  text-align:left;
  background:var(--card);
  border:1px solid var(--line);
  border-radius:10px;
  padding:12px 16px;
  cursor:pointer;
  color:var(--ink);
  font:inherit;
}
.tile:hover{border-color:var(--accent)}
.tile .num{font-size:1.75rem;font-weight:700;line-height:1.1}
.tile .lbl{font-size:.9rem;font-weight:600;margin-top:4px}
.tile .hint{font-size:.8rem;color:var(--mute);margin-top:2px}
.tile.t-built{border-top:4px solid var(--accent)}
.tile.t-proved{background:var(--lob);color:var(--lo);border-color:var(--lo)}
.tile.t-proved .hint{color:var(--lo)}
.tile.t-unverified{background:var(--mdb);color:var(--md);border-color:var(--md)}
.tile.t-unverified .hint{color:var(--md)}
.tile.t-gaps{background:var(--hib);color:var(--hi);border-color:var(--hi)}
.tile.t-gaps .hint{color:var(--hi)}
.nav-row{
  display:flex;
  flex-wrap:wrap;
  gap:8px;
  align-items:center;
  justify-content:space-between;
  margin:0 0 10px;
}
.tablist{
  display:flex;
  flex-wrap:wrap;
  gap:6px;
  margin:0 0 12px;
}
.tab{
  background:var(--card);
  color:var(--ink);
  border:1px solid var(--line);
  border-radius:999px;
  padding:6px 12px;
  font:inherit;
  font-size:.9rem;
  font-weight:500;
  cursor:pointer;
}
.tab[aria-selected="true"]{
  background:var(--accent);
  color:#fff;
  border-color:var(--accent);
}
@media (prefers-color-scheme:dark){
  .tab[aria-selected="true"]{color:#0b1220}
}
.tab .cnt{
  display:inline-block;
  margin-left:5px;
  font-size:.8rem;
  opacity:.85;
}
.jump-controls{display:flex;align-items:center;gap:8px;flex-wrap:wrap}
.jump-controls select{
  padding:6px 10px;
  border:1px solid var(--line);
  border-radius:6px;
  background:var(--card);
  color:var(--ink);
  font:inherit;
  font-size:.9rem;
}
.pager{
  display:flex;
  align-items:center;
  gap:10px;
  margin:14px 0 6px;
}
.btn{
  background:var(--card);
  color:var(--ink);
  border:1px solid var(--line);
  border-radius:8px;
  padding:8px 18px;
  font:inherit;
  font-weight:600;
  cursor:pointer;
}
.btn:hover:not(:disabled){border-color:var(--accent);background:var(--accent-bg)}
.btn:disabled{opacity:.45;cursor:not-allowed}
.pos{color:var(--mute);font-size:.9rem;font-weight:600}
.panel{min-height:220px}
.panel-head{margin:8px 0 12px}
.panel-head h2{font-size:1.2rem;margin:0}
.panel-head p{margin:4px 0 0;color:var(--mute)}
.card{
  background:var(--card);
  border:1px solid var(--line);
  border-radius:10px;
  margin:0 0 10px;
  padding:12px 16px;
}
.card h3{font-size:1rem;margin:0 0 6px;line-height:1.35}
.card p{margin:0}
.card.compact{padding:10px 14px}
.card.compact h3{font-size:.96rem;margin:0 0 4px}
.card.ol-card{display:grid;grid-template-columns:36px 1fr;gap:0 12px;align-items:start}
.ol-num{
  width:28px;
  height:28px;
  border-radius:999px;
  background:var(--accent-bg);
  color:var(--accent);
  font-weight:700;
  font-size:.88rem;
  display:flex;
  align-items:center;
  justify-content:center;
  margin-top:1px;
}
dl{display:grid;grid-template-columns:150px 1fr;gap:4px 12px;margin:6px 0 0}
dt{color:var(--mute);font-weight:600;font-size:.9rem}
dd{margin:0}
.pill{
  display:inline-block;
  border-radius:999px;
  padding:2px 10px;
  font-size:.8rem;
  font-weight:600;
  border:1px solid var(--line);
  background:var(--bg);
  color:var(--ink);
  text-decoration:none;
  margin:0 6px 4px 0;
}
.pill a{color:var(--accent);text-decoration:none}
.pill a:hover{text-decoration:underline}
.timeline{
  position:relative;
  margin:8px 0 20px;
  padding-left:24px;
  border-left:3px solid var(--line);
}
.tl-item{position:relative;margin:0 0 10px}
.tl-item::before{
  content:"";
  position:absolute;
  left:-31px;
  top:14px;
  width:11px;
  height:11px;
  border-radius:999px;
  background:var(--accent);
  border:2px solid var(--card);
}
.tl-chips{margin-top:6px}
.md-wrap{
  background:var(--card);
  border:1px solid var(--line);
  border-radius:10px;
  padding:12px 14px;
}
.md-toolbar{display:flex;align-items:center;justify-content:space-between;gap:10px;margin-bottom:8px}
.md-pre{
  margin:0;
  padding:12px;
  background:var(--bg);
  border:1px solid var(--line);
  border-radius:8px;
  max-height:60vh;
  overflow:auto;
  white-space:pre-wrap;
  word-break:break-word;
  font:13px/1.5 ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;
}
.intro-box{
  background:var(--card);
  border:1px solid var(--line);
  border-radius:10px;
  padding:12px 16px;
  margin:10px 0 0;
}
.intro-box h3{font-size:.95rem;margin:0 0 6px;color:var(--mute)}
.intro-box p{margin:0 0 6px}
.intro-box p:last-child{margin-bottom:0}
footer{
  border-top:1px solid var(--line);
  color:var(--mute);
  font-size:.88rem;
  display:flex;
  flex-wrap:wrap;
  justify-content:space-between;
  gap:8px;
  padding-top:14px;
  padding-bottom:28px;
  margin-top:18px;
}
@media (max-width:960px){
  .summary-grid{grid-template-columns:1fr}
  .tiles{grid-template-columns:repeat(2,1fr)}
}
@media (prefers-reduced-motion:reduce){
  *{scroll-behavior:auto!important;transition:none!important;animation:none!important}
}
</style>
</head>
<body>
<header>
  <h1>${esc(model.title)}</h1>
  <p class="sub">Read the box below first; open a tab for the detail.</p>
</header>
<main>
  <section class="summary-box" aria-label="In 30 seconds">
    <h2>In 30 seconds</h2>
    <div class="summary-grid">
      <div>
        <div class="summary-label">What</div>
        <p>${esc(SUMMARY.what)}</p>
      </div>
      <div>
        <div class="summary-label">Why</div>
        <p>${esc(SUMMARY.why)}</p>
      </div>
    </div>
    <div class="summary-label">Key takeaways</div>
    <ul>
      ${SUMMARY.takeaways.map((t) => `<li>${esc(t)}</li>`).join('\n      ')}
    </ul>
  </section>

  <div class="tiles" id="tiles" aria-label="Summary counts"></div>

  <div class="nav-row">
    <div class="tablist" id="tablist" role="tablist" aria-label="Report sections"></div>
    <div class="jump-controls">
      <label for="jump" class="sub">Jump to:</label>
      <select id="jump" aria-label="Jump to section"></select>
    </div>
  </div>

  <div class="pager">
    <button type="button" class="btn" id="prev">Back</button>
    <span class="pos" id="pos" aria-live="polite"></span>
    <button type="button" class="btn" id="next">Next</button>
  </div>

  <div id="panel" class="panel" role="tabpanel"></div>

  <div class="pager">
    <button type="button" class="btn" id="prev2">Back</button>
    <span class="pos" id="pos2"></span>
    <button type="button" class="btn" id="next2">Next</button>
  </div>
</main>
<footer>
  <span id="footer-count"></span>
  <span>Generated from docs/blackbox/RELIABILITY-REPORT.md by tools/blackbox/build-reliability-explorer.mjs</span>
</footer>
<script id="data" type="application/json">${payload}</script>
<script>
const { model: D, summary: S } = JSON.parse(document.getElementById('data').textContent);

function esc(s) {
  return String(s).replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
}
function safeUrl(raw) {
  const u = String(raw || '').trim();
  return /^https?:\\/\\//i.test(u) ? u : null;
}
function inlineMd(s) {
  const input = String(s);
  const re = /(\\*\\*[^*]+\\*\\*|\`[^\`]+\`|\\[[^\\]]+\\]\\([^)]+\\))/g;
  let out = '';
  let last = 0;
  let m;
  while ((m = re.exec(input)) !== null) {
    if (m.index > last) out += esc(input.slice(last, m.index));
    const tok = m[0];
    if (tok.startsWith('**') && tok.endsWith('**')) {
      out += '<strong>' + esc(tok.slice(2, -2)) + '</strong>';
    } else if (tok.startsWith('\`') && tok.endsWith('\`')) {
      out += '<code>' + esc(tok.slice(1, -1)) + '</code>';
    } else {
      const lm = tok.match(/^\\[([^\\]]+)\\]\\(([^)]+)\\)$/);
      if (lm) {
        const href = safeUrl(lm[2]);
        out += href
          ? '<a href="' + esc(href) + '" target="_blank" rel="noopener noreferrer">' + esc(lm[1]) + '</a>'
          : esc(tok);
      } else {
        out += esc(tok);
      }
    }
    last = re.lastIndex;
  }
  if (last < input.length) out += esc(input.slice(last));
  return out;
}

const countRendered = ${countRendered.toString()};

const secById = Object.fromEntries(D.sections.map(s => [s.id, s]));
function sectionItemCount(s) {
  if (!s) return 0;
  let n = 0;
  for (const b of s.blocks) {
    if (b.type === 'table') n += b.rows.length;
    else if (b.type === 'ol') n += b.items.length;
    else if (b.type === 'ul') n += b.items.length;
    else if (b.type === 'p') n += 1;
  }
  return n;
}
function tableRowCount(s) {
  if (!s) return 0;
  return s.blocks.filter(b => b.type === 'table').reduce((a, b) => a + b.rows.length, 0);
}

const cBuilt = tableRowCount(secById.s1);
const cProved = sectionItemCount(secById.s2);
const cUnverified = sectionItemCount(secById.s3);
const cGaps = tableRowCount(secById.s4);
const cState = sectionItemCount(secById.s5);
const cRepro = sectionItemCount(secById.s6) + sectionItemCount(secById.s7);

const TABS = [
  { id: 'summary', label: 'Summary', count: null },
  { id: 'built', label: 'What was built', count: cBuilt },
  { id: 'proved', label: 'PROVED', count: cProved },
  { id: 'unverified', label: 'UNVERIFIED', count: cUnverified },
  { id: 'gaps', label: 'COULD STILL FAIL', count: cGaps },
  { id: 'state', label: 'State and timeline', count: cState },
  { id: 'reproduce', label: 'How to reproduce', count: cRepro },
  { id: 'original', label: 'Original', count: null },
];

// Split a numbered item into bold lead (up to first ". " or ": ", only if bold in markdown) and rest.
function splitBoldLead(text) {
  const m = text.match(/^\\*\\*([^*]+)\\*\\*\\s*(.*)$/);
  if (!m) return { lead: '', rest: text };
  const inside = m[1];
  const after = m[2];
  const sep = inside.match(/^(.+?[.:])\\s+(.*)$/);
  if (sep) {
    return { lead: sep[1], rest: (sep[2] + (after ? ' ' + after : '')).trim() };
  }
  if (after.startsWith(': ')) {
    return { lead: inside + ':', rest: after.slice(2).trim() };
  }
  if (after.startsWith('. ')) {
    return { lead: inside + '.', rest: after.slice(2).trim() };
  }
  return { lead: inside, rest: after.trim() };
}

function renderBlocks(section) {
  if (!section) return '';
  const parts = [];
  for (const b of section.blocks) {
    if (b.type === 'table') {
      for (const row of b.rows) {
        const title = inlineMd(row[0]);
        const pairs = [];
        for (let c = 1; c < b.headers.length; c++) {
          pairs.push('<dt>' + esc(b.headers[c]) + '</dt><dd>' + inlineMd(row[c]) + '</dd>');
        }
        parts.push('<article class="card"><h3>' + title + '</h3><dl>' + pairs.join('') + '</dl></article>');
      }
    } else if (b.type === 'ol') {
      for (const item of b.items) {
        const sp = splitBoldLead(item.text);
        const body = sp.lead
          ? '<h3>' + inlineMd(sp.lead) + '</h3>' + (sp.rest ? '<p>' + inlineMd(sp.rest) + '</p>' : '')
          : '<h3>Item ' + item.num + '</h3><p>' + inlineMd(sp.rest) + '</p>';
        parts.push('<article class="card ol-card"><div class="ol-num" aria-hidden="true">' + item.num + '</div><div>' + body + '</div></article>');
      }
    } else if (b.type === 'ul') {
      for (const text of b.items) {
        const sp = splitBoldLead(text);
        if (sp.lead) {
          parts.push('<article class="card compact"><h3>' + inlineMd(sp.lead) + '</h3>' + (sp.rest ? '<p>' + inlineMd(sp.rest) + '</p>' : '') + '</article>');
        } else {
          const cut = text.match(/^([^.:]{6,60}?[.:])\\s+(.*)$/);
          if (cut) {
            parts.push('<article class="card compact"><h3>' + inlineMd(cut[1]) + '</h3><p>' + inlineMd(cut[2]) + '</p></article>');
          } else {
            parts.push('<article class="card compact"><h3>Note</h3><p>' + inlineMd(text) + '</p></article>');
          }
        }
      }
    } else if (b.type === 'p') {
      parts.push('<p>' + inlineMd(b.text) + '</p>');
    }
  }
  return parts.join('');
}

function renderTimelineFromS1() {
  const s1 = secById.s1;
  if (!s1) return '';
  const tbl = s1.blocks.find(b => b.type === 'table');
  if (!tbl) return '';
  const items = tbl.rows.map(row => {
    const slice = row[0] || '';
    const desc = row[1] || '';
    const prCell = row[2] || '';
    const prLinks = [];
    const re = /\\[([^\\]]+)\\]\\(([^)]+)\\)/g;
    let m;
    while ((m = re.exec(prCell)) !== null) {
      const href = safeUrl(m[2]);
      if (href) {
        prLinks.push('<span class="pill"><a href="' + esc(href) + '" target="_blank" rel="noopener noreferrer">' + esc(m[1]) + '</a></span>');
      } else {
        prLinks.push('<span class="pill">' + esc(m[1]) + '</span>');
      }
    }
    if (prLinks.length === 0 && prCell) {
      prLinks.push('<span class="pill">' + esc(prCell) + '</span>');
    }
    return '<article class="card tl-item"><h3>' + inlineMd(slice) + '</h3><p>' + inlineMd(desc) + '</p><div class="tl-chips">' + prLinks.join('') + '</div></article>';
  });
  return '<div class="timeline" aria-label="Build timeline">' + items.join('') + '</div>';
}

function renderTabBody(id) {
  if (id === 'summary') {
    const introHtml = D.intro && D.intro.length
      ? '<div class="intro-box"><h3>Report scope</h3>' + D.intro.map(p => '<p>' + inlineMd(p) + '</p>').join('') + '</div>'
      : '';
    return '<div class="panel-head"><h2>Overview</h2><p>Pick a tab above or click one of the four count tiles to inspect the evidence.</p></div>' + introHtml;
  }
  if (id === 'built') {
    return '<div class="panel-head"><h2>' + esc(secById.s1.heading) + '</h2></div>' + renderBlocks(secById.s1);
  }
  if (id === 'proved') {
    return '<div class="panel-head"><h2>' + esc(secById.s2.heading) + '</h2></div>' + renderBlocks(secById.s2);
  }
  if (id === 'unverified') {
    return '<div class="panel-head"><h2>' + esc(secById.s3.heading) + '</h2></div>' + renderBlocks(secById.s3);
  }
  if (id === 'gaps') {
    return '<div class="panel-head"><h2>' + esc(secById.s4.heading) + '</h2></div>' + renderBlocks(secById.s4);
  }
  if (id === 'state') {
    return '<div class="panel-head"><h2>Timeline of slices (from section 1)</h2></div>'
      + renderTimelineFromS1()
      + '<div class="panel-head"><h2>' + esc(secById.s5.heading) + '</h2></div>'
      + renderBlocks(secById.s5);
  }
  if (id === 'reproduce') {
    return '<div class="panel-head"><h2>' + esc(secById.s6.heading) + '</h2></div>'
      + renderBlocks(secById.s6)
      + '<div class="panel-head"><h2>' + esc(secById.s7.heading) + '</h2></div>'
      + renderBlocks(secById.s7);
  }
  if (id === 'original') {
    return '<div class="panel-head"><h2>Original markdown report</h2><p>Exact text of docs/blackbox/RELIABILITY-REPORT.md.</p></div>'
      + '<div class="md-wrap"><div class="md-toolbar"><span class="sub">Source markdown</span><button type="button" class="btn" id="copy-md">Copy</button></div>'
      + '<pre class="md-pre" tabindex="0">' + esc(D.md) + '</pre></div>';
  }
  return '';
}

const tilesEl = document.getElementById('tiles');
tilesEl.innerHTML = [
  { id: 'built', cls: 't-built', num: cBuilt, lbl: 'built', hint: 'Table rows in section 1' },
  { id: 'proved', cls: 't-proved', num: cProved, lbl: 'PROVED', hint: 'Items in section 2' },
  { id: 'unverified', cls: 't-unverified', num: cUnverified, lbl: 'UNVERIFIED', hint: 'Items in section 3' },
  { id: 'gaps', cls: 't-gaps', num: cGaps, lbl: 'COULD STILL FAIL', hint: 'Rows in section 4' },
].map(t =>
  '<button type="button" class="tile ' + t.cls + '" data-jump="' + t.id + '">'
  + '<span class="num">' + t.num + '</span>'
  + '<span class="lbl">' + esc(t.lbl) + '</span>'
  + '<span class="hint">' + esc(t.hint) + '</span>'
  + '</button>'
).join('');

const tablistEl = document.getElementById('tablist');
const jumpEl = document.getElementById('jump');
tablistEl.innerHTML = TABS.map((t, idx) =>
  '<button type="button" role="tab" class="tab" id="tab-' + t.id + '" data-tab="' + t.id + '" aria-controls="panel" aria-selected="false">'
  + esc(t.label)
  + (t.count !== null ? '<span class="cnt">(' + t.count + ')</span>' : '')
  + '</button>'
).join('');
jumpEl.innerHTML = TABS.map((t, idx) =>
  '<option value="' + t.id + '">' + (idx + 1) + '. ' + esc(t.label) + (t.count !== null ? ' (' + t.count + ')' : '') + '</option>'
).join('');

const panelEl = document.getElementById('panel');
const prevBtns = [document.getElementById('prev'), document.getElementById('prev2')];
const nextBtns = [document.getElementById('next'), document.getElementById('next2')];
const posEls = [document.getElementById('pos'), document.getElementById('pos2')];

let currentIndex = 0;

function selectTab(id, updateHash) {
  let idx = TABS.findIndex(t => t.id === id);
  if (idx === -1) idx = 0;
  currentIndex = idx;
  const tab = TABS[idx];
  TABS.forEach((t, i) => {
    const btn = document.getElementById('tab-' + t.id);
    const sel = i === idx;
    btn.setAttribute('aria-selected', sel ? 'true' : 'false');
    btn.tabIndex = sel ? 0 : -1;
  });
  jumpEl.value = tab.id;
  panelEl.setAttribute('aria-labelledby', 'tab-' + tab.id);
  panelEl.innerHTML = renderTabBody(tab.id);

  const posText = (idx + 1) + ' of ' + TABS.length;
  posEls.forEach(el => { el.textContent = posText; });
  prevBtns.forEach(b => { b.disabled = idx === 0; });
  nextBtns.forEach(b => { b.disabled = idx === TABS.length - 1; });

  if (tab.id === 'original') {
    const copyBtn = document.getElementById('copy-md');
    if (copyBtn) {
      copyBtn.addEventListener('click', () => {
        if (navigator.clipboard && navigator.clipboard.writeText) {
          navigator.clipboard.writeText(D.md).then(() => { copyBtn.textContent = 'Copied'; }, () => { copyBtn.textContent = 'Copy failed'; });
        } else {
          copyBtn.textContent = 'Select text to copy';
        }
      });
    }
  }

  if (updateHash && location.hash !== '#' + tab.id) {
    history.replaceState(null, '', '#' + tab.id);
  }
}

tilesEl.addEventListener('click', e => {
  const btn = e.target.closest('[data-jump]');
  if (btn) selectTab(btn.getAttribute('data-jump'), true);
});
tablistEl.addEventListener('click', e => {
  const btn = e.target.closest('[data-tab]');
  if (btn) selectTab(btn.getAttribute('data-tab'), true);
});
jumpEl.addEventListener('change', () => selectTab(jumpEl.value, true));
prevBtns.forEach(b => b.addEventListener('click', () => {
  if (currentIndex > 0) selectTab(TABS[currentIndex - 1].id, true);
}));
nextBtns.forEach(b => b.addEventListener('click', () => {
  if (currentIndex < TABS.length - 1) selectTab(TABS[currentIndex + 1].id, true);
}));

document.addEventListener('keydown', e => {
  if (e.altKey || e.ctrlKey || e.metaKey) return;
  const tag = e.target && e.target.tagName;
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
  if (e.key === 'ArrowLeft' && currentIndex > 0) {
    selectTab(TABS[currentIndex - 1].id, true);
  } else if (e.key === 'ArrowRight' && currentIndex < TABS.length - 1) {
    selectTab(TABS[currentIndex + 1].id, true);
  }
});

window.addEventListener('hashchange', () => {
  const h = location.hash.replace(/^#/, '');
  if (h) selectTab(h, false);
});

const totalItems = countRendered(D);
document.getElementById('footer-count').textContent = totalItems + ' items shown of ' + totalItems + ' in the report';

const initialHash = location.hash.replace(/^#/, '');
selectTab(initialHash || 'summary', false);
</script>
</body>
</html>
`
}

function main() {
  const md = fs.readFileSync(inputFile, 'utf8')
  const model = parseMarkdown(md)
  const counts = assertCountsMatch(md, model)
  const out = buildHtml(model)

  if (process.argv.includes('--check')) {
    if (!fs.existsSync(outputFile) || fs.readFileSync(outputFile, 'utf8') !== out) {
      console.error('docs/blackbox/reliability-report-explorer.html is out of date: run node tools/blackbox/build-reliability-explorer.mjs')
      process.exit(1)
    }
    console.log(
      `ok: ${counts.total} items (${counts.tableRows} table rows, ${counts.olItems} numbered, ${counts.ulItems} bullets, ${counts.paragraphs} paragraphs)`,
    )
    return
  }

  fs.writeFileSync(outputFile, out, 'utf8')
  console.log(
    `wrote docs/blackbox/reliability-report-explorer.html: ${counts.total} items (${counts.tableRows} table rows, ${counts.olItems} numbered, ${counts.ulItems} bullets, ${counts.paragraphs} paragraphs)`,
  )
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main()
}
