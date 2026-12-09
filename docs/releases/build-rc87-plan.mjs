// Builds docs/releases/RC87-PLAN.md and docs/releases/rc87-explorer.html (Back/Next, MoSCoW lanes) from rc87-groomed.json
// plus the hand-curated picks below. Run from the repository root: node docs/releases/build-rc87-plan.mjs
// The groomed file holds one row per open backlog item (810 on 2026-12-09): value, effort, risk, depends, ui, parity,
// moscow, rc and a one-line reason, drafted by a hub model (lane pi-qwen3-5-397b-a17b) from each item's first 330 characters.
// The model rows are a first pass. The lanes below (fixed scope, Must, Should, Could, Won't, live checks) are Claude's own
// curation after reading the full text of every pick.
import fs from 'node:fs';

const dir = 'docs/releases/';
const rows = JSON.parse(fs.readFileSync(dir + 'rc87-groomed.json', 'utf8'));
const byId = new Map(rows.map((r) => [r.id, r]));
const esc = (s) => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
const md = (s) => esc(s).replace(/`([^`]+)`/g, '<code>$1</code>').replace(/\*\*([^*]+)\*\*/g, '<b>$1</b>');
const HOURS = { S: 1, M: 3, L: 6 };

// ---- curated lanes -------------------------------------------------------------------------------------------------
const fixed = [
  ['BL-1016', 'IIS site names beside the site id', 'Merged (PR 861)', 'S', 'Read on a real IIS host is owed.'],
  ['BL-1017', 'CPU speed: % Processor Performance', 'Backend PR in the gate; chart-picker names ride with the chart set', 'S', 'Read on a real server recording is owed.'],
  ['BL-1019', 'All disks together: read and write time', 'Backend PR in the gate (same PR); picker names with the chart set', 'S', 'Needs a multi-disk server to read.'],
  ['BL-1018', 'Record every process (opt-in setting) with a measured cost', 'Measurement and setting half built; the "What to record" toggle needs a prototype', 'M', 'Needs the cost numbers from this PC, then your call D1.'],
  ['BL-1002', 'IIS request log chart screen', 'Built to the approved prototype; full fidelity gates owed', 'M', 'Gate run, contact-sheet review, attestation, then one PR.'],
  ['BL-1003', 'Waiting requests (HTTP queue) screen', 'Built to the approved prototype; full fidelity gates owed', 'M', 'Same PR as BL-1002; site names per pool is your earlier open call.']
];
const ride = [
  ['BL-1022', 'Logs and diagnostics through CLI, MCP and Code Mode (PR 860)'],
  ['BL-797', 'Scheduled tasks run hidden, output to log files (PR 797)'],
  ['PR 858', 'Releases "What\'s new" guideline: pictures where they explain better than text']
];
const built = [
  ['BL-1005', 'Coverage window plan and packet P-01b', 'Built in worktrees; ship one at a time through the gate'],
  ['BL-1004', 'SQL deadlocks and plan changes packet P-01', 'Built; P-02 waits for P-01 to merge'],
  ['BL-1012', 'Ranked answers packet P-01', 'Built; ships after the plan PR']
];
const must = [
  ['BL-996', 'Factory routing check can no longer fail a cloud-pushed PR', 'S', 'Without it any PR pushed without local prepush fails the fast gate on 13 Dec (stop-gap date).'],
  ['BL-827', 'Blackbox self-update survives a refused rename and says why', 'M', 'Live incident: UK-01 recorder stayed stopped 1 min 44 s after an update. Not built yet.'],
  ['BL-812', 'SQL sampler must not treat a slow answer as failure', 'M', 'Your rule "server latency is not ours": limit our own load, never enforce server latency. Not built yet.'],
  ['BL-460', 'Clear the govulncheck findings, make the scan blocking again', 'M', 'Supply-chain gate is off until this lands. Mongo driver bump risks MongoDB 3.4 (call D3).']
];
const should = [
  ['BL-813', 'Recorder backs off from its own overspend only', 'M', 'Pairs with BL-812 (same rule).'],
  ['BL-828', 'Self-update also stops and restarts the SQL service', 'M', 'Same live-incident family as BL-827.'],
  ['BL-873', 'Key Keeper pipe listener hang (same bug as BL-745)', 'S', 'Small, same bug class as one already fixed.'],
  ['RV-SEC-1', 'Keeper sql.import accepts records Save would refuse', 'S', 'Security (medium); needs the Opus security review before merge.'],
  ['BL-1005', 'Coverage screen packets P-12 to P-16', 'L', 'Prototype approved; builds after the plan PR merges.'],
  ['BL-816', 'Newly hot SQL queries are not missed behind old ones', 'L', 'Root-cause gap G2 from the 29 Nov analysis.']
];
const could = [
  ['BL-1007', 'AI-readable mark screen', 'UI, prototype first'],
  ['BL-1008', 'Service state recorder (narrow go given 8 Dec)', 'Backend plus UI, prototype first (call D5)'],
  ['BL-1009', 'Fast paths: per-minute roll-ups', 'Backend plus UI'],
  ['BL-1010', 'Central pull finished (logs filed under the minion id)', 'Backend plus UI'],
  ['BL-995', 'Open charts from the Blackbox status pop-up', 'UI, prototype first'],
  ['BBCHK-3', 'Check connection UI on the first Blackbox screen', 'UI'],
  ['BL-1020', 'Shorter "More about this recorder" fold', 'UI']
];
const wont = [
  ['Desktop app (Tauri) program', 152, 'A separate program of its own (docs/desktop); not an rc.87 item (call D4).'],
  ['Auto-updater spec', 23, 'Build waits for your go (docs/auto-updater/SPEC.md).'],
  ['Marked deferred or needing a new collector or agent', 48 + 38, 'Never built without your go, by your standing rule.'],
  ['Unravis Lite (BL-616)', 1, 'Own program, conditions set 26 Nov.']
];
const liveRe = /awaiting live|not (yet )?verified on a real|awaiting the owner.s live|live check/i;
const live = rows.filter((r) => liveRe.test(r.text)).map((r) => r.id);
const sumH = (list) => list.reduce((n, r) => n + HOURS[r[2]], 0);
const mustH = sumH(must), shouldH = sumH(should.slice(0, 4));
const title = (id) => (byId.get(id)?.text ?? '').replace(/^\[[^\]]*\]\s*/, '').replace(/\s+/g, ' ').split(/\.\s/)[0].slice(0, 120);

const q = [
  ['D1', 'BL-1018 record every process: default off or on?', 'A. Off for everyone, a switch on "What to record" with its measured cost beside it (recommended).', 'B. On for Live hosts only. C. On everywhere.', 'Off keeps today\'s footprint on every server until a person chooses; the measured cost goes next to the switch.'],
  ['D2', 'When is rc.87 cut?', 'A. As soon as the Must set and the counter PR are merged; the chart set follows in rc.88 (recommended).', 'B. Wait for the chart set (BL-1002, BL-1003) and its full gates, cut later.', 'The chart gates need a long run and a careful look at every picture; waiting delays the four Must fixes and the counters.'],
  ['D3', 'BL-460 Mongo driver: bump it?', 'A. Take the fixed driver v1.17.7 only if a MongoDB 3.4 check passes; else take the Go point release alone (recommended).', 'B. Skip the driver, take only the Go point release. C. Defer BL-460.', 'The driver fixes a published vulnerability but may stop old MongoDB 3.4 servers from working.'],
  ['D4', 'Confirm the Desktop app program is out of rc.87?', 'A. Yes, 152 items stay out; plan it as its own release train (recommended).', 'B. Pick a few items (signing, CSP, refuse-admin gate) for rc.87.', 'They are a separate program with its own plan; picking pieces now splits the team\'s attention.'],
  ['D5', 'BL-1008 service state recorder: when?', 'A. rc.88, backend and prototype together (recommended).', 'B. rc.87 backend only, the screen later.', 'You gave a narrow go on 8 Dec; a backend-only half-feature needs a partial-group line and no screen shows it.']
];

// ---- phases (nachi's answer D2, 9 Dec 17:09 UTC: define phases, Must list first, no single giant release) -------------
const phases = [
  { n: 1, rc: 'rc.87', name: 'Must list first', goal: 'What you asked for that is ready, plus the four Must fixes. Cut as soon as these are merged.', items: [
    ['BL-1016', 'IIS site names beside the site id', 'merged'],
    ['BL-1017', 'CPU speed (backend, series answers, export)', 'in the gate'],
    ['BL-1019', 'All-disks read and write time (backend)', 'in the gate'],
    ['BL-1018', 'Record every process: a switch, OFF by default, plainly labelled with its measured cost', 'half built; toggle needs a prototype'],
    ['BL-996', 'Factory routing check cannot fail a cloud-pushed PR', 'Must, 1 h'],
    ['BL-827', 'Self-update survives a refused rename and says why', 'Must, 3 h'],
    ['BL-812', 'SQL sampler: load, never duration', 'Must, 3 h'],
    ['BL-460', 'Go point release; the Mongo driver only if old servers keep working', 'Must, 3 h']] },
  { n: 2, rc: 'rc.88', name: 'Chart set and Coverage', goal: 'The screens that need the long fidelity gates, and the Should fixes.', items: [
    ['BL-1002', 'IIS request log chart screen', 'built; full gates owed'],
    ['BL-1003', 'Waiting requests screen', 'built; full gates owed'],
    ['BL-1017/1019', 'Chart-picker names for CPU speed and all-disks time', 'web change, rides with the chart set'],
    ['BL-1005', 'Coverage window plan and screen (P-01b, P-12 to P-16)', 'plan built'],
    ['BL-1004', 'SQL deadlocks and plan changes (P-01, then P-02)', 'P-01 built'],
    ['BL-1012', 'Ranked answers (P-01)', 'built'],
    ['Should', 'BL-813, BL-828, BL-873, RV-SEC-1 (Opus security review), BL-816', '1 to 6 h each']] },
  { n: 3, rc: 'rc.89', name: 'New screens and recorders, prototype first', goal: 'Bigger features; each gets its prototype and your approval before it is built.', items: [
    ['BL-1008', 'Service state recorder', 'placed here on its value (see below)'],
    ['BL-1009', 'Fast paths: per-minute roll-ups', 'backend plus UI'],
    ['BL-1010', 'Central pull finished', 'backend plus UI'],
    ['BL-1007', 'AI-readable mark screen', 'UI'],
    ['BL-995', 'Open charts from the status pop-up', 'UI'],
    ['BBCHK-3, BL-1020', 'Check-connection UI; shorter recorder fold', 'UI'],
    ['BL-1027', 'Old-Mongo-server check at connect (new, from your answer D3)', 'S']] },
  { n: 4, rc: 'when ready', name: 'Not scheduled', goal: 'Waits for you.', items: [
    ['Desktop app program', '152 items', 'waits until the app is stable and feature-complete (your words)'],
    ['Auto-updater spec', '23 items', 'waits for your go'],
    ['Deferred or new collector or agent', '86 items', 'never built without your go']] }
];
const bl1008 = 'Placed in Phase 3 on its value. Value: it tells an investigator whether a service (IIS, SQL Server, Redis, Mongo, the recorder) was up or down when things went wrong, which no chart answers today. Cost: large (about 6 h or more), a new screen, and it needs a prototype and your approval first, so it cannot sit in a Must-first release. Its prototype can be made while Phase 2 builds.';
const answered = [
  ['RC87-RECORD-ALL', 'OFF by default', 'Whatever is shown must be very clearly labelled and easy to understand, without a wall of text: shown gradually (the rest is one click away). Applied to BL-1018: off by default, a short plain label, the cost on the second line, details behind "more".'],
  ['RC87-CUT-TIME', 'Custom: phases', 'Define phases for everything; the Must list first, the rest later; no single giant version. Applied: the four phases above, each its own rc.'],
  ['RC87-MONGO-DRIVER', 'Custom: keep old Mongo servers', 'Old Mongo servers must stay supported; if possible check or ask during installation. Applied: BL-460 takes the Go point release first and the driver bump only after an old-server check passes; new item BL-1027 detects the server version at connect and warns.'],
  ['RC87-DESKTOP-OUT', 'Custom: not now', 'The Desktop app comes when it is stable and has its functions completed. Applied: Phase 4, not scheduled.'],
  ['RC87-SERVICE-RECORDER', 'Custom: Claude decides on value', 'You asked me to place BL-1008 by its value. Applied: Phase 3 (reasoning above).']
];

// ---- numbers -------------------------------------------------------------------------------------------------------
const open = rows.length;
const count = (f) => rows.filter(f).length;
const stats = { open, deferred: count((r) => r.deferred), live: live.length, M: count((r) => r.moscow === 'M'), S: count((r) => r.moscow === 'S'), C: count((r) => r.moscow === 'C'), W: count((r) => r.moscow === 'W') };
const bySec = new Map();
for (const r of rows) bySec.set(r.sec, (bySec.get(r.sec) ?? 0) + 1);
const secs = [...bySec.entries()].sort((a, b) => b[1] - a[1]).slice(0, 12);

// ---- Markdown ------------------------------------------------------------------------------------------------------
const tbl = (head, list) => `| ${head.join(' | ')} |\n|${head.map(() => '---').join('|')}|\n` + list.map((r) => '| ' + r.map((c) => String(c).replace(/\|/g, '/')).join(' | ') + ' |').join('\n') + '\n';
const planMd = `# Release plan in phases, rc.87 first (generated; edit build-rc87-plan.mjs, not this file)

Asked by nachi on 9 Dec 2026 16:16 UTC: plan IIS site names and the Blackbox gaps (CPU throttling, record-every-process, machine-wide disk latency) plus anything from the backlog after triage, grooming and MoSCoW, and pick the must-haves.

**Method.** ${open} open backlog items (${stats.deferred} marked deferred) were groomed by a hub model (value, effort S/M/L = 1/3/6 builder-hours, risk, depends, UI, parity, MoSCoW) from each item's first 330 characters: \`rc87-groomed.json\`. That is a first pass. The lanes below are Claude's curation after reading the full text of every pick. I read all of the model's Must picks and the full text of every item in the lanes below; many "Must" items are already built and only wait for a live check on a real server, so they are not build work (lane 6).

**Budget.** One rc is one shift: about ${mustH + 12} builder-hours of new work (Must ${mustH} h, the half-built and built packets about 12 h), three builders at a time, each change through hub-delegate or delegate and the factory gates, ledger and independent hub review.

## Phases (your answer, 9 Dec 17:09 UTC: phases, the Must list first, no single giant release)
${phases.map((p) => `### Phase ${p.n}: ${p.rc}, ${p.name}\n${p.goal}\n\n${tbl(['Item', 'What', 'State'], p.items)}`).join('\n')}
${bl1008}

## Your answers to the five calls
${tbl(['Call', 'Answer', 'What it does to the plan'], answered)}
The wizard cut your notes at about 200 characters when copying (a bug in the answer block, fixed in a follow-up PR). The sentences above follow the cut text, so tell me if a note meant more.

## Lane detail (the grooming view behind the phases)

## 1. Fixed scope (your asks)
${tbl(['Item', 'What', 'State', 'Size', 'Still owed'], fixed)}
Already in develop, so rc.87 carries them with no more work:
${ride.map((r) => `- ${r[0]}: ${r[1]}`).join('\n')}

## 2. Built, shipping through the gate now
${tbl(['Item', 'What', 'State'], built)}
## 3. Must (new work, ${mustH} builder-hours)
${tbl(['Item', 'What', 'Size', 'Why Must'], must)}
## 4. Should (take in order if the Must set finishes early: first four ${shouldH} h)
${tbl(['Item', 'What', 'Size', 'Why'], should)}
## 5. Could (rc.88, prototype first where marked)
${tbl(['Item', 'What', 'Note'], could)}
## 6. Built, waiting for a live check (not build work)
${live.length} open items say "built, awaiting live check" or "not verified on a real server" (the umbrella is BL-992). They ride rc.87 as they are; the read-only live checks tick them. Ids: ${live.join(', ')}.

## 7. Won't in rc.87
${tbl(['What', 'Items', 'Why'], wont)}
## 8. Everything else
The model's first-pass split of all ${open} items: Must ${stats.M}, Should ${stats.S}, Could ${stats.C}, Won't ${stats.W}. Largest sections: ${secs.map((s) => `${s[0]} (${s[1]})`).join('; ')}. The explorer page lists every item with its grooming row.

## Rules this plan keeps
Deferred items are never built without your go. Every UI change gets a prototype first. Every new feature gets its CLI, MCP and Code Mode twin or a reason. Nothing is ticked until it works on real data. Implementation goes through delegate or hub-delegate; a hub review from a different lane comes before a merge.
`;
fs.writeFileSync(dir + 'RC87-PLAN.md', planMd);

// ---- Explorer ------------------------------------------------------------------------------------------------------
const card = (h, body, cls = '') => `<article class="card ${cls}"><h3>${md(h)}</h3><p>${md(body)}</p></article>`;
const lane = (cls, name, items) => `<div class="lane ${cls}"><h3>${esc(name)}</h3>${items.map((i) => `<div class="it"><b>${esc(i[0])}</b> ${md(i[1])}${i[2] ? `<span class="muted"> · ${md(i[2])}</span>` : ''}</div>`).join('')}</div>`;
const sz = (s) => `${s} (${HOURS[s]} h)`;
const tableRows = rows.map((r) => `<tr data-m="${r.moscow}" data-s="${esc(r.sec)}"><td>${esc(r.id)}</td><td>${esc(r.moscow)}</td><td>${esc(r.effort)}</td><td>${esc(r.value)}</td><td>${esc(r.risk)}</td><td>${esc(r.ui)}${esc(r.parity)}</td><td>${esc(r.rc)}</td><td>${esc(r.text.slice(0, 150))}</td></tr>`).join('');
const steps = [
  { t: 'The answer', h: `<h2>${phases.length} phases: rc.87 holds the Must list (${must.length} fixes, ${mustH} new builder-hours) plus your ready asks</h2>
    <div class="cards4">
      ${card(String(open), 'open backlog items groomed and sorted (' + stats.deferred + ' marked deferred)')}
      ${card(String(fixed.length + built.length), 'items already built or half built that ship in this rc through the gate')}
      ${card(String(must.length), 'new Must fixes, ' + mustH + ' builder-hours (S 1 h, M 3 h, L 6 h)')}
      ${card(String(live.length), 'items are built and only wait for a live check on a real server')}
    </div><p class="muted">Your five answers are applied (last step).</p>` },
  { t: 'Phases', h: `<h2>Four phases, each its own rc; the Must list first</h2><div class="cols">${phases.map((p) => lane(p.n === 1 ? 'must' : p.n === 2 ? 'should' : 'could', 'Phase ' + p.n + ' · ' + p.rc + ' · ' + p.name, p.items.map((i) => [i[0], i[1], i[2]]))).join('')}</div><p class="warn"><b>BL-1008:</b> ${esc(bl1008)}</p>` },
  { t: 'Your asks', h: `<h2>Fixed scope: what you asked for</h2><div class="cards3">${fixed.map((f) => card(f[0] + ' · ' + f[1], f[2] + '. Size ' + sz(f[3]) + '. Owed: ' + f[4])).join('')}</div>
    <p class="muted">Already merged, so they ride along: ${ride.map((r) => esc(r[0])).join(', ')}.</p>` },
  { t: 'Must', h: `<h2>Must: ${must.length} fixes, ${mustH} builder-hours</h2><div class="cards3">${must.map((m) => card(m[0] + ' · ' + m[1], m[3] + ' Size ' + sz(m[2]) + '.', 'must')).join('')}</div>
    <p class="warn"><b>Why so few?</b> The model called ${stats.M} items Must. Reading them showed most are already built and wait for a live check (see the step "Waiting on a live check"), or are big UI work that needs a prototype first. A Must here fixes wrong behaviour, a security or supply-chain gap, or a live incident, and is small enough to build and gate in one shift.</p>` },
  { t: 'Should and Could', h: `<h2>Should and Could</h2><div class="cols">${lane('should', 'Should (in this order if time allows)', should.map((s) => [s[0], s[1], 'size ' + sz(s[2]) + '. ' + s[3]]))}${lane('could', 'Could (rc.88, prototype first where UI)', could)}</div>` },
  { t: 'Waiting on a live check', h: `<h2>${live.length} items are built and wait for a real server</h2><p class="muted">Not build work: the read-only live checks (BL-992) tick them. They ride rc.87 unchanged.</p><p>${live.map((i) => `<code>${esc(i)}</code>`).join(' ')}</p>` },
  { t: "Won't in rc.87", h: `<h2>Won't in rc.87</h2><div class="cards4">${wont.map((w) => `<article class="card"><p class="big">${w[1]}</p><h3>${esc(w[0])}</h3><p class="muted">${md(w[2])}</p></article>`).join('')}</div>` },
  { t: 'All items', h: `<h2>All ${open} items with their grooming row</h2><p class="muted">First-pass model grooming. Value H/M/L, effort S/M/L/XL, risk, UI y/n then parity y/n. Click a letter to filter.</p>
    <p id="flt"><button data-f="">All</button> <button data-f="M">Must</button> <button data-f="S">Should</button> <button data-f="C">Could</button> <button data-f="W">Won't</button></p>
    <div class="tw"><table id="all"><thead><tr><th>Id</th><th>MoSCoW</th><th>Size</th><th>Value</th><th>Risk</th><th>UI/Par</th><th>rc</th><th>Item (first 150 chars)</th></tr></thead><tbody>${tableRows}</tbody></table></div>` },
  { t: 'Your answers', h: `<h2>Your five answers and what they changed</h2><div class="decs">${answered.map((x) => `<article class="dec"><b>${esc(x[0])}</b><p><b>${esc(x[1])}</b></p><p class="muted">${md(x[2])}</p></article>`).join('')}</div><p class="muted">The wizard cut your notes at about 200 characters when copying (fixed in a follow-up PR).</p>` }
];
const html = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Release phases: MoSCoW explorer</title>
<style>
:root{--bg:#f6f4ef;--ink:#1d2330;--mut:#5b6474;--card:#fff;--line:#e0dccf;--a:#1f5eff;--b:#9aa7c7;--warn:#fff4d6;--must:#c2410c;--should:#1f5eff;--could:#4b7f52;--wont:#6b7280}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--ink);font:16px/1.5 system-ui,Segoe UI,sans-serif}
header{position:sticky;top:0;background:var(--bg);border-bottom:1px solid var(--line);padding:10px 20px;z-index:2}
header .row{display:flex;align-items:center;gap:12px}header h1{font-size:15px;margin:0;flex:1}
.prog{height:6px;background:var(--line);border-radius:3px;margin-top:8px}.prog i{display:block;height:100%;background:var(--a);border-radius:3px;transition:width .2s}
main{max-width:1100px;margin:0 auto;padding:20px}section{display:none}section.on{display:block}
h2{font-size:26px;margin:.2em 0 .6em}.muted{color:var(--mut);font-size:14px}.big{font-size:34px;font-weight:700;margin:0}
.card,.dec{background:var(--card);border:1px solid var(--line);border-radius:10px;padding:14px}.card h3{margin:0 0 4px;font-size:15px}.card.must{border-left:5px solid var(--must)}
.cards4{display:grid;grid-template-columns:repeat(auto-fit,minmax(200px,1fr));gap:12px}.cards3{display:grid;grid-template-columns:repeat(auto-fit,minmax(280px,1fr));gap:12px}
.cols{display:grid;grid-template-columns:repeat(auto-fit,minmax(340px,1fr));gap:14px}.lane{background:var(--card);border:1px solid var(--line);border-radius:10px;padding:12px 14px}.lane h3{margin:0 0 8px;font-size:15px}.lane.should{border-top:5px solid var(--should)}.lane.could{border-top:5px solid var(--could)}.it{padding:6px 0;border-top:1px solid var(--line)}
.decs{display:grid;grid-template-columns:repeat(auto-fill,minmax(330px,1fr));gap:10px}.dec p{margin:.3em 0}
.warn{background:var(--warn);border:1px solid #e8d49a;border-radius:8px;padding:10px 14px}
code{background:#eee9dc;padding:0 4px;border-radius:3px}
.tw{max-height:60vh;overflow:auto;background:var(--card);border:1px solid var(--line);border-radius:8px}table{border-collapse:collapse;font-size:13px;width:100%}th,td{padding:4px 8px;border-bottom:1px solid var(--line);text-align:left;vertical-align:top}th{position:sticky;top:0;background:#eee9dc}
nav{position:sticky;bottom:0;background:var(--bg);border-top:1px solid var(--line);padding:10px 20px;display:flex;gap:10px;justify-content:space-between;align-items:center}
button{font:inherit;padding:8px 18px;border:1.5px solid var(--a);color:var(--a);background:transparent;border-radius:8px;cursor:pointer}button:disabled{opacity:.35;cursor:default}button:focus-visible{outline:3px solid #7aa2ff}
.dots{display:flex;gap:6px;flex-wrap:wrap;justify-content:center}.dots a{width:10px;height:10px;border-radius:50%;background:var(--line);cursor:pointer}.dots a.on{background:var(--a)}
@media(max-width:600px){h2{font-size:21px}}
@media(prefers-reduced-motion:reduce){.prog i{transition:none}}
</style></head><body>
<header><div class="row"><h1>Release phases (rc.87 first): MoSCoW explorer</h1><span id="lbl" class="muted"></span></div><div class="prog"><i id="pg"></i></div></header>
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
document.querySelectorAll('#flt button').forEach(b=>b.onclick=()=>{const f=b.dataset.f;document.querySelectorAll('#all tbody tr').forEach(r=>{r.style.display=!f||r.dataset.m===f?'':'none'})});
addEventListener('keydown',e=>{if(e.target.closest('.tw,button,table'))return;if(e.key==='ArrowRight')go(i+1);if(e.key==='ArrowLeft')go(i-1);});
go(+(location.hash.slice(1)||0));
</script></body></html>`;
fs.writeFileSync(dir + 'rc87-explorer.html', html);
fs.writeFileSync(dir + 'rc87-decisions.json', JSON.stringify(q, null, 1));
console.log('RC87-PLAN.md', planMd.length, 'explorer', html.length, 'steps', steps.length, 'must hours', mustH, 'live', live.length);
