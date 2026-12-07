(() => {
const S = window.__SNAPSHOT__;
const $ = (id) => document.getElementById(id);
const esc = (s) => String(s ?? '').replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
const NOW = Date.parse(S.capturedAt);

const STAGE_NAME = { discover: 'Discover', prototype: 'Prototype', clarify: 'Clarify', spec: 'Spec', plan: 'Plan', implement: 'Implement', review: 'Review', merge: 'Merge' };
const STAGE_HELP = {
  discover: 'Write down the goal.', prototype: 'Draw it first and check it with a first-time reader.', clarify: 'Get your answers to open questions.',
  spec: 'Say exactly what it must do.', plan: 'Split the build into small packets.', implement: 'Build it and run the checks.',
  review: 'Code review before merging.', merge: 'The merge and the full CI run.',
};
const GATE_LABEL = {
  'goal-recorded': 'goal written', 'goldfish-review': 'first-time-user review', 'fidelity-gate': 'matches the prototype', 'owner-approved': 'your approval',
  'decisions-recorded': 'your answers recorded', 'spec-complete': 'spec done', 'plan-complete': 'plan done', 'packets-verified': 'build steps verified',
  prepush: 'tests before push', 'merge-sentinel': 'code review', 'ci-green': 'CI green',
};
const TOOL_CAN = new Set(['prepush', 'packets-verified', 'fidelity-gate', 'ci-green']);
const WATCHDOG_WORDS = { 'dead-record': 'Old session files, ignored', 'intentional-idle': 'Waiting on purpose', 'healthy-long-run': 'Long run, looks fine', 'task-info': 'Scheduled tasks seen' };
const FACTORY = 'node tools/factory/factory.mjs';
const SYNC = 'node tools/factory/sync.mjs';

const I = {
  ok: '<circle cx="12" cy="12" r="9"/><path d="M8 12.5l3 3 5-6"/>',
  need: '<path d="M6 21V4"/><path d="M6 4h12l-3 4.5L18 13H6"/>',
  fail: '<path d="M12 3.5L22 20H2z"/><path d="M12 10v4.5"/><path d="M12 17.4v.2"/>',
  run: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3.5 2"/>',
  idle: '<circle cx="12" cy="12" r="9" stroke-dasharray="3 3"/>',
  pause: '<circle cx="12" cy="12" r="9"/><path d="M10 8.5v7M14 8.5v7"/>',
  hand: '<path d="M7 12V6.5a1.5 1.5 0 013 0V11m0-5.5V4.5a1.5 1.5 0 013 0V11m0-4a1.5 1.5 0 013 0v7a6 6 0 01-6 6h-1a6 6 0 01-5-2.7L4 14.5a1.5 1.5 0 012.4-1.8L7 13.5"/>',
  chev: '<path d="M9 6l6 6-6 6"/>',
  play: '<path d="M8 5.5v13l10-6.5z"/>',
  chat: '<path d="M4 5.5h16v10H12l-4.5 4v-4H4z"/>',
  close: '<path d="M6 6l12 12M18 6L6 18"/>',
  link: '<path d="M7 17L17 7M9 7h8v8"/>',
};
const icon = (k, cls = '', size = 20, color = 'currentColor') =>
  `<svg class="${cls}" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="${color}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${I[k]}</svg>`;

const mins = (sec) => (sec == null ? '–' : sec < 90 ? `${Math.round(sec)} s` : `${Math.round(sec / 60)} min`);
const ago = (iso) => {
  const d = (NOW - Date.parse(iso)) / 1000;
  if (!isFinite(d)) return '';
  if (d < 3600) return `${Math.max(1, Math.round(d / 60))} min ago`;
  if (d < 86400) return `${Math.round(d / 3600)} h ago`;
  return `${Math.round(d / 86400)} d ago`;
};
const dayTime = (iso) => new Date(iso).toLocaleString('en-GB', { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit', hour12: false }).replace(',', '');
const day = (iso) => new Date(iso).toLocaleDateString([], { day: 'numeric', month: 'short' });
const latest = (it, name) => it.gates.filter((g) => g.name === name).sort((a, b) => (a.at < b.at ? 1 : -1))[0] ?? null;
const who = (g) => (/recorded by tools\//.test(g.note) ? 'by a tool' : /backfill/.test(g.note) ? 'written afterwards from notes' : 'by hand');
const cut = (s, n) => (s.length > n ? s.slice(0, n - 1).trimEnd() + '…' : s);
const short = (t, n = 7) => { const w = t.split(/\s+/); return w.length > n ? w.slice(0, n).join(' ').replace(/[,:;.-]+$/, '') + '…' : t; };
const code = (t) => `<code>${esc(t)}</code>`;
const cmd = (t) => `<span class="cmd"><code>${esc(t)}</code><button type="button" class="copy" data-copy="${esc(t)}" aria-label="Copy this command">Copy</button></span>`;
const prUrl = (n) => `https://github.com/${S.repo}/pull/${n}`;
const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;

// ---------- usage guard (real numbers) ----------
const u = S.factoryStatus?.usage;
const usageHigh = !!u && (u.fiveHourPct >= 95 || u.sevenDayPct >= 95);
$('asof').textContent = dayTime(S.capturedAt);
$('asof').title = 'Time of the snapshot. This page is a frozen copy of real factory data. Buttons show what would happen; nothing is sent or run.';
$('usage').innerHTML = u ? `Usage: 5 h <b class="${u.fiveHourPct >= 90 ? 'usage-hot' : ''}">${u.fiveHourPct}%</b>, week <b class="${u.sevenDayPct >= 90 ? 'usage-hot' : ''}">${u.sevenDayPct}%</b>` : '';
$('usage').title = 'How much of your Claude plan limit is used: the last 5 hours and the last 7 days. At 95% or more, new Claude requests wait for the reset.';
$('free-ask-ic').innerHTML = icon('chat', '', 16);

// ---------- help ----------
const dotSvg = (k, size = 12) => {
  const c = size / 2;
  if (k === 'passed') return `<svg width="${size}" height="${size}" viewBox="0 0 ${size} ${size}" aria-hidden="true"><circle cx="${c}" cy="${c}" r="${c - 1}" fill="var(--green)"/></svg>`;
  if (k === 'active') return `<svg width="${size + 2}" height="${size + 2}" viewBox="0 0 ${size + 2} ${size + 2}" aria-hidden="true"><circle cx="${c + 1}" cy="${c + 1}" r="${c}" fill="none" stroke="var(--blue)" stroke-width="2"/><circle cx="${c + 1}" cy="${c + 1}" r="${c - 3}" fill="var(--blue)"/></svg>`;
  if (k === 'skipped') return `<svg width="${size}" height="${size}" viewBox="0 0 ${size} ${size}" aria-hidden="true"><path d="M2 ${c}h${size - 4}" stroke="var(--muted)" stroke-width="2" stroke-linecap="round"/></svg>`;
  return `<svg width="${size}" height="${size}" viewBox="0 0 ${size} ${size}" aria-hidden="true"><circle cx="${c}" cy="${c}" r="${c - 1.25}" fill="none" stroke="var(--muted)" stroke-width="1.5"/></svg>`;
};
const dotKind = (st) => (st === 'passed' ? 'passed' : st === 'active' ? 'active' : st === 'skipped' || st === 'not-needed' ? 'skipped' : 'pending');
const STATUS = {
  waiting: { word: 'Waiting for usage', ic: 'pause', col: 'var(--amber)', help: 'Your Claude limit is nearly used up. It starts by itself after the reset.' },
  queued: { word: 'Queued', ic: 'idle', col: 'var(--muted)', help: 'Saved and waiting for a free Claude session on this PC.' },
  working: { word: 'Working', ic: 'run', col: 'var(--blue)', help: 'Claude is on it now.' },
  needs: { word: 'Needs you', ic: 'need', col: 'var(--amber)', help: 'Claude stopped and asks you something.' },
  done: { word: 'Done', ic: 'ok', col: 'var(--green)', help: 'Claude finished. Check what it did.' },
  failed: { word: 'Failed', ic: 'fail', col: 'var(--red)', help: 'It stopped with an error.' },
};
$('legend-who').innerHTML = `<li><b>Needs you</b><span>Only you can do these.</span></li><li><b>Claude can do now</b><span>One click. <em>Run</em> is a safe tool command. <em>Ask Claude</em> hands over work that needs judgment.</span></li><li><b>Running now</b><span>Everything in progress, including your Claude requests.</span></li>`;
$('legend-flow').innerHTML = ['You click Ask Claude and read what Claude will be told.', 'A request file is saved on this PC. Nothing goes to the cloud.', 'A Claude session on this PC (Sonnet) picks it up, works, and writes its result back. This page shows the state.', 'Same from the terminal: node tools/factory/board.mjs ask "..."']
  .map((t) => `<li><span>${esc(t)}</span></li>`).join('');
$('legend-states').innerHTML = Object.values(STATUS).map((s) => `<li>${icon(s.ic, '', 14, s.col)}<b>${s.word}</b><span>${esc(s.help)}</span></li>`).join('');
$('legend-stages').innerHTML = S.stageOrder.map((s) => `<li><b>${STAGE_NAME[s]}</b><span>${esc(STAGE_HELP[s])}</span></li>`).join('');
$('legend-dots').innerHTML = [['passed', 'Done'], ['active', 'Where it is now'], ['pending', 'Not reached yet'], ['skipped', 'Skipped or not needed']]
  .map(([k, t]) => `<li>${dotSvg(k, 14)}<span>${t}</span></li>`).join('')
  + '<li><span>Speed bars: the solid line is your limit, the dotted line is the slowest 1 in 10 runs. Amber means the slowest runs go over the limit.</span></li>';

// ---------- classify items ----------
const items = S.items.map((it) => {
  const pr = it.links?.pr ? S.prState[it.links.pr] : null;
  let g;
  if (it.blockers.length || (it.stage === 'prototype' && it.unmet.includes('owner-approved'))) g = 'wait';
  else if (pr?.state === 'MERGED' || it.unmet.length === 0) g = 'done';
  else if (['prepush', 'packets-verified'].some((n) => latest(it, n)?.result === 'fail')) g = 'fail';
  else g = 'work';
  return { ...it, pr, g };
});
const G = { wait: [], fail: [], done: [], work: [] };
items.forEach((i) => G[i.g].push(i));
Object.values(G).forEach((l) => l.sort((a, b) => (a.stageUpdatedAt < b.stageUpdatedAt ? -1 : 1)));
const merged = items.filter((i) => i.pr?.state === 'MERGED');
const movable = items.filter((i) => i.unmet.length === 0 && i.pr?.state !== 'MERGED');

// ---------- action registry: every button is one real action ----------
const ACT = {};
let aid = 0;
const reg = (a) => { const id = `a${aid++}`; ACT[id] = { id, ...a }; return id; };
const TAIL = 'Work on this PC with Sonnet. Do not use Opus or the cloud. Show me every command you ran and what it printed. Stop and ask me before anything you cannot undo.';
const itemLine = (it) => `Work item ${it.item} (${it.title}) is at the ${STAGE_NAME[it.stage]} stage${it.unmet.length ? ', missing: ' + it.unmet.map(gateText).join(', ') : ''}.`;
function gateText(g) { return GATE_LABEL[g] ?? g; }
const runBtn = (id, label, cls = '') => `<button type="button" class="btn ${cls}" data-act="${id}" aria-label="Run: ${esc(ACT[id].title)}">${icon('play', '', 13)}${label}</button>`;
const askBtn = (id, label = 'Ask Claude', cls = '') => `<button type="button" class="btn ask ${cls}" data-act="${id}" aria-label="Ask Claude: ${esc(ACT[id].title)}">${icon('chat', '', 14)}${label}</button>`;
const helpBtn = (id) => `<button type="button" class="btn" data-act="${id}" title="This one is yours to do. Claude can only help." aria-label="Ask Claude for help: ${esc(ACT[id].title)}">${icon('chat', '', 14)}Get help</button>`;
const actBtn = (id, cls = '') => (ACT[id].kind === 'run' ? runBtn(id, 'Run', cls) : askBtn(id, 'Ask Claude', cls));

const itemAct = {
  advance: (it) => reg({ kind: 'run', title: `Move ${short(it.title, 5)} on`, why: 'All its checks passed. This moves it to the next stage.', cmds: [`${FACTORY} advance ${it.item}`] }),
  ci: (it) => reg({ kind: 'run', title: `Record the merge of ${short(it.title, 4)}`, why: `Its PR ${it.links.pr} is merged. This asks GitHub for the CI result and records it.`, cmds: [`${SYNC} ${it.item} --ci`] }),
  missing: (it) => reg({ kind: 'run', title: `Show what ${short(it.title, 4)} is missing`, why: 'Read only. It prints the checks that are still open. Nothing changes.', cmds: [`${FACTORY} next ${it.item}`] }),
  finish: (it) => reg({ kind: 'ask', title: `Finish the open checks of ${short(it.title, 4)}`, why: 'Claude runs the open checks that a tool can run and tells you which ones need you.', prompt: `${itemLine(it)} Run every check a tool can record (${SYNC} ${it.item} --prepush --completeness). Then list what only I can do. ${TAIL}` }),
  why: (it) => { const g = latest(it, 'prepush'); return reg({ kind: 'ask', title: `Find why ${short(it.title, 4)} failed`, why: 'The factory kept only the commit, not the reason. Claude runs the check again and reads the first failure.', prompt: `${itemLine(it)} Its pre-push check failed${g?.rev ? ' at commit ' + g.rev.slice(0, 7) : ''}${it.links?.branch ? ' on branch ' + it.links.branch : ''}. Run tools/ci/prepush.sh there, find the first failure, and tell me the cause and the smallest fix. Do not change code until I say so. ${TAIL}` }); },
  live: (it) => reg({ kind: 'ask', title: `Prepare the live test for ${short(it.title, 4)}`, why: 'Claude reads the notes and writes the steps for your live test. It does not run the test for you.', prompt: `${itemLine(it)} It is blocked: ${it.blockers.map((b) => b.text).join('; ')}. Read .forge/${it.item}/ and write the exact steps for my live test, with what I should see at each step. Do not unblock the item; I will do that after I run it. ${TAIL}` }),
  approve: (it) => reg({ kind: 'ask', title: `Check what blocks approval of ${short(it.title, 4)}`, why: 'Claude lists what is still open before you can approve this prototype.', prompt: `${itemLine(it)} Read .forge/${it.item}/ and tell me in plain words what is still open before I can approve the prototype, and what I should look at. ${TAIL}` }),
};

const REQ = [];
let reqSeq = 0;
// lane 1: needs you (real)
const youRows = [];
for (const it of G.wait.filter((i) => i.blockers.length)) {
  const b = it.blockers[0];
  const t = b.text.replace(/\b[A-Z]{2,}-\d+\b/, '').replace(/\s+/g, ' ').trim().replace(/^owner live run/i, 'Your live test');
  youRows.push({ title: it.title, sub: t.replace(/ pending$/, '').replace(/^Your /, '').replace(/^./, (x) => x.toUpperCase()), act: itemAct.live(it) });
}
for (const it of G.wait.filter((i) => !i.blockers.length)) youRows.push({ title: `Approve: ${short(it.title, 3)}`, sub: '', act: itemAct.approve(it) });

// lane 2: Claude can do now (real, counts from the data)
const claudeRows = [];
if (movable.length) claudeRows.push({ title: `Advance ${plural(movable.length, 'finished item', 'finished items')}`, sub: '', list: movable.map((i) => i.title),
  act: reg({ kind: 'run', title: `Advance ${plural(movable.length, 'finished item', 'finished items')}`, why: 'All their checks passed. Each one moves to its next stage.', cmds: movable.map((i) => `${FACTORY} advance ${i.item}`), list: movable.map((i) => i.title) }) });
if (merged.length) claudeRows.push({ title: `Record CI for ${plural(merged.length, 'merged PR', 'merged PRs')}`, sub: '', list: merged.map((i) => `${i.title} (PR ${i.links.pr})`),
  act: reg({ kind: 'run', title: `Record CI for ${plural(merged.length, 'merged PR', 'merged PRs')}`, why: 'Each PR is merged. This asks GitHub for its CI result and records it.', cmds: merged.map((i) => `${SYNC} ${i.item} --ci`), list: merged.map((i) => `${i.title} (PR ${i.links.pr})`) }) });
const unrev = S.ledger.byOutcome.unreviewed ?? 0;
if (unrev) claudeRows.push({ title: `Accept ${plural(unrev, 'hub job', 'hub jobs')}`, sub: '',
  act: reg({ kind: 'ask', title: `Accept ${plural(unrev, 'hub job', 'hub jobs')}`, why: 'Claude reads each helper patch and accepts the good ones. It tells you about the ones it would not accept.', prompt: `The factory ledger shows ${unrev} hub jobs not yet accepted (${S.ledger.byOutcome.accepted ?? 0} accepted, ${(S.ledger.byOutcome.reworked ?? 0) + (S.ledger.byOutcome.abandoned ?? 0)} redone or dropped). Go through them: read each patch, then run node tools/factory/ledger-hub.mjs <job> --outcome accepted for the good ones. List the ones you would not accept and why. ${TAIL}` }) });
if (G.fail.length) claudeRows.push({ title: `Find why ${plural(G.fail.length, 'check', 'checks')} failed`, sub: '', list: G.fail.map((i) => i.title),
  act: reg({ kind: 'ask', title: `Find why ${plural(G.fail.length, 'check', 'checks')} failed`, why: 'Claude runs each failed check again and reads the first failure.', list: G.fail.map((i) => i.title), prompt: `These work items have a failed pre-push check:\n${G.fail.map((i) => `- ${i.item} (${i.title})${i.links?.branch ? ', branch ' + i.links.branch : ''}${latest(i, 'prepush')?.rev ? ', commit ' + latest(i, 'prepush').rev.slice(0, 7) : ''}`).join('\n')}\nFor each one run tools/ci/prepush.sh on its branch, find the first failure, and tell me the cause and the smallest fix. Do not change code until I say so. ${TAIL}` }) });
const lim = S.gateTimes.limits;
const prM = S.gateTimes.measured['Fast gate|pull_request'];
if (prM.p90 > lim.fastGateSeconds) claudeRows.push({ title: 'Find why PR check is slow', sub: '',
  act: reg({ kind: 'ask', title: 'Find why the PR check is slow', why: 'Claude looks at the last runs, finds the slow steps and proposes the smallest fix.', prompt: `The pull request check ("Fast gate", on pull_request) has a typical time of ${mins(prM.median)} but the slowest 1 in 10 of the last ${prM.n} runs takes ${mins(prM.p90)}. The limit is ${mins(lim.fastGateSeconds)}. Use gh run view on the slowest runs, find which steps cost the time, and propose the smallest change that brings the slowest runs under the limit. Do not change anything until I say so. ${TAIL}` }) });

// ---------- verdict ----------
const dogFresh = S.watchdogLastRun && NOW - Date.parse(S.watchdogLastRun.at) < 30 * 60 * 1000 && !(S.escalation?.open?.length);
const nYou = youRows.length, nFail = G.fail.length;
const bits = [];
if (nYou) bits.push(`${nYou} needs you`);
if (nFail) bits.push(`${nFail} items failing`);
$('verdict').innerHTML = `${icon(nYou ? 'need' : nFail ? 'fail' : 'ok', 'big', 52, nYou ? 'var(--amber)' : nFail ? 'var(--red)' : 'var(--green)')}
  <h1>${dogFresh ? 'Factory running.' : 'Check the watchdog.'} ${bits.length ? bits.join(', ') + '.' : 'Nothing needs you.'}</h1>
  `;

// ---------- lanes ----------
const laneHead = (key, ik, col, name, n, sub) => { $(`lh-${key}`).innerHTML = `<h2 id="l-${key}" title="${esc(sub)}">${icon(ik, '', 20, col)}<span>${name}</span>${n === '' ? '' : `<span class="n">${n}</span>`}</h2>`; };
function renderYou() {
  const asks = REQ.filter((r) => r.status === 'needs').map((r) => ({ title: `Claude asks: ${short(r.title, 4)}`, sub: 'Request from you', req: r.id }));
  const rows = [...asks, ...youRows];
  laneHead('you', 'need', 'var(--amber)', 'Needs you', rows.length, 'Only you can do these.');
  $('lb-you').innerHTML = rows.length ? rows.map((r) => `<div class="lrow attn"><div class="lt"><b>${esc(r.title)}</b>${r.sub ? `<span>${esc(r.sub)}</span>` : ''}</div>${r.req ? `<button type="button" class="btn ask" data-req="${r.req}">Answer</button>` : helpBtn(r.act)}</div>`).join('') : '<p class="empty">Nothing is waiting on you.</p>';
}
laneHead('claude', 'chat', 'var(--blue)', 'Claude can do now', claudeRows.length, 'One click each.');
function renderClaude() { $('lb-claude').innerHTML = claudeRows.map((r) => { const q = REQ.find((x) => x.act === r.act); const st = q && STATUS[q.status]; return `<div class="lrow"><div class="lt"><b>${esc(r.title)}</b>${r.sub ? `<span>${esc(r.sub)}</span>` : ''}</div>${q ? `<button type="button" class="btn" data-req="${q.id}" aria-label="${st.word}: ${esc(r.title)}">${icon(st.ic, '', 14, st.col)}${st.word}</button>` : actBtn(r.act)}</div>`; }).join(''); }

// requests (state kept in memory only)
function renderNow() {
  renderYou(); renderClaude();
  const runs = S.runsNow.filter((r) => r.status === 'in_progress');
  const queuedRuns = S.runsNow.length - runs.length;
  const hubsBusy = Object.values(S.hubs).reduce((a, h) => a + (h.reachable ? h.runningNow.length : 0), 0);
  const w = S.watchdogLastRun;
  const reqRows = REQ.length ? REQ.map((r) => { const st = STATUS[r.status]; return `<button type="button" class="lrow req" data-req="${r.id}">${icon(st.ic, '', 18, st.col)}<span class="lt"><b>${esc(short(r.title, 7))}</b><span>${st.word}, just now</span></span><span class="go">${icon('chev', '', 14)}</span></button>`; }).join('') : '<p class="empty">None yet.</p>';
  $('lb-now').innerHTML = `<h3>Your requests</h3>${reqRows}
    <div class="li"><span>GitHub checks</span><span class="r">${runs.length} running</span></div>
    <div class="li"><span>Hub jobs</span><span class="r">${hubsBusy} running</span></div>
    <div class="li"><span>Watchdog</span><span class="r">${w ? (S.escalation?.open?.length ? S.escalation.open.length + ' problems' : 'ok') : 'no data'}</span></div>`;
}
laneHead('now', 'run', 'var(--blue)', 'Running now', '', 'Claude, GitHub and helpers.');
renderNow();

// ---------- drawer ----------
const drawer = $('drawer');
let drawerFor = null, lastFocus = null;
const dClose = `<button type="button" class="x" data-close aria-label="Close this panel">${icon('close', '', 18)}</button>`;
const guardLine = () => (u ? (usageHigh ? `<p class="guard warn">${icon('pause', '', 16, 'var(--amber)')}<span>Claude usage is ${u.fiveHourPct}% (5 h) and ${u.sevenDayPct}% (week). This request would wait for the reset, then start by itself.</span></p>`
  : `<p class="guard">${icon('ok', '', 16, 'var(--green)')}<span>Claude usage is ${u.fiveHourPct}% (5 h) and ${u.sevenDayPct}% (week). This request would start at once.</span></p>`) : '');
const openDrawer = (html, focusSel) => { $('help').open = false; if (drawer.hidden) lastFocus = document.activeElement; drawer.hidden = false; drawer.innerHTML = html; (drawer.querySelector(focusSel || '#dr-title') || drawer).focus(); };
function closeDrawer() { drawer.hidden = true; drawer.innerHTML = ''; drawerFor = null; if (lastFocus && document.contains(lastFocus)) lastFocus.focus(); }

function viewAction(id) {
  const a = ACT[id]; drawerFor = id;
  const isRun = a.kind === 'run';
  const list = a.list ? `<details class="dl"><summary>${plural(a.list.length, 'item', 'items')} included</summary><ul>${a.list.map((t) => `<li>${esc(t)}</li>`).join('')}</ul></details>` : '';
  openDrawer(`<div class="dh"><h2 id="dr-title" tabindex="-1">${esc(a.title)}</h2>${dClose}</div>
    <p class="kind ${isRun ? 'run' : 'ask'}">${isRun ? icon('play', '', 14) + 'Run: a tool command, safe to run at once' : icon('chat', '', 14) + 'Ask Claude: handed to a Claude session on this PC'}</p>
    <p>${esc(a.why)}</p>${list}
    ${isRun ? `<h3>Commands</h3><div class="cmds">${a.cmds.map((c) => cmd(c)).join('')}</div><p class="small">Every run is logged under Running now.</p>`
      : `<h3>What Claude will be told</h3><label class="vh" for="dr-prompt">Request text for Claude</label><textarea id="dr-prompt" rows="9">${esc(a.prompt)}</textarea><p class="small">You can edit this before sending.</p>${guardLine()}`}
    <div class="foot">
      ${isRun ? `<button type="button" class="btn go-run" data-send>${icon('play', '', 13)}Run now</button>` : `<button type="button" class="btn ask" data-send>${icon('chat', '', 14)}${usageHigh ? 'Queue for the reset' : 'Send to Claude'}</button><button type="button" class="btn" data-copyprompt>Copy prompt</button>`}
      <button type="button" class="btn quiet" data-close>Cancel</button>
    </div>
    <p class="proto">Prototype: nothing is sent or run.</p>`);
}

function viewFree() {
  drawerFor = 'free';
  const opts = ['<option value="">The whole factory</option>', ...items.map((i) => `<option value="${esc(i.item)}">${esc(short(i.title, 8))}</option>`)].join('');
  openDrawer(`<div class="dh"><h2 id="dr-title" tabindex="-1">Ask Claude</h2>${dClose}</div>
    <p class="kind ask">${icon('chat', '', 14)}Will be handed to a Claude session on this PC</p>
    <label for="fa-about">About</label><select id="fa-about">${opts}</select>
    <p class="small">Claude can read the factory state, run the safe checks and report back. It changes nothing unless you say so.</p>
    <label for="fa-text">What should Claude do?</label><textarea id="fa-text" rows="6" placeholder="For example: why is the slowest pull request check so slow?"></textarea>
    <p class="small">Claude also gets the snapshot from ${esc(dayTime(S.capturedAt))} and the item you pick.</p>${guardLine()}
    <div class="foot"><button type="button" class="btn ask" data-sendfree>${icon('chat', '', 14)}${usageHigh ? 'Queue for the reset' : 'Send to Claude'}</button><button type="button" class="btn quiet" data-close>Cancel</button></div>
    <p class="proto">Prototype: nothing is sent or run.</p>`, '#fa-text');
}

const PREVIEW_ORDER = { ask: ['waiting', 'queued', 'working', 'needs', 'done', 'failed'], run: ['working', 'done', 'failed'] };
const OUTCOME = {
  waiting: () => `<p>${u ? `Usage is ${u.sevenDayPct}% for the week.` : ''} The request starts by itself when your Claude limit resets. The factory does not record that time yet, so the real build must read it from the usage data. You do not need to do anything.</p>`,
  queued: () => '<p>The request file is saved. The next free Claude session on this PC picks it up.</p>',
  working: (r) => `<p>${r.kind === 'run' ? 'The commands are running one after another.' : 'Claude is working on it. You can close this panel.'} Output shows below as it arrives.</p><div class="out"><p>Live output appears here.</p></div>`,
  needs: () => '<p>Claude stopped and asks you something. Its question appears here with answer buttons.</p><div class="out"><p>Claude\'s question appears here.</p><div class="foot"><button type="button" class="btn" disabled>Answer 1</button><button type="button" class="btn" disabled>Answer 2</button></div><label for="dr-reply">Or reply in your own words</label><textarea id="dr-reply" rows="2"></textarea><button type="button" class="btn ask" disabled>Send reply</button></div>',
  done: (r) => `<p>${r.kind === 'run' ? 'The commands finished.' : 'Claude finished.'} What it did shows below. Nothing is final until you have looked.</p><div class="out"><p><b>What it did</b></p><p>Claude's own summary appears here.</p><p><b>Commands run and what they printed</b></p><p>The real output appears here.</p></div><div class="foot"><button type="button" class="btn" data-follow>Ask a follow-up</button></div>`,
  failed: (r) => `<p>${r.kind === 'run' ? 'A command stopped with an error.' : 'Claude stopped with an error.'} The error shows below.</p><div class="out"><p>The error and the last lines of output appear here.</p></div><div class="foot"><button type="button" class="btn" data-retry>Try again</button><button type="button" class="btn ask" data-whyfail>${icon('chat', '', 14)}Ask Claude why</button></div>`,
};

function viewReq(id) {
  const r = REQ.find((x) => x.id === id); drawerFor = id;
  const st = STATUS[r.status];
  const steps = r.kind === 'run' ? ['Working', 'Done'] : ['Queued', 'Working', 'Done'];
  const cur = r.status === 'waiting' || r.status === 'queued' ? 'Queued' : r.status === 'done' ? 'Done' : 'Working';
  const ci = steps.indexOf(cur);
  const sw = PREVIEW_ORDER[r.kind].map((k) => `<button type="button" class="seg-b" data-pv="${k}" aria-pressed="${r.status === k}">${STATUS[k].word}</button>`).join('');
  openDrawer(`<div class="dh"><h2 id="dr-title" tabindex="-1">${esc(r.title)}</h2>${dClose}</div>
    <p class="status">${icon(st.ic, '', 22, st.col)}<b>${st.word}</b></p>
    <ol class="steps" aria-label="Progress">${steps.map((s, i) => `<li class="${i < ci ? 'past' : i === ci ? 'now' : ''}">${s}</li>`).join('')}</ol>
    ${OUTCOME[r.status](r)}
    <p class="small">Prototype only. The real build saves this request file: <code>%LOCALAPPDATA%\\Unravis\\factory\\requests\\${esc(r.file)}</code></p>
    <div class="foot">${['waiting', 'queued', 'working'].includes(r.status) ? '<button type="button" class="btn" data-cancel>Cancel this request</button>' : ''}<button type="button" class="btn quiet" data-close>Close</button></div>
    <div class="pv"><p>Preview only: see this request as</p><div class="seg" role="group" aria-label="Preview this request in another state">${sw}</div></div>`);
}

function send(act, titleOverride, promptOverride) {
  const a = act ? ACT[act] : null;
  const kind = a ? a.kind : 'ask';
  const id = `r${++reqSeq}`;
  const stamp = new Date(NOW).toISOString().slice(0, 10);
  const r = { act, id, kind, title: titleOverride ?? a.title, prompt: promptOverride ?? a?.prompt, status: kind === 'run' ? 'working' : usageHigh ? 'waiting' : 'queued', file: `req-${stamp}-${String(reqSeq).padStart(3, '0')}.json` };
  REQ.unshift(r); renderNow(); viewReq(id);
}

document.addEventListener('click', (e) => {
  const t = e.target;
  const cp = t.closest('.copy');
  if (cp) { navigator.clipboard?.writeText(cp.dataset.copy).catch(() => {}); cp.textContent = 'Copied'; setTimeout(() => (cp.textContent = 'Copy'), 1500); e.stopPropagation(); return; }
  if (t.closest('[data-close]')) return closeDrawer();
  const ab = t.closest('[data-act]'); if (ab) { e.stopPropagation(); return viewAction(ab.dataset.act); }
  if (t.closest('#free-ask') || t.closest('[data-follow]')) return viewFree();
  const rq = t.closest('[data-req]'); if (rq) return viewReq(rq.dataset.req);
  if (t.closest('[data-send]')) { const a = ACT[drawerFor]; const p = $('dr-prompt'); if (p) a.prompt = p.value; return send(drawerFor); }
  if (t.closest('[data-sendfree]')) {
    const about = $('fa-about').value, text = $('fa-text').value.trim() || 'Look at the factory and tell me what you see.';
    const it = items.find((i) => i.item === about);
    return send(null, cut(text, 48), `${text}\n${it ? itemLine(it) : 'About: the whole factory.'} ${TAIL}`);
  }
  if (t.closest('[data-copyprompt]')) { const b = t.closest('[data-copyprompt]'); navigator.clipboard?.writeText($('dr-prompt').value).catch(() => {}); b.textContent = 'Copied'; setTimeout(() => (b.textContent = 'Copy prompt'), 1500); return; }
  const pv = t.closest('[data-pv]'); if (pv) { REQ.find((x) => x.id === drawerFor).status = pv.dataset.pv; renderNow(); return viewReq(drawerFor); }
  if (t.closest('[data-cancel]')) { const i = REQ.findIndex((x) => x.id === drawerFor); if (i >= 0) REQ.splice(i, 1); renderNow(); return closeDrawer(); }
  if (t.closest('[data-retry]')) { const r = REQ.find((x) => x.id === drawerFor); r.status = r.kind === 'run' ? 'working' : usageHigh ? 'waiting' : 'queued'; renderNow(); return viewReq(drawerFor); }
  if (t.closest('[data-whyfail]')) { const r = REQ.find((x) => x.id === drawerFor); return send(null, `Why did "${short(r.title, 5)}" fail?`, `The request "${r.title}" failed. Read its request file and its output, then tell me the cause and what to do next. ${TAIL}`); }
  const m = t.closest('.rowmain');
  if (m) {
    const b = m.querySelector('.rowbtn'), d = $(m.dataset.d), open = b.getAttribute('aria-expanded') === 'true';
    b.setAttribute('aria-expanded', String(!open)); m.classList.toggle('open', !open); d.hidden = open;
  }
});
document.addEventListener('keydown', (e) => { if (e.key === 'Escape' && !drawer.hidden) closeDrawer(); });

// ---------- tabs ----------
const tabs = [...document.querySelectorAll('[role=tab]')];
const showTab = (tab) => tabs.forEach((x) => { const on = x === tab; x.setAttribute('aria-selected', String(on)); x.tabIndex = on ? 0 : -1; $(x.getAttribute('aria-controls')).hidden = !on; });
tabs.forEach((tab, i) => {
  tab.addEventListener('click', () => showTab(tab));
  tab.addEventListener('keydown', (e) => { const d = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0; if (d) { const n = tabs[(i + d + tabs.length) % tabs.length]; showTab(n); n.focus(); } });
});

// ---------- work items tab ----------
const counts = Object.fromEntries(S.stageOrder.map((s) => [s, items.filter((i) => i.stage === s).length]));
$('stagebar').innerHTML = `<li class="lead"><span class="vh">${items.length} items</span></li>` + S.stageOrder.map((s) => `<li class="${counts[s] ? 'has' : ''}"><span class="node" title="${counts[s]} items are at ${STAGE_NAME[s]}">${counts[s] || ''}</span><span class="nm">${STAGE_NAME[s]}</span></li>`).join('') + '<li class="end"></li>';
const GROUPS = [
  ['wait', 'Your turn', 'need', 'var(--amber)', false],
  ['fail', 'Failing', 'fail', 'var(--red)', false],
  ['done', 'Finished, not moved', 'ok', 'var(--green)', false],
  ['work', 'Not checked', 'idle', 'var(--muted)', false],
];
function nextStep(it) {
  const row = (label, body) => `<div class="next"><b>${label}</b> ${body}</div>`;
  if (it.g === 'wait' && !it.blockers.length) return row('Next step', `Look at the prototype, then say yes or no. ${askBtn(itemAct.approve(it), 'Ask Claude what is open')}`);
  if (it.g === 'wait') return row('Next step', `Do the live test, then record it. ${askBtn(itemAct.live(it), 'Ask Claude to prepare it')} ${cmd(`${FACTORY} unblock ${it.item} ${it.blockers[0].id}`)}`);
  if (it.g === 'fail') { const g = latest(it, 'prepush'); return row('Why it failed', `The factory stored only the commit${g?.rev ? ' ' + code(g.rev.slice(0, 7)) : ''}, not the reason.`) + row('Next step', `${askBtn(itemAct.why(it), 'Ask Claude to find out')} ${cmd('tools/ci/prepush.sh')}`); }
  if (it.g === 'done') return row('Next step', it.pr?.state === 'MERGED' ? `${runBtn(itemAct.ci(it), 'Run: record the merge')} then ${runBtn(itemAct.advance(it), 'Run: move it on')}` : runBtn(itemAct.advance(it), 'Run: move it on'));
  return row('Next step', `${runBtn(itemAct.missing(it), 'Run: show what is missing')} ${askBtn(itemAct.finish(it), 'Ask Claude to finish them')}`);
}
function rowHtml(it, idx) {
  const cells = S.stageOrder.map((s) => `<span class="cell" title="${STAGE_NAME[s]}: ${it.stages[s]}">${dotSvg(dotKind(it.stages[s]), 13)}</span>`).join('');
  const chips = [];
  if (it.g === 'wait' && !it.blockers.length) chips.push('<span class="chip amber">Needs your approval</span>');
  if (it.g === 'wait' && it.blockers.length) { const b = it.blockers[0]; const t = b.text.replace(/\b[A-Z]{2,}-\d+\b/, '').replace(/\s+/g, ' ').trim().replace(/^owner live run/i, 'Your live test'); chips.push(`<span class="chip amber">${esc(t.charAt(0).toUpperCase() + t.slice(1))}</span>`); }
  if (it.g === 'fail') chips.push(`<span class="chip red">${it.unmet.map(gateText).join(', ')}</span>`);
  if (it.g === 'work') chips.push(`<span class="chip">Needs ${it.unmet.map((g) => gateText(g).replace(' verified', '').replace(' check', '')).join(', ')}</span>`);
  if (it.g === 'done') chips.push(it.pr?.state === 'MERGED' ? `<span class="chip green">PR ${it.links.pr} merged</span>` : '<span class="chip green">All checks passed</span>');
  if (it.pr && it.pr.state === 'OPEN') chips.push(`<span class="chip blue">PR ${it.links.pr} open</span>`);
  const k = it.g === 'wait' ? ['need', 'var(--amber)'] : it.g === 'fail' ? ['fail', 'var(--red)'] : it.g === 'done' ? ['ok', 'var(--green)'] : ['idle', 'var(--muted)'];
  const id = `d-${idx}`;
  const gateRows = S.stageOrder.flatMap((s) => {
    const req = S.requiredGates[s] ?? [], st = it.stages[s];
    if (!req.length) return [];
    if (st === 'skipped' || st === 'not-needed') return [`<div class="gate"><span class="st">${dotSvg('skipped')}</span><span>${STAGE_NAME[s]}</span><span class="w">${st === 'skipped' ? 'Skipped' : 'Not needed'}</span></div>`];
    return req.map((gn) => {
      const g = latest(it, gn);
      const res = g ? (g.result === 'pass' ? 'Passed' : g.result === 'fail' ? 'Failed' : g.result) : 'Not recorded';
      const mark = g?.result === 'fail' ? '<svg width="12" height="12" viewBox="0 0 12 12" aria-hidden="true"><path d="M6 1.5l5 9H1z" fill="var(--red)"/></svg>' : dotSvg(g ? 'passed' : 'pending');
      const how = g ? ` · ${who(g)}, ${ago(g.at)}` : ` · ${TOOL_CAN.has(gn) ? 'a tool can record it' : 'by hand'}`;
      return `<div class="gate"><span class="st">${mark}</span><span>${STAGE_NAME[s]}: ${gateText(gn)}</span><span class="w">${res}${how}</span></div>`;
    });
  }).join('');
  const notes = [...it.blockers.map((b) => `<p><b>Blocked since ${day(b.since)}:</b> ${esc(b.text)}</p>`), it.handoff ? `<p><b>Last note:</b> ${esc(cut(it.handoff.summary, 300))} <b>Next:</b> ${esc(cut(it.handoff.next, 200))}</p>` : ''].join('');
  return `<div class="row">
    <div class="rowmain" data-d="${id}">
      <span class="tcell">${icon(k[0], '', 18, k[1])}<span class="tt"><button type="button" class="rowbtn" aria-expanded="false" aria-controls="${id}" title="${esc(it.title)}">${esc(short(it.title))}</button><span class="chips">${chips.join('')}</span></span></span>
      ${cells}<span class="go">${icon('chev', 'chev', 14)}</span>
    </div>
    <div class="detail" id="${id}" hidden>
      <div class="full">${esc(it.title)}</div>
      <div class="gates">${gateRows}</div>
      ${nextStep(it)}
      ${notes ? `<details class="orig"><summary>Original notes</summary>${notes}</details>` : ''}
      <div class="slug">${esc(it.item)}${it.links?.branch ? ' · ' + esc(it.links.branch) : ''}</div>
    </div>
  </div>`;
}
let idx = 0;
$('groups').innerHTML = GROUPS.map(([key, label, ik, col, open]) => G[key].length
  ? `<details class="grp" ${open ? 'open' : ''}><summary>${icon('chev', 'chev', 16)}${icon(ik, '', 18, col)}<span>${label}</span><span class="n">${G[key].length}</span></summary>${G[key].map((i) => rowHtml(i, idx++)).join('')}</details>` : '').join('');

// ---------- health tab ----------
const speedRows = [['Pull request check', S.gateTimes.measured['Fast gate|pull_request'], lim.fastGateSeconds], ['Full CI', S.gateTimes.measured['CI|push'], lim.fullCiSeconds]];
$('speed').innerHTML = speedRows.map(([name, m, limit]) => {
  const scale = limit * 2, over = m.p90 > limit;
  const tip = `${name}: typical ${mins(m.median)}, limit ${mins(limit)}, slowest 1 in 10 runs ${mins(m.p90)}${over ? ' (over the limit)' : ''}. Last ${m.n} runs.`;
  return `<div class="sp ${over ? 'over' : ''}" title="${tip}"><div class="lbl">${name}</div>
    <div class="track" role="img" aria-label="${tip}"><div class="fill" style="width:${Math.min(100, (m.median / scale) * 100)}%"></div><div class="p90" style="left:${Math.min(99.5, (m.p90 / scale) * 100)}%"></div><div class="lim" style="left:50%"></div></div>
    <div class="num ${over ? 'warn' : ''}"><b>${mins(m.median)}</b> of ${Math.round(limit / 60)}<br><span>${over ? icon('fail', '', 13, 'currentColor') + ' ' : ''}slowest 1 in 10: ${mins(m.p90)}${over ? ', over the limit' : ''}</span></div></div>`;
}).join('');
const sum = (id, title, sub) => { document.querySelector(`#${id} > summary`).innerHTML = `${icon('chev', 'chev', 16)}<span class="st"><b>${title}</b><span>${sub}</span></span>`; };
const runsAll = S.runsNow;
sum('d-run', 'GitHub checks running', `${runsAll.filter((r) => r.status === 'in_progress').length} running, ${runsAll.filter((r) => r.status !== 'in_progress').length} waiting`);
$('b-run').innerHTML = runsAll.map((r) => `<div class="li"><span class="nm">${esc(r.workflow)} on ${esc(cut(r.branch, 30))}</span><span class="r">${r.status === 'in_progress' ? 'running ' + ago(r.startedAt).replace(' ago', '') : 'waiting'}</span></div>`).join('');
const prs = S.openPrs, prFailed = prs.filter((p) => p.checks.failed).length;
sum('d-pr', 'Pull requests', `${prs.length} open${prFailed ? `, ${prFailed} with failed checks` : ''}`);
$('b-pr').innerHTML = prs.map((p) => `<div class="li"><a class="nm" href="${prUrl(p.number)}" target="_blank" rel="noopener" title="Opens GitHub: ${esc(p.title)}">#${p.number} ${esc(cut(p.title, 40))} ${icon('link', '', 11)}</a><span class="r">${p.draft ? 'draft' : p.checks.total === 0 ? 'no checks' : p.checks.done < p.checks.total ? `${p.checks.done}/${p.checks.total} done` : p.checks.failed ? `${p.checks.failed} failed` : 'all passed'}</span></div>`).join('')
  + '<p class="note">These are the open pull requests on GitHub. They are separate from the failing work items.</p>';
const L = S.ledger.byOutcome, rem = S.hubs.remote?.claudeCode;
sum('d-hub', 'Hub jobs', `${unrev} to accept`);
$('b-hub').innerHTML = `<div class="li"><span class="nm">Accepted</span><span class="r">${L.accepted ?? 0}</span></div><div class="li"><span class="nm">Not accepted yet</span><span class="r">${unrev}</span></div><div class="li"><span class="nm">Redone or dropped</span><span class="r">${(L.reworked ?? 0) + (L.abandoned ?? 0)}</span></div>`
  + (rem?.recent?.length ? '<p class="note">Latest jobs from Claude Code, remote hub</p>' + rem.recent.slice(0, 4).map((j) => `<div class="li"><span class="nm">${esc(j.lane)}</span><span class="r">${j.status}${j.seconds != null ? ', ' + mins(j.seconds) : ''}, ${j.finishedAgoMin < 90 ? j.finishedAgoMin + ' min' : Math.round(j.finishedAgoMin / 60) + ' h'} ago</span></div>`).join('') : '');
const w = S.watchdogLastRun;
sum('d-dog', 'Watchdog', w ? (S.escalation?.open?.length ? S.escalation.open.length + ' problems' : 'no stuck sessions') : 'no data');
$('b-dog').innerHTML = w ? Object.entries(w.counts).map(([k, v]) => `<div class="li"><span class="nm">${esc(WATCHDOG_WORDS[k] ?? k.replace(/-/g, ' '))}</span><span class="r">${v}</span></div>`).join('') + `<p class="note">Last look ${ago(w.at)}. It sees sessions on this PC only, not cloud threads.</p>` : '';

// ---------- tool or by hand ----------
const rec = (g) => S.gateRecording[g] ?? { total: 0, auto: 0, backfill: 0, hand: 0 };
const branchItems = items.filter((i) => i.links?.branch).length;
const adds = (...g) => g.reduce((a, n) => a + rec(n).total, 0);
const afterwards = (...g) => g.reduce((a, n) => a + rec(n).backfill, 0);
const stageRows = [
  ['Discover', 'hand', `${adds('goal-recorded')} recorded, ${afterwards('goal-recorded')} written afterwards`],
  ['Prototype', 'hand', `${adds('goldfish-review', 'owner-approved')} recorded; a tool can check the match`],
  ['Clarify', 'hand', `${adds('decisions-recorded')} answers recorded`],
  ['Spec', 'hand', `${adds('spec-complete')} recorded, ${afterwards('spec-complete')} written afterwards`],
  ['Plan', 'hand', `${adds('plan-complete')} recorded, ${afterwards('plan-complete')} written afterwards`],
  ['Implement', 'tool', `${rec('prepush').auto + rec('packets-verified').auto} of ${adds('prepush', 'packets-verified')} results written by tools`],
  ['Review', 'hand', `${adds('merge-sentinel')} recorded`],
  ['Merge', 'hand', `${adds('ci-green')} recorded; a tool can, ${merged.length} PRs merged`],
];
const betweenRows = [
  ['Start an item from a branch', 'tool', `${branchItems} of ${items.length} items`],
  ['Move an item to its next stage', 'hand', `0 moved, ${movable.length + merged.length} could move`],
  ['Note hub jobs in the ledger', 'tool', `${S.ledger.entries} entries`],
  ['Accept a hub job', 'hand', `${unrev} of ${S.ledger.entries} waiting`],
  ['Watchdog looks for stuck sessions', 'tool', w ? `every 10 min, last ${ago(w.at)}` : ''],
];
const whoChip = (k) => (k === 'tool' ? `<span class="chip green">${icon('ok', '', 13)} Tool</span>` : `<span class="chip amber">${icon('hand', '', 13)} By hand</span>`);
const hrows = (rows) => rows.map(([n, k, e]) => `<div class="hrow"><span class="nm">${n}</span>${whoChip(k)}<span class="ev">${esc(e)}</span></div>`).join('');
$('hand').innerHTML = `<p class="lede">"By hand" means a person has to record it. Run and Ask Claude can do many of those.</p><div class="hgrid"><div class="hcol"><h3>Each stage</h3>${hrows(stageRows)}</div><div class="hcol"><h3>Between stages</h3>${hrows(betweenRows)}</div></div>`;
})();
