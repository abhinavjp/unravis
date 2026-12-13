#!/usr/bin/env node
// Builds docs/ci/instant-baseline-explorer.html (one file, double click, data inside) from docs/ci/instant-baseline.json.
//   node tools/instant/build-baseline.mjs [--check]
// --check exits 1 when the committed html differs from what the json would produce (CI keeps them in step).
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');
const src = path.join(root, 'docs/ci/instant-baseline.json');
const dst = path.join(root, 'docs/ci/instant-baseline-explorer.html');

export function html(data) {
  const json = JSON.stringify(data).replace(/</g, '\\u003c');
  return `<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Unravis: where every second of the feedback loop goes</title>
<style>
:root{--bg:#f6f7f9;--card:#fff;--ink:#1b1f24;--mute:#5b6570;--line:#dde1e6;--accent:#2f5bd8;--warm:#2f5bd8;--cold:#b9770e;--ok:#1f8a4c;--bad:#b42318}
@media (prefers-color-scheme:dark){:root{--bg:#14171b;--card:#1d2127;--ink:#e8eaed;--mute:#9aa3ad;--line:#2d333b;--accent:#7b9dff;--warm:#7b9dff;--cold:#e3a53a;--ok:#4cc27d;--bad:#f2736b}}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--ink);font:15px/1.5 system-ui,-apple-system,Segoe UI,Roboto,sans-serif}
header,main{max-width:1280px;margin:auto;padding:16px 24px}h1{font-size:1.35rem;margin:0 0 4px}h2{font-size:1.05rem;margin:22px 0 6px}.sub{color:var(--mute);margin:0;max-width:110ch}
.bar{display:flex;flex-wrap:wrap;gap:8px;align-items:center;margin:12px 0}.bar input,.bar select{padding:6px 10px;border:1px solid var(--line);border-radius:6px;background:var(--card);color:var(--ink)}
.card{background:var(--card);border:1px solid var(--line);border-radius:10px;margin:0 0 12px;padding:12px 16px}
.row{display:grid;grid-template-columns:minmax(260px,38%) 1fr 150px;gap:10px;align-items:center;padding:3px 0;border-bottom:1px solid var(--line)}.row:last-child{border:0}
.lab{font-size:.92rem}.num{font-variant-numeric:tabular-nums;text-align:right;color:var(--mute);font-size:.88rem}.track{background:var(--bg);border-radius:4px;height:14px;position:relative}.fill{height:14px;border-radius:4px;background:var(--warm);min-width:2px}
.fill.cold{background:var(--cold)}.fill.gh{background:var(--ok)}.tag{display:inline-block;font-size:.75rem;border:1px solid var(--line);border-radius:999px;padding:0 8px;margin-left:6px;color:var(--mute)}
.goal{border-left:4px solid var(--ok);padding-left:12px;color:var(--mute)}.note{color:var(--mute);font-size:.88rem;margin:4px 0 8px}
table{border-collapse:collapse;width:100%;font-size:.9rem}th,td{text-align:left;padding:4px 8px;border-bottom:1px solid var(--line)}td.n{text-align:right;font-variant-numeric:tabular-nums}
</style></head><body>
<header><h1>Where every second of the feedback loop goes</h1><p class="sub" id="sub"></p></header>
<main>
<div class="card goal" id="goal"></div>
<div class="bar"><input id="q" placeholder="Filter scenarios" size="30"><select id="grp"><option value="">All groups</option></select><label><input type="checkbox" id="logscale"> log scale</label></div>
<div id="out"></div>
<h2>How precise is today's selection? (impact.mjs on the fixed commit set)</h2>
<div class="card"><table id="sel"></table><p class="note" id="selnote"></p></div>
<h2>GitHub (hosted runners, median of recent runs)</h2>
<div class="card" id="gh"></div>
</main>
<script id="data" type="application/json">${json}</script>
<script>
const D=JSON.parse(document.getElementById('data').textContent);const $=id=>document.getElementById(id);
const esc=s=>String(s).replace(/[&<>"]/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c]));
$('sub').textContent=D.subtitle;$('goal').textContent=D.goal;
const groups=[...new Set(D.scenarios.map(s=>s.group))];groups.forEach(g=>$('grp').add(new Option(g,g)));
const fmt=x=>x==null?'-':x>=100?x.toFixed(0)+' s':x>=10?x.toFixed(1)+' s':x.toFixed(2)+' s';
function bars(rows,cls){const max=Math.max(...rows.map(r=>r.median||0),1e-6),log=$('logscale').checked;
 const w=v=>log?Math.max(1,100*Math.log10(1+v*100)/Math.log10(1+max*100)):Math.max(0.5,100*v/max);
 return rows.map(r=>'<div class="row"><div class="lab">'+esc(r.label)+(r.cold?'<span class="tag">cold cache</span>':'')+'</div><div class="track"><div class="fill '+(cls||(r.cold?'cold':''))+'" style="width:'+w(r.median||0)+'%"></div></div><div class="num">'+fmt(r.median)+' <span title="min to max over '+r.n+' runs">('+fmt(r.min)+' to '+fmt(r.max)+')</span></div></div>').join('')}
function render(){const q=$('q').value.toLowerCase(),g=$('grp').value;
 const rows=D.scenarios.filter(s=>(!g||s.group===g)&&(!q||(s.label+s.group).toLowerCase().includes(q)));
 $('out').innerHTML=groups.filter(x=>rows.some(r=>r.group===x)).map(x=>'<div class="card"><b>'+esc(x)+'</b>'+(D.groupNotes[x]?'<div class="note">'+esc(D.groupNotes[x])+'</div>':'')+bars(rows.filter(r=>r.group===x))+'</div>').join('')||'<div class="card">Nothing matches.</div>';}
['q','grp','logscale'].forEach(i=>$(i).addEventListener('input',render));render();
$('sel').innerHTML='<tr><th>Change class</th><th class="n">files</th><th class="n">Go packages run</th><th class="n">e2e specs run</th><th class="n">impact.mjs seconds</th><th>widens to everything?</th></tr>'+D.selection.map(r=>'<tr><td>'+esc(r.class)+'</td><td class="n">'+r.files+'</td><td class="n">'+esc(r.packages)+'</td><td class="n">'+esc(r.e2e)+'</td><td class="n">'+(r.seconds==null?'-':r.seconds.toFixed(1))+'</td><td>'+esc(r.widen)+'</td></tr>').join('');
$('selnote').textContent=D.selectionNote;
$('gh').innerHTML=bars(D.github,'gh')+'<p class="note">'+esc(D.githubNote)+'</p>';
</script></body></html>
`;
}

export function build() {
  const data = JSON.parse(fs.readFileSync(src, 'utf8'));
  return html(data);
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const out = build();
  if (process.argv.includes('--check')) {
    const cur = fs.existsSync(dst) ? fs.readFileSync(dst, 'utf8') : '';
    if (cur.replace(/\r\n/g, "\n") !== out) { console.error('docs/ci/instant-baseline-explorer.html is stale: run node tools/instant/build-baseline.mjs'); process.exit(1); }
    console.log('instant-baseline-explorer.html is current');
  } else { fs.writeFileSync(dst, out); console.log(`wrote ${path.relative(root, dst)} (${out.length} bytes)`); }
}
