// Builds explorer.html: a one-file, no-server visual explorer of this package.
// Reading and understanding only, not a decision workflow. Every step is in the page from the start (instant Back and Next).
// Run from the repository root: node docs/research/rc-agent-grooming/build-explorer.mjs
import fs from 'node:fs';

const dir = 'docs/research/rc-agent-grooming/';
const read = (f) => fs.readFileSync(dir + f, 'utf8').replace(/\r/g, '');
const esc = (s) => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
const md = (s) => esc(s).replace(/`([^`]+)`/g, '<code>$1</code>').replace(/\*\*([^*]+)\*\*/g, '<b>$1</b>');

const readme = read('README.md'), graph = read('GRAPH.md'), decisions = read('DECISIONS.md'), rules = read('SHARED-RULES.md');

// --- data from GRAPH.md ---
const rowsOf = (text, heading) => {
  const start = text.indexOf(heading);
  if (start < 0) return [];
  const block = text.slice(start).split('\n').slice(1);
  const out = [];
  for (const l of block) {
    if (/^#{1,3} /.test(l) && out.length) break;
    if (/^\|/.test(l) && !/^\|[-| ]+\|$/.test(l)) out.push(l.split('|').slice(1, -1).map((c) => c.trim()));
  }
  return out.slice(1); // drop header
};
const perItem = rowsOf(graph, '### Packets per item, release and risk');
const items84 = perItem.filter((r) => /^BL-/.test(r[0]));
const total = perItem.find((r) => /All packets/.test(r[0]));
const roundTable = (heading) => rowsOf(graph, heading).map((r) => ({ n: r[0], count: Number(r[1]), text: r[2] }));
const r84 = roundTable('## (b) rc.84 builder rounds'), r85 = roundTable('## (c) rc.85 builder rounds');
const chain = (label) => (graph.match(new RegExp('### ' + label + '[^\\n]*?(\\d+) packets in a row')) ?? [])[1];
const chain84 = chain('rc\\.84'), chain85 = chain('rc\\.85');

// --- decisions ---
const dsec = (name) => {
  const m = decisions.match(new RegExp('## ' + name + ' \\((\\d+)\\)\\n\\n([\\s\\S]*?)(?=\\n## |$)'));
  return m ? { n: m[1], rows: m[2].split('\n').filter((l) => /^\| BL-/.test(l)).map((l) => l.split('|').slice(1, -1).map((c) => c.trim())) } : { n: 0, rows: [] };
};
const choices = dsec('Real choices'), confirms = dsec('Confirmations');

const bar = (a, b, max) => `<span class="bar"><i class="b84" style="width:${(a / max) * 100}%"></i><i class="b85" style="width:${(b / max) * 100}%"></i></span>`;
const maxPk = Math.max(...items84.map((r) => Number(r[5])));

const itemCards = items84.map((r) => `
  <article class="card"><h3>${esc(r[0])}</h3><p class="big">${esc(r[5])} <small>packets</small></p>
  ${bar(Number(r[1]), Number(r[2]), maxPk)}<p class="muted">${esc(r[1])} in rc.84 · ${esc(r[2])} in rc.85 · ${esc(r[3])} deferred last · ${esc(r[4])} held · risk: ${esc(r[7])} medium, ${esc(r[8])} high</p></article>`).join('');

const roundBars = (rounds) => {
  const max = Math.max(...rounds.map((r) => r.count));
  return rounds.map((r) => `<div class="rrow"><span class="rn">Round ${esc(r.n)}</span><span class="rbar"><i style="width:${(r.count / max) * 100}%"></i></span><span class="rc">${r.count}</span></div>`).join('');
};

const decCards = (rows, limit) => rows.slice(0, limit).map((r) => `
  <article class="dec"><b>${esc(r[0])} · ${esc(r[1].split(' ')[0])}</b><p>${esc(r[1].replace(/^D-\d+\s*/, ''))}</p>
  <p class="muted">Recommended: ${md(r[2])}</p><p class="muted">If you stay silent: ${md(r[3])}</p></article>`).join('');

const detail = (title, text) => `<details><summary>${esc(title)}</summary><pre>${esc(text)}</pre></details>`;

const steps = [
  { t: 'The answer', h: `<h2>141 packets are ready (111 to build, 21 deferred last, 9 held); nothing is built.</h2>
    <div class="cards4">
      <article class="card"><p class="big">${esc(total[5])}</p><p>work packets (${esc(total[3])} deferred last, ${esc(total[4])} held), each with checks a builder can run</p></article>
      <article class="card"><p class="big">${esc(total[1])} / ${esc(total[2])}</p><p>packets in rc.84 / rc.85</p></article>
      <article class="card"><p class="big">${esc(chain84)}</p><p>merges in a row at the longest, for rc.84</p></article>
      <article class="card"><p class="big">${Number(choices.n) + Number(confirms.n)}</p><p>open decisions: ${choices.n} real choices, ${confirms.n} confirmations</p></article>
    </div><p class="muted">Remote writes always wait for your own typed message. Five Opus security reviews are planned (BL-1007 has two), see REPLAN-2026-12-08.md.</p>` },
  { t: 'The ten items', h: `<h2>Ten items, from 8 to 22 packets each</h2><div class="legend"><i class="b84"></i> rc.84 <i class="b85"></i> rc.85</div><div class="cards5">${itemCards}</div>` },
  { t: 'rc.84 rounds', h: `<h2>rc.84: ${r84.length} rounds, ${esc(chain84)} merges at the longest</h2><p class="muted">Packets in one round can be built at the same time. Several files are shared, so some packets must merge in a fixed order.</p>${roundBars(r84)}` },
  { t: 'rc.85 rounds', h: `<h2>rc.85: ${r85.length} rounds, ${esc(chain85)} at the longest</h2><p class="muted">Starts after rc.84 is merged and you approve the prototypes in the BL-1011 round.</p>${roundBars(r85)}` },
  { t: 'What needs you', h: `<h2>Four kinds of things only you can do</h2><div class="cards4">
      <article class="card"><p class="big">${choices.n}</p><p>real choices (all have a recommended answer)</p></article>
      <article class="card"><p class="big">1</p><p>prototype round (BL-1011); every screen waits for it</p></article>
      <article class="card"><p class="big">5</p><p>Opus security reviews: BL-1004, BL-1006, BL-1007 (design and code), BL-1010 (deferred last)</p></article>
      <article class="card"><p class="big">10</p><p>live-proof packets; each remote write is your own typed message</p></article></div>` },
  { t: 'The choices', h: `<h2>The ${choices.n} real choices</h2><p class="muted">For reading. Answer in chat as "BL-1003 D-1 A" or "all recommended".</p><div class="decs">${decCards(choices.rows, 60)}</div>` },
  { t: 'The confirmations', h: `<h2>The ${confirms.n} confirmations</h2><p class="muted">Technical defaults. They go ahead unless you object.</p><div class="decs">${decCards(confirms.rows, 60)}</div>` },
  { t: 'How it was checked', h: `<h2>Checked twice by fresh readers; never built</h2><div class="cards4">
      <article class="card"><p class="big">131</p><p>findings in round 1 (13 blockers), all answered</p></article>
      <article class="card"><p class="big">77</p><p>findings in round 2, all answered</p></article>
      <article class="card"><p class="big">438</p><p>check commands run against today's code</p></article>
      <article class="card"><p class="big">0</p><p>dependency cycles</p></article></div>
      <p class="warn"><b>Not verified:</b> no packet was built or run, nothing was tested on a live server, hub research is snippet-level.</p>` },
  { t: 'Risks', h: `<h2>What can go wrong</h2><div class="cards3">
      <article class="card"><h3>Merge line</h3><p>Shared doors files force one-at-a-time merges (${esc(chain84)} for rc.84).</p></article>
      <article class="card"><h3>Hot files</h3><p>Builders will hit rebase conflicts; generated files are regenerated, not merged by hand.</p></article>
      <article class="card"><h3>Split features</h3><p>BL-1002, BL-1003, BL-1008 ship backend first and screens later, so each needs a partial-group line.</p></article></div>` },
  { t: 'The full text', h: `<h2>The original Markdown, unchanged</h2><p class="muted">Everything above is built from these. Nothing was dropped.</p>${detail('README.md', readme)}${detail('GRAPH.md', graph)}${detail('DECISIONS.md', decisions)}${detail('SHARED-RULES.md', rules)}` },
];

const html = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>RC Agent grooming package: explorer</title>
<style>
:root{--bg:#f6f4ef;--ink:#1d2330;--mut:#5b6474;--card:#fff;--line:#e0dccf;--a:#1f5eff;--b:#9aa7c7;--warn:#fff4d6}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--ink);font:16px/1.5 system-ui,Segoe UI,sans-serif}
header{position:sticky;top:0;background:var(--bg);border-bottom:1px solid var(--line);padding:10px 20px;z-index:2}
header .row{display:flex;align-items:center;gap:12px}header h1{font-size:15px;margin:0;flex:1}
.prog{height:6px;background:var(--line);border-radius:3px;margin-top:8px}.prog i{display:block;height:100%;background:var(--a);border-radius:3px;transition:width .2s}
main{max-width:1100px;margin:0 auto;padding:20px}section{display:none}section.on{display:block}
h2{font-size:26px;margin:.2em 0 .6em}.muted{color:var(--mut);font-size:14px}.big{font-size:34px;font-weight:700;margin:0}.big small{font-size:14px;font-weight:400;color:var(--mut)}
.card,.dec{background:var(--card);border:1px solid var(--line);border-radius:10px;padding:14px}.card h3{margin:0 0 4px;font-size:15px}
.cards4{display:grid;grid-template-columns:repeat(auto-fit,minmax(200px,1fr));gap:12px}.cards5{display:grid;grid-template-columns:repeat(auto-fit,minmax(190px,1fr));gap:12px}.cards3{display:grid;grid-template-columns:repeat(auto-fit,minmax(260px,1fr));gap:12px}
.bar{display:flex;height:8px;background:var(--line);border-radius:4px;overflow:hidden}.bar i,.legend i{display:inline-block}.b84{background:var(--a)}.b85{background:var(--b)}.legend{font-size:13px;color:var(--mut);margin-bottom:8px}.legend i{width:12px;height:12px;border-radius:2px;vertical-align:-2px;margin:0 4px 0 10px}
.rrow{display:grid;grid-template-columns:80px 1fr 30px;gap:10px;align-items:center;margin:4px 0;font-size:14px}.rbar{background:var(--line);height:14px;border-radius:3px}.rbar i{display:block;height:100%;background:var(--a);border-radius:3px}
.decs{display:grid;grid-template-columns:repeat(auto-fill,minmax(310px,1fr));gap:10px}.dec p{margin:.3em 0}
.warn{background:var(--warn);border:1px solid #e8d49a;border-radius:8px;padding:10px 14px}
details{background:var(--card);border:1px solid var(--line);border-radius:8px;margin:8px 0;padding:8px 14px}summary{cursor:pointer;font-weight:600}pre{white-space:pre-wrap;font:13px/1.45 ui-monospace,Consolas,monospace;max-height:60vh;overflow:auto}
code{background:#eee9dc;padding:0 4px;border-radius:3px}
nav{position:sticky;bottom:0;background:var(--bg);border-top:1px solid var(--line);padding:10px 20px;display:flex;gap:10px;justify-content:space-between;align-items:center}
button{font:inherit;padding:8px 18px;border:1.5px solid var(--a);color:var(--a);background:transparent;border-radius:8px;cursor:pointer}button:disabled{opacity:.35;cursor:default}button:focus-visible{outline:3px solid #7aa2ff}
.dots{display:flex;gap:6px;flex-wrap:wrap;justify-content:center}.dots a{width:10px;height:10px;border-radius:50%;background:var(--line);cursor:pointer}.dots a.on{background:var(--a)}
@media(max-width:600px){h2{font-size:21px}.rrow{grid-template-columns:62px 1fr 26px}}
@media(prefers-reduced-motion:reduce){.prog i{transition:none}}
</style></head><body>
<header><div class="row"><h1>RC Agent grooming package</h1><span id="lbl" class="muted"></span></div><div class="prog"><i id="pg"></i></div></header>
<main>${steps.map((s, i) => `<section id="s${i}" aria-label="${esc(s.t)}">${s.h}</section>`).join('\n')}</main>
<nav><button id="bk">Back</button><div class="dots" id="dots">${steps.map((s, i) => `<a data-i="${i}" title="${esc(s.t)}"></a>`).join('')}</div><button id="nx">Next</button></nav>
<script>
const N=${steps.length},T=${JSON.stringify(steps.map((s) => s.t))};let i=0;
const $=(x)=>document.getElementById(x);
function go(k){i=Math.max(0,Math.min(N-1,k));document.querySelectorAll('section').forEach((s,j)=>s.classList.toggle('on',j===i));
document.querySelectorAll('#dots a').forEach((a,j)=>a.classList.toggle('on',j===i));$('lbl').textContent='Step '+(i+1)+' of '+N+': '+T[i];
$('pg').style.width=((i+1)/N*100)+'%';$('bk').disabled=i===0;$('nx').disabled=i===N-1;history.replaceState(null,'','#'+i);scrollTo(0,0);}
$('bk').onclick=()=>go(i-1);$('nx').onclick=()=>go(i+1);
document.querySelectorAll('#dots a').forEach(a=>a.onclick=()=>go(+a.dataset.i));
addEventListener('keydown',e=>{if(e.target.closest('details,pre'))return;if(e.key==='ArrowRight')go(i+1);if(e.key==='ArrowLeft')go(i-1);});
go(+(location.hash.slice(1)||0));
</script></body></html>`;
fs.writeFileSync(dir + 'explorer.html', html);
console.log('explorer.html', html.length, 'bytes,', steps.length, 'steps');
