(() => {
const S = window.__SNAPSHOT__;
const E = window.__EVIDENCE__ || {};
const $ = (id) => document.getElementById(id);
const esc = (s) => String(s ?? '').replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
const NOW = Date.parse(S.capturedAt);

const STAGE_NAME = { discover: 'Discover', prototype: 'Prototype', clarify: 'Clarify', spec: 'Spec', plan: 'Plan', implement: 'Implement', review: 'Review', merge: 'Merge' };
const STAGE_HELP = {
  discover: 'Write down the goal.', prototype: 'Draw it first and check it with a first-time reader.', clarify: 'Get your answers to open questions.',
  spec: 'Say exactly what it must do.', plan: 'Split the build into small steps.', implement: 'Build it and run the checks.',
  review: 'Code review before merging.', merge: 'The merge and the full CI run.',
};
const GATE_LABEL = {
  'goal-recorded': 'goal written', 'goldfish-review': 'first-time-user review', 'fidelity-gate': 'matches the prototype', 'owner-approved': 'your approval',
  'decisions-recorded': 'your answers recorded', 'spec-complete': 'spec done', 'plan-complete': 'plan done', 'packets-verified': 'build steps verified',
  prepush: 'tests before push', 'merge-sentinel': 'code review', 'ci-green': 'CI green',
};
const gateText = (g) => GATE_LABEL[g] ?? g;
const GATE_KIND = { 'goal-recorded': 'attested', 'goldfish-review': 'attested', 'fidelity-gate': 'observed', 'owner-approved': 'owner', 'decisions-recorded': 'observed', 'spec-complete': 'attested', 'plan-complete': 'attested', 'packets-verified': 'observed', prepush: 'observed', 'merge-sentinel': 'attested', 'ci-green': 'observed' };
const FACTORY = 'node tools/factory/factory.mjs';
const SYNC = 'node tools/factory/sync.mjs';

const I = {
  ok: '<circle cx="12" cy="12" r="9"/><path d="M8 12.5l3 3 5-6"/>',
  need: '<path d="M6 21V4"/><path d="M6 4h12l-3 4.5L18 13H6"/>',
  fail: '<path d="M12 3.5L22 20H2z"/><path d="M12 10v4.5"/><path d="M12 17.4v.2"/>',
  run: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3.5 2"/>',
  idle: '<circle cx="12" cy="12" r="9" stroke-dasharray="3 3"/>',
  pause: '<circle cx="12" cy="12" r="9"/><path d="M10 8.5v7M14 8.5v7"/>',
  unk: '<circle cx="12" cy="12" r="9"/><path d="M9.5 9.5a2.5 2.5 0 015 .5c0 1.7-2.5 2-2.5 3.5"/><path d="M12 17v.2"/>',
  hand: '<path d="M7 12V6.5a1.5 1.5 0 013 0V11m0-5.5V4.5a1.5 1.5 0 013 0V11m0-4a1.5 1.5 0 013 0v7a6 6 0 01-6 6h-1a6 6 0 01-5-2.7L4 14.5a1.5 1.5 0 012.4-1.8L7 13.5"/>',
  chev: '<path d="M9 6l6 6-6 6"/>',
  play: '<path d="M8 5.5v13l10-6.5z"/>',
  chat: '<path d="M4 5.5h16v10H12l-4.5 4v-4H4z"/>',
  close: '<path d="M6 6l12 12M18 6L6 18"/>',
  link: '<path d="M7 17L17 7M9 7h8v8"/>',
};
const icon = (k, cls = '', size = 20, color = 'currentColor') =>
  `<svg class="${cls}" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="${color}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${I[k]}</svg>`;

const mins = (sec) => (sec == null ? 'unknown' : sec < 90 ? `${Math.round(sec)} s` : `${Math.round(sec / 60)} min`);
const agoMin = (iso) => (NOW - Date.parse(iso)) / 60000;
const ago = (iso) => {
  const d = (NOW - Date.parse(iso)) / 1000;
  if (!isFinite(d)) return '';
  if (d < 3600) return `${Math.max(1, Math.round(d / 60))} min ago`;
  if (d < 86400) return `${Math.round(d / 3600)} h ago`;
  return `${Math.round(d / 86400)} d ago`;
};
const dayTime = (iso) => new Date(iso).toLocaleString('en-GB', { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit', hour12: false }).replace(',', '');
const day = (iso) => new Date(iso).toLocaleDateString('en-GB', { day: 'numeric', month: 'short' });
const latest = (it, name) => it.gates.filter((g) => g.name === name).sort((a, b) => (a.at < b.at ? 1 : -1))[0] ?? null;
const who = (g) => (/recorded by tools\//.test(g.note) ? 'by a tool' : /backfill/.test(g.note) ? 'written afterwards from notes' : 'by hand');
const cut = (s, n) => (s.length > n ? s.slice(0, n - 1).trimEnd() + '…' : s);
const short = (t, n = 7) => { const w = t.split(/\s+/); return w.length > n ? w.slice(0, n).join(' ').replace(/[,:;.-]+$/, '') + '…' : t; };
const code = (t) => `<code>${esc(t)}</code>`;
const cmd = (t) => `<span class="cmd"><code>${esc(t)}</code><button type="button" class="copy" data-copy="${esc(t)}" aria-label="Copy this command">Copy</button></span>`;
const prUrl = (n) => `https://github.com/${S.repo}/pull/${n}`;
const commitUrl = (sha) => `https://github.com/${S.repo}/commit/${sha}`;
const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;
const ext = (href, text) => `<a class="xl" href="${esc(href)}" target="_blank" rel="noopener">${text} ${icon('link', '', 11)}</a>`;

// ---------- header, help ----------
const u0 = S.factoryStatus?.usage;
const dotSvg = (k, size = 12) => {
  const c = size / 2;
  if (k === 'passed') return `<svg width="${size}" height="${size}" viewBox="0 0 ${size} ${size}" aria-hidden="true"><circle cx="${c}" cy="${c}" r="${c - 1}" fill="var(--green)"/></svg>`;
  if (k === 'active') return `<svg width="${size + 2}" height="${size + 2}" viewBox="0 0 ${size + 2} ${size + 2}" aria-hidden="true"><circle cx="${c + 1}" cy="${c + 1}" r="${c}" fill="none" stroke="var(--blue)" stroke-width="2"/><circle cx="${c + 1}" cy="${c + 1}" r="${c - 3}" fill="var(--blue)"/></svg>`;
  if (k === 'skipped') return `<svg width="${size}" height="${size}" viewBox="0 0 ${size} ${size}" aria-hidden="true"><path d="M2 ${c}h${size - 4}" stroke="var(--muted)" stroke-width="2" stroke-linecap="round"/></svg>`;
  if (k === 'failed') return `<svg width="${size}" height="${size}" viewBox="0 0 ${size} ${size}" aria-hidden="true"><path d="M${c} 1.5l${c - 1} ${size - 3}H1.5z" fill="var(--red)"/></svg>`;
  return `<svg width="${size}" height="${size}" viewBox="0 0 ${size} ${size}" aria-hidden="true"><circle cx="${c}" cy="${c}" r="${c - 1.25}" fill="none" stroke="var(--muted)" stroke-width="1.5"/></svg>`;
};
const dotKind = (st) => (st === 'passed' ? 'passed' : st === 'active' ? 'active' : st === 'skipped' || st === 'not-needed' ? 'skipped' : 'pending');
const STATUS = {
  waiting: { word: 'Waiting for usage', ic: 'pause', col: 'var(--amber)', help: 'Your Claude limit is nearly used up. It starts by itself after the reset.' },
  queued: { word: 'Queued', ic: 'idle', col: 'var(--muted)', help: 'Saved and waiting for a free Claude session.' },
  working: { word: 'Working', ic: 'run', col: 'var(--blue)', help: 'Claude is on it now.' },
  needs: { word: 'Needs you', ic: 'need', col: 'var(--amber)', help: 'Claude stopped and asks you something.' },
  done: { word: 'Done', ic: 'ok', col: 'var(--green)', help: 'Claude finished. Check what it did.' },
  failed: { word: 'Failed', ic: 'fail', col: 'var(--red)', help: 'It stopped with an error.' },
};
$('free-ask-ic').innerHTML = icon('chat', '', 16);
$('legend-who').innerHTML = '<li><b>Your desk</b><span>Only you can do these. Empty most of the time.</span></li><li><b>Factory floor</b><span>What the factory is doing. <em>Run</em> is a safe tool command, <em>Ask Claude</em> hands over work that needs judgment.</span></li><li><b>Proof</b><span>Is it reliable and fast? Numbers against targets. Red only when a target is missed.</span></li>';
$('legend-flow').innerHTML = ['You click Ask Claude and read what Claude will be told.', 'A request file is saved outside the repository.', 'A Claude session picks it up, works, and writes its result back. How sessions run and are paid for is still to be decided. This page shows the state.', 'Same from the terminal: node tools/factory/factory.mjs ask'].map((t) => `<li><span>${esc(t)}</span></li>`).join('');
$('legend-states').innerHTML = Object.values(STATUS).map((s) => `<li>${icon(s.ic, '', 14, s.col)}<b>${s.word}</b><span>${esc(s.help)}</span></li>`).join('');
$('legend-stages').innerHTML = S.stageOrder.map((s) => `<li><b>${STAGE_NAME[s]}</b><span>${esc(STAGE_HELP[s])}</span></li>`).join('');
$('legend-dots').innerHTML = [['passed', 'Done'], ['active', 'Where it is now'], ['pending', 'Not reached yet'], ['skipped', 'Skipped or not needed'], ['failed', 'A check failed']].map(([k, t]) => `<li>${dotSvg(k, 14)}<span>${t}</span></li>`).join('');

// ---------- classify items ----------
const EM = new Map((E.items?.merged ?? []).map((m) => [m.item, m]));
const classify = (list) => list.map((it) => {
  const em = EM.get(it.item);
  const pr0 = it.links?.pr ? S.prState[it.links.pr] : null;
  const pr = pr0 ?? (em ? { state: 'MERGED' } : null);
  let g;
  if (it.blockers.length || (it.stage === 'prototype' && it.unmet.includes('owner-approved'))) g = 'wait';
  else if (em && em.latestPrepush !== 'pass') g = 'mopen';
  else if (pr?.state === 'MERGED' || it.unmet.length === 0) g = 'done';
  else if (['prepush', 'packets-verified'].some((n) => latest(it, n)?.result === 'fail')) g = 'fail';
  else g = 'work';
  return { ...it, pr, g };
});
const REAL_ITEMS = classify(S.items);

// ---------- scenarios (prototype only) ----------
const SCN = [
  ['real', 'Real now'], ['healthy', '1. Healthy and idle'], ['needs', '2. Needs you'], ['gate', '3. Gate failed, with a reason'],
  ['limit', '4. Usage limit reached'], ['hub', '5. Hub unreachable'], ['source', '6. A source could not be read'],
  ['dog', '7. Watchdog or conductor silent'], ['answer', '8. Claude asks you something'], ['merged', '9. Merged with open checks'], ['advisory', '10. An optional check is red'], ['cloud', '11. Cloud work not visible'], ['several', '12. Several problems at once'], ['first', '13. First run, empty factory'],
];
const SCN_NOTE = {
  healthy: 'Sample: every item handled, nothing waiting.', needs: 'Sample: a decision round and a prototype approval are added to your desk.',
  gate: 'Sample: one failed gate with a reason. Today the factory stores only the commit, so the real build must start recording the reason.',
  limit: 'Sample: your Claude limit is used up. The reset time shown is made up; the factory does not record it yet.',
  hub: 'Sample: the Runner Hub does not answer.', source: 'Sample: GitHub refuses the request (rate limit).',
  dog: 'Sample: the watchdog has not run for 42 min and the conductor for 35 min.', merged: 'Sample framing of a real fact: these changes are merged and their pre-push checks never passed.', cloud: 'Sample: this PC cannot see work done in cloud threads, so it is not counted.', several: 'Sample: four problems at once. The verdict is one line; what needs you comes first.', advisory: 'Sample: an optional workflow has been red for days and, being optional, blocks nothing.', answer: 'Sample: a Claude request is waiting for your answer.', first: 'Sample: a brand new factory with no work items.',
};
let scn = 'real';
const REQ = [];
const APPROVED = new Set();
let reqSeq = 0;
let stageSel = null;
let tab = null;
const showAll = {};

// ---------- action registry: every button is one real action ----------
const ACT = {};
let aid = 0;
const reg = (a) => { const id = `a${aid++}`; ACT[id] = { id, ...a }; return id; };
const TAIL = 'Show me every command you ran and what it printed. Stop and ask me before anything you cannot undo.';
const itemLine = (it) => `Work item ${it.item} (${it.title}) is at the ${STAGE_NAME[it.stage]} stage${it.unmet.length ? ', missing: ' + it.unmet.map(gateText).join(', ') : ''}.`;
const runBtn = (id, label, cls = '') => `<button type="button" class="btn ${cls}" data-act="${id}" aria-label="Run: ${esc(ACT[id].title)}">${icon('play', '', 13)}${label}</button>`;
const askBtn = (id, label = 'Ask Claude', cls = '') => `<button type="button" class="btn ask ${cls}" data-act="${id}" aria-label="Ask Claude: ${esc(ACT[id].title)}">${icon('chat', '', 14)}${label}</button>`;
const helpBtn = (id, label = 'Get help') => `<button type="button" class="btn" data-act="${id}" title="This one is yours to do. Claude can only help." aria-label="${label}: ${esc(ACT[id].title)}">${icon('chat', '', 14)}${label}</button>`;
const actBtn = (id, cls = '') => (ACT[id].kind === 'run' ? runBtn(id, 'Run', cls) : askBtn(id, 'Ask Claude', cls));

const itemAct = {
  advance: (it) => reg({ kind: 'run', title: `Advance ${short(it.title, 5)}`, why: 'All its checks passed. This moves it to the next stage.', cmds: [`${FACTORY} advance ${it.item}`] }),
  ci: (it) => reg({ kind: 'run', title: `Record the merge of ${short(it.title, 4)}`, why: `Its PR ${it.links.pr} is merged. This asks GitHub for the CI result and records it.`, cmds: [`${SYNC} ${it.item} --ci`] }),
  missing: (it) => reg({ kind: 'run', title: `Show what ${short(it.title, 4)} is missing`, why: 'Read only. It prints the checks that are still open. Nothing changes.', cmds: [`${FACTORY} next ${it.item}`] }),
  finish: (it) => reg({ kind: 'ask', title: `Finish the open checks of ${short(it.title, 4)}`, why: 'Claude runs the open checks that a tool can run and tells you which ones need you.', prompt: `${itemLine(it)} Run every check a tool can record (${SYNC} ${it.item} --prepush --completeness). Then list what only I can do. ${TAIL}` }),
  why: (it, reason) => { const g = latest(it, 'prepush'); return reg({ kind: 'ask', title: `Find why ${short(it.title, 4)} failed`, why: reason ? 'Claude reads the recorded failure, runs the check again and proposes the smallest fix.' : 'The factory kept only the commit, not the reason. Claude runs the check again and reads the first failure.', prompt: `${itemLine(it)} Its pre-push check failed${g?.rev ? ' at commit ' + g.rev.slice(0, 7) : ''}${it.links?.branch ? ' on branch ' + it.links.branch : ''}.${reason ? ' Recorded failure: ' + reason.step + ', last lines: ' + reason.log.join(' | ') + '.' : ''} Run tools/ci/prepush.sh there, find the first failure, and tell me the cause and the smallest fix. Do not change code until I say so. ${TAIL}` }); },
  live: (it) => reg({ kind: 'ask', title: `Prepare the live test for ${short(it.title, 4)}`, why: 'Claude reads the notes and writes the steps for your live test. It does not run the test for you.', prompt: `${itemLine(it)} It is blocked: ${it.blockers.map((b) => b.text).join('; ')}. Read .forge/${it.item}/ and write the exact steps for my live test, with what I should see at each step. Do not unblock the item; I will do that after I run it. ${TAIL}` }),
  approve: (it) => reg({ kind: 'ask', title: `Check what blocks approval of ${short(it.title, 4)}`, why: 'Claude lists what is still open before you can approve this prototype.', prompt: `${itemLine(it)} Read .forge/${it.item}/ and tell me in plain words what is still open before I can approve the prototype, and what I should look at. ${TAIL}` }),
  job: (j) => reg({ kind: 'ask', title: `Check hub job ${j.id.replace('hub-remote-', '')}`, why: 'Claude opens the job on the hub, reads what it changed and says whether to accept it.', prompt: `Hub job ${j.id} (lane ${j.lane}, model ${j.model ?? 'unknown'}, ${mins(j.seconds)}, outcome in the ledger: ${j.outcome}). The ledger keeps no summary and no work item for it. Open it on the hub, read its patch, tell me what it did and which work item it belongs to, and whether to accept it (node tools/factory/ledger-hub.mjs ${j.id.replace('hub-remote-', '')} --outcome accepted). ${TAIL}` }),
};

// ---------- the model: everything on screen derives from this ----------
const cache = {};
function build(sc) {
  if (cache[sc]) return cache[sc];
  let items = REAL_ITEMS.map((i) => ({ ...i }));
  const hubs = Object.values(S.hubs);
  const F = {
    sc, items, sample: sc !== 'real', usage: { five: u0?.fiveHourPct ?? null, week: u0?.sevenDayPct ?? null, resetIn: null },
    hub: { ok: hubs.some((h) => h.reachable), waiting: S.ledger.byOutcome.unreviewed ?? 0, running: hubs.reduce((a, h) => a + (h.reachable ? h.runningNow.length : 0), 0) },
    gh: S.sourceStatus?.gh ?? 'ok', dogMin: S.watchdogLastRun ? agoMin(S.watchdogLastRun.at) : null,
    handled: { gates: items.flatMap((i) => i.gates).filter((g) => /recorded by tools\//.test(g.note) && NOW - Date.parse(g.at) < 864e5).length,
      advanced: items.flatMap((i) => i.history).filter((h) => h.event === 'advanced' && /tool|auto/i.test(h.detail ?? '') && NOW - Date.parse(h.at) < 864e5).length,
      hubNoted: S.ledger.count24h ?? 0, accepted: 0, real: true },
    needsExtra: [], failReason: null, answerReq: false, firstRun: false, running: null,
  };
  if (sc === 'healthy') { items.forEach((i) => { if (i.g !== 'done') i.g = 'work'; }); items = items.map((i) => ({ ...i, g: 'work', unmet: [], blockers: [] })); F.items = items; F.hub.waiting = 0; F.hub.running = 0; F.noRuns = true; F.handled = { gates: 38, advanced: 7, hubNoted: 11, accepted: 9, real: false }; F.healthyAll = true; }
  if (sc !== 'healthy' && sc !== 'first') F.needsExtra.push({ kind: 'decision', title: '5 decisions, 6 min', sub: '' });
  if (sc === 'gate') { const f = items.find((i) => i.g === 'fail') || items.find((i) => i.g === 'work'); f.g = 'fail'; F.failReason = { item: f.item, step: 'Implement: tests before push', log: ['--- FAIL: TestRoutes (0.41s)', 'routes_test.go:88: want 200, got 500'] }; }
  if (sc === 'limit') { F.usage = { five: 100, week: 100, resetIn: '2 h 10 min' }; F.noRuns = true; }
  if (sc === 'hub') { F.hub = { ok: false, waiting: null, running: null }; }
  if (sc === 'source') { F.gh = 'error'; }
  if (sc === 'dog') { F.dogMin = 42; F.condMin = 35; }
  if (sc === 'several') { F.usage = { five: 100, week: 100, resetIn: '2 h 10 min' }; F.hub = { ok: false, waiting: null, running: null }; F.dogMin = 42; F.condMin = 40; F.noRuns = true; }
  if (sc === 'answer') { F.answerReq = true; }
  if (sc === 'first') { items = []; F.items = []; F.firstRun = true; F.hub = { ok: true, waiting: 0, running: 0 }; F.noRuns = true; F.handled = { gates: 0, advanced: 0, hubNoted: 0, accepted: 0, real: false }; }
  const it = F.items;
  F.wait = it.filter((i) => i.g === 'wait'); F.fail = it.filter((i) => i.g === 'fail'); F.mopenItems = it.filter((i) => i.g === 'mopen'); F.done = it.filter((i) => i.g === 'done');
  F.merged = it.filter((i) => i.pr?.state === 'MERGED' && F.gh === 'ok');
  F.movable = it.filter((i) => i.unmet.length === 0 && i.pr?.state !== 'MERGED');
  F.stuckList = sc === 'healthy' ? [] : F.done;
  const hubWaiting = F.hub.waiting;
  // desk rows
  F.desk = [];
  if (F.answerReq) F.desk.push({ kind: 'answer', title: 'Claude asks: which branch?', sub: 'Sample question' });
  F.needsExtra.forEach((r) => F.desk.push(r));
  F.wait.filter((i) => i.blockers.length && sc !== 'healthy').forEach((i) => { const b = i.blockers[0]; const t = b.text.replace(/\b[A-Z]{2,}-\d+\b/, '').replace(/\s+/g, ' ').trim().replace(/^owner live run/i, 'Your live test'); F.desk.push({ kind: 'live', item: i, title: i.title, sub: t.replace(/ pending$/, '').replace(/^Your /, '').replace(/^./, (x) => x.toUpperCase()), act: itemAct.live(i) }); });
  F.wait.filter((i) => !i.blockers.length && sc !== 'healthy').forEach((i) => F.desk.push({ kind: 'approve', item: i, title: short(i.title, 3), sub: '', act: itemAct.approve(i) }));
  if (sc === 'needs') F.desk.push({ kind: 'approve', item: it[0], title: short(it[0].title, 3), sub: 'Sample approval', act: itemAct.approve(it[0]) });
  // problems (unhealthy)
  F.problems = []; F.todo = [];
  const prob = (t, d, a) => { F.problems.push(t); F.todo.push({ t, d, a }); };
  const askAct = (title, why, prompt) => reg({ kind: 'ask', title, why, prompt: `${prompt} ${TAIL}` });
  if (F.usage.week >= 100 || F.usage.five >= 100) prob(`Usage limit reached. Jobs wait until the reset in ${F.usage.resetIn ?? 'a time the factory does not record yet'}.`, 'Nothing to do here. Waiting jobs start at the reset.');
  if (!F.hub.ok) prob('Hub unreachable. Jobs cannot be sent or read.', 'Check that the hub machine is on, then reload.', askAct('Find why the hub does not answer', 'Claude checks both hubs and says what is down.', 'Both Runner Hubs fail to answer a GET request. Check which one is down and why, read only.'));
  if (F.gh !== 'ok') prob('GitHub could not be read. Its numbers show unknown.', 'Wait a few minutes for GitHub to allow requests again, then reload.');
  if (F.dogMin != null && F.dogMin > 30) prob(`Watchdog silent for ${Math.round(F.dogMin)} min. Stuck sessions go unseen.`, 'Ask Claude why the watchdog (the stuck-session checker) stopped.', askAct('Find why the watchdog stopped', 'Claude reads the scheduled task and its last log.', 'The watchdog scheduled task has not run for over 30 minutes. Read its task status and last log and say why, read only.'));
  if (F.condMin) prob(`Conductor silent for ${F.condMin} min. If it stays silent for 2 hours, a GitHub check outside this PC alerts you.`, 'Ask Claude why the conductor (it moves items on) stopped. The PC may be asleep.', askAct('Find why the conductor stopped', 'Claude reads its last pass and the PC state.', 'The factory conductor has not completed a pass for over 30 minutes. Read its status file and last log and say why, read only.'));
  const mergedOpen = (E.items?.merged ?? []).filter((m) => m.latestPrepush !== 'pass');
  const mergedN = (E.items?.merged ?? []).length;
  if (sc === 'cloud') prob('Cloud threads cannot be seen from this PC. Work done there is not counted.', 'Check the thread list yourself, then tell the factory about anything finished.');
  if (sc === 'merged' || sc === 'several') prob(`${plural(mergedOpen.length, 'merged change has', 'merged changes have')} checks that never passed. ${mergedOpen.length === 1 ? 'It is' : 'They are'} already in the product.`, 'Open Can be handled now and ask Claude to check them.', 'MERGEDACT');
  if (sc === 'advisory') prob('UI audit, an optional check, is red. It blocks nothing, so it is easy to miss.', 'Ask Claude to find why it is red.', askAct('Find why UI audit is red', 'Claude reads the last runs of the optional UI audit and says what fails and whether it matters.', 'The optional UI audit workflow is red. Read its last runs with gh run list and gh run view, find the first failing step, and tell me the cause and whether it hides a real problem. Do not change anything.'));
  // can be handled now
  F.can = [];
  if (F.movable.length) F.can.push({ title: `Advance ${plural(F.movable.length, 'finished item', 'finished items')}`, list: F.movable.map((i) => i.title), act: reg({ kind: 'run', title: `Advance ${plural(F.movable.length, 'finished item', 'finished items')}`, why: 'All their checks passed. Each one moves to its next stage.', cmds: F.movable.map((i) => `${FACTORY} advance ${i.item}`), list: F.movable.map((i) => i.title) }) });
  if (F.merged.length) F.can.push({ title: `Record CI for ${plural(F.merged.length, 'merged PR', 'merged PRs')}`, act: reg({ kind: 'run', title: `Record CI for ${plural(F.merged.length, 'merged PR', 'merged PRs')}`, why: 'Each PR is merged. This asks GitHub for its CI result and records it.', cmds: F.merged.map((i) => `${SYNC} ${i.item} --ci`), list: F.merged.map((i) => `${i.title} (PR ${i.links.pr})`) }) });
  if (hubWaiting && F.hub.ok) F.can.push({ title: `Accept ${plural(hubWaiting, 'hub job', 'hub jobs')}`, act: reg({ kind: 'ask', title: `Accept ${plural(hubWaiting, 'hub job', 'hub jobs')}`, why: 'Claude reads each helper patch and accepts the good ones. It tells you about the ones it would not accept.', prompt: `The factory ledger shows ${hubWaiting} hub jobs not yet accepted (${S.ledger.byOutcome.accepted ?? 0} accepted, ${(S.ledger.byOutcome.reworked ?? 0) + (S.ledger.byOutcome.abandoned ?? 0)} redone or dropped). Go through them: read each patch, then run node tools/factory/ledger-hub.mjs <job> --outcome accepted for the good ones. List the ones you would not accept and why. ${TAIL}` }) });
  if (F.fail.length) F.can.push({ title: `Find why ${plural(F.fail.length, 'check', 'checks')} failed`, act: reg({ kind: 'ask', title: `Find why ${plural(F.fail.length, 'check', 'checks')} failed`, why: F.failReason ? 'Claude reads the recorded failure, runs each check again and proposes the smallest fix.' : 'Claude runs each failed check again and reads the first failure.', list: F.fail.map((i) => i.title), prompt: `These work items have a failed pre-push check:\n${F.fail.map((i) => `- ${i.item} (${i.title})${i.links?.branch ? ', branch ' + i.links.branch : ''}${latest(i, 'prepush')?.rev ? ', commit ' + latest(i, 'prepush').rev.slice(0, 7) : ''}`).join('\n')}\n${F.failReason ? `Recorded failure: ${F.failReason.step}, last lines: ${F.failReason.log.join(' | ')}.\n` : ''}For each one run tools/ci/prepush.sh on its branch, find the first failure, and tell me the cause and the smallest fix. Do not change code until I say so. ${TAIL}` }) });
  if (mergedOpen.length && sc !== 'healthy' && !F.firstRun) F.can.push({ title: `Check ${plural(mergedOpen.length, 'merged change', 'merged changes')} with open checks`, act: reg({ kind: 'ask', title: `Check ${plural(mergedOpen.length, 'merged change', 'merged changes')} with open checks`, why: 'These are already merged but their pre-push check failed or was never recorded. Claude runs the checks on the merged code and tells you which ones need a fix.', list: mergedOpen.map((m) => m.item), prompt: `These work items have a merged PR but their latest pre-push check is ${'not a pass'}:\n${mergedOpen.map((m) => `- ${m.item} (latest pre-push: ${m.latestPrepush ?? 'none recorded'})`).join('\n')}\nFor each one, run the checks on the merged code, say whether the failure still exists, and list the smallest fix. Do not change code until I say so. ${TAIL}` }) });
  { const t = F.todo.find((x) => x.a === 'MERGEDACT'); if (t) t.a = F.can.find((c) => /merged change/.test(c.title))?.act; }
  const prM = S.gateTimes.measured['Fast gate|pull_request'], ciM = S.gateTimes.measured['CI|push'], lim = S.gateTimes.limits;
  F.speed = [['Pull request check', prM, lim.fastGateSeconds], ['Full CI', ciM, lim.fullCiSeconds]];
  if (F.gh === 'ok' && prM.median > lim.fastGateSeconds && !F.firstRun && sc !== 'healthy') F.can.push({ title: 'Find why PR check is slow', act: reg({ kind: 'ask', title: 'Find why the PR check is slow', why: 'Claude looks at the last runs, finds the slow steps and proposes the smallest fix.', prompt: `The pull request check ("Fast gate", on pull_request) takes a typical ${mins(prM.median)}; the slowest 1 in 10 of the last ${prM.n} runs takes ${mins(prM.p90)}. The limit is ${mins(lim.fastGateSeconds)}. Use gh run view on the slowest runs, find which steps cost the time, and propose the smallest change that brings the typical run under the limit. Do not change anything until I say so. ${TAIL}` }) });
  // proof rows: {n, today, target, st: ok|miss|unknown|none, note}
  const gh = F.gh === 'ok';
  const fails = E.gates?.failed?.total ?? 0, noReason = E.gates?.failed?.onlyLabelEvidence ?? 0;
  const by = E.gates?.bySource ?? {};
  const stuckN = F.stuckList.length + F.fail.length + F.mopenItems.length;
  const led = S.ledger.byOutcome, reviewed = (led.accepted ?? 0) + (led.reworked ?? 0) + (led.abandoned ?? 0);
  const sampleOk = sc === 'healthy';
  F.proof = [
    { n: 'Stuck items', today: F.firstRun ? '0' : String(stuckN), target: '0', st: stuckN ? 'miss' : 'ok', note: 'Finished or failed, and nobody moved them.' },
    { n: 'Hub jobs waiting', today: hubWaiting == null ? 'unknown' : String(hubWaiting), target: '0', st: hubWaiting == null ? 'unknown' : hubWaiting ? 'miss' : 'ok', note: hubWaiting == null ? 'The hub does not answer.' : 'Jobs nobody accepted yet.' },
    { n: 'Failure reasons', today: F.firstRun ? 'none yet' : sampleOk ? 'all' : `${fails - noReason} of ${fails}`, target: 'all', st: F.firstRun ? 'none' : sampleOk ? 'ok' : noReason ? 'miss' : 'ok', note: 'The factory stores only the commit of a failed check.' },
    { n: 'PR check, slowest', today: gh ? mins(prM.p90) : 'unknown', target: '5 min', st: !gh ? 'unknown' : prM.p90 > lim.fastGateSeconds ? 'miss' : 'ok', src: 'GitHub runs', note: gh ? `Slowest 1 in 10 runs. Typical: ${mins(prM.median)}. Last ${prM.n} runs. Spec S1.` : 'GitHub could not be read.' },
    { n: 'Full CI, slowest', today: gh ? mins(ciM.p90) : 'unknown', target: '15 min', st: !gh ? 'unknown' : ciM.p90 > lim.fullCiSeconds ? 'miss' : 'ok', src: 'GitHub runs', note: gh ? `Slowest 1 in 10 runs. Typical: ${mins(ciM.median)}. Last ${ciM.n} runs. Spec S2.` : 'GitHub could not be read.' },
    { n: 'Local dev run', today: '8 to 10 min', target: '5 min', st: F.firstRun ? 'none' : 'miss', src: 'SPEC S3, not measured by the board', note: 'A full pre-push run with the Go steps. Per-step time is not recorded yet.' },
    { n: 'Evidence links that open', today: F.firstRun ? 'none yet' : `${(E.gates?.evidenceRefs?.all ?? 0) - (E.gates?.evidenceRefs?.labelOnly ?? 0)} of ${E.gates?.evidenceRefs?.all ?? '?'}`, target: 'all', st: F.firstRun ? 'none' : sampleOk ? 'ok' : (E.gates?.evidenceRefs?.labelOnly ?? 0) ? 'miss' : 'ok', src: 'evidence.json', note: 'The rest are a bare commit id with no file or page to open. Spec R2.' },
    { n: 'Merged with open checks', today: F.firstRun ? 'none yet' : sampleOk ? `0 of ${mergedN}` : `${mergedOpen.length} of ${mergedN}`, target: '0', st: F.firstRun ? 'none' : sampleOk || !mergedOpen.length ? 'ok' : 'miss', src: 'evidence.json', note: 'Merged changes whose latest pre-push check failed or was never recorded.' },
    { n: 'Hub jobs accepted', today: F.firstRun ? 'none yet' : `${led.accepted ?? 0} of ${reviewed}`, target: 'spec', st: 'none', src: 'hub ledger', note: `${led.reworked ?? 0} redone, ${led.abandoned ?? 0} dropped. ${hubWaiting ?? '?'} not reviewed.` },
    { n: 'Routine human touches', today: 'unknown', target: 'low', st: 'unknown', src: 'no touch log yet', note: `Nothing records your touches yet (spec A6). Related: ${(by.hand ?? 0) + (by.backfill ?? 0)} of ${E.gates?.total ?? '?'} gates were written by a person or afterwards from notes.` },
    { n: 'Cost per verified outcome', today: 'unknown', target: 'after 20', src: 'not recorded', st: 'unknown', note: 'Claude session cost is not recorded anywhere. Only hub job tokens are.' },
    { n: 'Claude usage left', today: F.usage.week == null ? 'unknown' : `${100 - F.usage.week}% this week`, target: 'above 10%', st: F.usage.week == null ? 'unknown' : 100 - F.usage.week < 10 ? 'miss' : 'ok', src: 'hub, a proxy', note: `This is the hub's Claude usage, a proxy, not your own quota. 5 h window: ${F.usage.five == null ? 'unknown' : 100 - F.usage.five + '% left'}. Reset time is not recorded.` },
  ];
  if (sampleOk) F.proof.forEach((r) => { if (/^PR check/.test(r.n)) Object.assign(r, { today: '4 min', st: 'ok' }); if (/^Full CI/.test(r.n)) Object.assign(r, { today: '13 min', st: 'ok' }); });
  if (sampleOk) F.proof.forEach((r) => { if (/^Local dev/.test(r.n)) Object.assign(r, { today: '4 min', st: 'ok' }); });
  if (F.firstRun) F.proof.forEach((r) => { if (/^(PR check|Full CI)/.test(r.n)) Object.assign(r, { today: 'no data', st: 'none' }); });
  if (sampleOk) F.proof.forEach((r) => { if (r.st === 'miss') { r.st = 'ok'; r.today = r.n.includes('Stuck') || r.n.includes('waiting') ? '0' : r.today; } });
  { const i = F.proof.findIndex((r) => r.n === 'Hub jobs waiting'); const [h] = F.proof.splice(i, 1); F.proof.splice(4, 0, h); }
  { const mv = (n, at) => { const i = F.proof.findIndex((r) => r.n === n); const [h] = F.proof.splice(i, 1); F.proof.splice(at, 0, h); }; mv('PR check, slowest', 0); mv('Full CI, slowest', 1); mv('Failure reasons', 2); mv('Stuck items', 3); }
  if (sampleOk) F.proof.forEach((r) => { if (/^(PR check|Full CI|Local dev|Stuck|Hub jobs waiting|Merged with|Failure|Evidence)/.test(r.n)) r.today += ' (sample)'; });
  if (sc === 'limit' || sc === 'several') F.proof.forEach((r) => { if (/^Claude usage/.test(r.n)) r.today += ' (sample)'; });
  F.missed = F.proof.filter((r) => r.st === 'miss');
  F.unhealthy = F.problems.length;
  // vitals and verdict (derived, never typed)
  const running = [];
  if (!F.noRuns) S.runsNow.filter((r) => r.status === 'in_progress').forEach((r) => running.push({ who: 'GitHub', what: `${r.workflow}`, tip: r.branch, since: ago(r.startedAt).replace(' ago', '') }));
  if (F.hub.ok && !F.noRuns) hubs.forEach((h) => (h.runningNow || []).forEach((j) => running.push({ who: 'Hub', what: `${j.lane}`, since: j.startedAgoSec ? Math.round(j.startedAgoSec / 60) + ' min' : '' })));
  F.runningList = running;
  F.needsN = F.desk.length;
  F.stuckN = F.firstRun ? 0 : F.stuckList.length + F.fail.length + F.mopenItems.length + F.unhealthy;
  F.level = F.firstRun ? 'first' : F.unhealthy ? 'degraded' : F.needsN || F.stuckN ? 'attention' : 'healthy';
  const parts = [];
  if (F.level === 'degraded' && F.problems.length > 1) { F.verdict = `Degraded. ${F.problems.length} problems.`; F.sub = `${F.needsN ? F.needsN + ' need you first. ' : ''}The worst first.`; }
  else if (F.level === 'degraded') { F.verdict = `Degraded. ${F.problems[0]}`; F.sub = F.needsN ? `${plural(F.needsN, 'thing needs', 'things need')} you.` : ''; }
  else if (F.level === 'attention') { if (F.needsN) parts.push(`${F.needsN} ${F.needsN === 1 ? 'needs' : 'need'} you`); if (F.stuckN) parts.push(`${F.stuckN} stuck`); if (F.stuckN && !F.unhealthy) { parts.length = 0; const all = []; if (F.mopenItems.length) all.push(`${F.mopenItems.length} merged with open checks`); if (F.fail.length) all.push(`${F.fail.length} failing`); if (F.stuckList.length) all.push(`${F.stuckList.length} not moved`); parts.push(all.join(', ')); if (`Needs attention. ${parts[0]}.`.split(/\s+/).length > 8) { parts.length = 0; parts.push(all[0]); } } F.verdict = `Needs attention. ${parts.join(', ')}.`; F.sub = ''; }
  else if (F.level === 'first') { F.verdict = 'First run. Nothing has started yet.'; F.sub = 'Tell the factory what to build; the pipeline fills as work starts.'; }
  else { F.verdict = 'Healthy. Nothing needs you.'; F.sub = ''; }
  F.vitals = [
    { k: 'need', label: 'Needs you', val: String(F.needsN), tone: F.needsN ? 'amber' : 'ok', go: null },
    { k: 'move', label: 'Moving', val: String(running.length), tone: 'ok', go: null },
    { k: 'stuck', label: 'Stuck', val: String(F.stuckN), tone: F.stuckN ? 'red' : 'ok', go: 'stuck' },
    { k: 'eff', label: 'Efficiency', val: F.firstRun ? 'no data' : !gh ? 'unknown' : F.missed.filter((r) => /check|CI/.test(r.n)).length ? 'behind' : 'on target', tone: F.firstRun || !gh ? 'unk' : F.missed.filter((r) => /check|CI/.test(r.n)).length ? 'red' : 'ok', go: 'proof' },
  ];
  cache[sc] = F;
  return F;
}
let V = build('real');

// ---------- rendering: zones ----------
const zoneHead = (id, ik, col, name, sub) => { $(`zh-${id}`).innerHTML = `<h2 id="z-${id}">${icon(ik, '', 20, col)}<span>${name}</span></h2>${sub ? `<p>${esc(sub)}</p>` : ''}`; };
const rowBtn = (it) => `<button type="button" class="rbtn" data-item="${esc(it.item)}" title="${esc(it.title)}">${esc(short(it.title))}</button>`;
const gIcon = (g) => (g === 'wait' ? ['need', 'var(--amber)'] : g === 'fail' || g === 'mopen' ? ['fail', 'var(--red)'] : g === 'done' ? ['pause', 'var(--amber)'] : ['idle', 'var(--muted)']);
const moreBtn = (key, n, shown) => (n > shown ? `<button type="button" class="more" data-all="${key}">${showAll[key] ? 'Show fewer' : `All ${n}`}</button>` : '');

function renderDesk() {
  zoneHead('desk', 'need', 'var(--amber)', 'Your desk', '');
  const reqNeeds = REQ.filter((r) => r.status === 'needs').map((r) => ({ kind: 'req', req: r.id, title: `Claude asks: ${short(r.title, 4)}`, sub: 'Request from you' }));
  const rows = [...reqNeeds, ...V.desk.filter((r) => !(r.kind === 'approve' && APPROVED.has(r.item.item)))];
  const lim = showAll.desk ? rows.length : 7;
  const rowHtml = (r) => {
    let btn;
    if (r.kind === 'req' || r.kind === 'answer') btn = r.kind === 'req' ? `<button type="button" class="btn ask" data-req="${r.req}">Answer</button>` : '<button type="button" class="btn ask" data-answer>Answer</button>';
    else if (r.kind === 'decision') btn = '<button type="button" class="btn ask" data-decision>Answer</button>';
    else if (r.kind === 'approve') btn = `<button type="button" class="btn ask" data-approve="${esc(r.item.item)}">Approve</button>`;
    else btn = helpBtn(r.act, 'Get steps');
    return `<div class="lrow attn"><div class="lt"><b>${esc(r.title)}</b>${r.sub ? `<span>${esc(r.sub)}</span>` : ''}</div>${btn}</div>`;
  };
  $('zb-desk').innerHTML = (rows.length ? rows.slice(0, lim).map(rowHtml).join('') + moreBtn('desk', rows.length, 7)
    : `<p class="calm">${icon('ok', '', 18, 'var(--green)')}<span><b>Nothing needs you.</b> Last checked ${V.dogMin == null ? 'never' : Math.round(V.dogMin) + ' min ago'}.</span></p>`)
    + `<form class="tell" id="tell"><label for="tell-t">Tell the factory</label><textarea id="tell-t" rows="2" placeholder="A direction, a priority or feedback"></textarea><button type="submit" class="btn ask">${icon('chat', '', 14)}Send</button></form>`;
}

function renderFloor() {
  zoneHead('floor', 'run', 'var(--blue)', 'Factory floor', '');
  const items = V.items;
  const cnt = Object.fromEntries(S.stageOrder.map((s) => [s, items.filter((i) => i.stage === s).length]));
  const strip = `<ol class="pipe" aria-label="Items per stage">${S.stageOrder.map((s) => `<li><button type="button" class="node ${cnt[s] ? 'has' : ''} ${stageSel === s ? 'sel' : ''}" data-stage="${s}" aria-pressed="${stageSel === s}" title="${cnt[s]} items at ${STAGE_NAME[s]}. ${esc(STAGE_HELP[s])}"><span class="c">${cnt[s] || ''}</span><span class="nm">${STAGE_NAME[s]}</span></button></li>`).join('')}</ol>`;
  let sel = '';
  if (stageSel) {
    const list = items.filter((i) => i.stage === stageSel);
    const lim = showAll.stage ? list.length : 7;
    sel = `<div class="stagelist"><p class="sh">${STAGE_NAME[stageSel]}: ${plural(list.length, 'item', 'items')}</p>${list.slice(0, lim).map((it) => { const k = gIcon(it.g); return `<div class="irow">${icon(k[0], '', 16, k[1])}${rowBtn(it)}<span class="st">${it.g === 'wait' ? 'Waiting for you' : it.g === 'mopen' ? 'Merged, checks open' : it.g === 'fail' ? 'Failing' : it.g === 'done' ? 'Finished, not moved' : 'Checks open'}</span></div>`; }).join('')}${moreBtn('stage', list.length, 7)}</div>`;
  }
  const run = V.runningList;
  const runLim = showAll.run ? run.length : 3;
  const runHtml = `<h3>Running now</h3>${run.length ? run.slice(0, runLim).map((r) => `<div class="li" title="${esc(r.tip || "")}"><span><b>${r.who}</b> ${esc(r.what)}</span><span class="r">${esc(r.since)}</span></div>`).join('') + moreBtn('run', run.length, 3) : `<p class="empty">${V.usage.week >= 100 ? 'Nothing runs. Jobs wait for the reset.' : 'Nothing is running.'}</p>`}`;
  const reqRows = REQ.length ? '<h3>Your requests</h3>' + REQ.map((r) => { const st = STATUS[r.status]; return `<button type="button" class="lrow req" data-req="${r.id}">${icon(st.ic, '', 18, st.col)}<span class="lt"><b>${esc(short(r.title, 7))}</b><span>${st.word}, just now</span></span><span class="go">${icon('chev', '', 14)}</span></button>`; }).join('') : '';
  const h = V.handled;
  const handled = `<h3>Handled, 24 h</h3><div class="hand3" title="Only events a tool recorded. A hand-run advance is not counted."><span><b>${h.gates}</b> gates</span><span><b>${h.advanced}</b> advanced</span><span><b>${h.hubNoted}</b> jobs noted</span></div>${h.real ? '' : '<p class="small">Sample numbers: what the finished conductor would do.</p>'}`;
  const can = V.can.length ? `<details class="canbox"><summary>${icon('chev', 'chev', 14)}<span>Can be handled now</span><span class="n">${V.can.length}</span></summary>${V.can.map((r) => { const q = REQ.find((x) => x.act === r.act); const st = q && STATUS[q.status]; return `<div class="lrow"><div class="lt"><b>${esc(r.title)}</b></div>${q ? `<button type="button" class="btn" data-req="${q.id}" aria-label="${st.word}: ${esc(r.title)}">${icon(st.ic, '', 14, st.col)}${st.word}</button>` : actBtn(r.act)}</div>`; }).join('')}</details>` : '';
  $('zb-floor').innerHTML = strip + sel + runHtml + reqRows + handled + can;
}

function renderProof() {
  zoneHead('proof', 'ok', 'var(--green)', 'Proof', '');
  const rows = V.proof;
  const lim = showAll.proof ? rows.length : 3;
  const toneIc = { ok: ['ok', 'var(--green)'], miss: ['fail', 'var(--red)'], unknown: ['unk', 'var(--muted)'], none: ['idle', 'var(--muted)'] };
  $('zb-proof').innerHTML = `<div class="prow head vh"><span>Measure</span><span>Today</span><span>Target</span></div>` + rows.slice(0, lim).map((r) => { const t = toneIc[r.st]; return `<button type="button" class="prow ${r.st}" data-proof="${esc(r.n)}" title="${esc(r.note)}"><span class="n">${icon(t[0], '', 14, t[1])}${esc(r.n)}</span><span class="v">${esc(r.today)}</span><span class="t">${esc(r.target === 'spec' ? 'set in spec' : r.target)}</span></button>`; }).join('') + moreBtn('proof', rows.length, 3) + (showAll.proof ? '<p class="small">One snapshot so far, so no trend is shown.</p>' : '');
}

function renderTop() {
  $('asof').textContent = dayTime(S.capturedAt);
  $('asof').title = 'Time of the snapshot. This page is a frozen copy of real factory data. Buttons show what would happen; nothing is sent or run.';
  const u = V.usage;
  $('usage').innerHTML = u.week != null ? `5 h <b class="${u.five >= 90 ? 'usage-hot' : ''}">${u.five}%</b>, week <b class="${u.week >= 90 ? 'usage-hot' : ''}">${u.week}%</b>` : '';
  $('usage').title = 'Hub Claude usage, a proxy and not your own quota: the last 5 hours and the last 7 days. At 95% or more, new Claude requests wait for the reset.';
  const tone = { healthy: 'var(--green)', attention: 'var(--amber)', degraded: 'var(--red)', first: 'var(--blue)' }[V.level];
  const ik = { healthy: 'ok', attention: 'need', degraded: 'fail', first: 'idle' }[V.level];
  $('verdict').innerHTML = `${icon(ik, 'big', 52, tone)}<h1>${esc(V.verdict)}</h1>${V.sub ? `<p class="sub">${esc(V.sub)}</p>` : ''}${V.level === 'degraded' ? `<div class="todo">${V.todo.map((t) => `<p><span>${V.todo.length > 1 ? `<b>${esc(t.t)}</b> ` : ''}${esc(t.d)}</span>${t.a ? askBtn(t.a, 'Ask Claude') : ''}</p>`).join('')}</div>` : ''}`;
  $('vitals').innerHTML = V.vitals.map((v) => `<li>${v.go ? `<button type="button" class="vital ${v.tone}" data-go="${v.go}">` : `<div class="vital static ${v.tone}">`}<span class="val">${esc(v.val)}</span><span class="lab" title="${v.k === 'stuck' ? `Stuck: ${V.mopenItems.length} merged with open checks, ${V.fail.length} failing, ${V.stuckList.length} finished and not moved on${V.unhealthy ? ', ' + V.unhealthy + ' unhealthy' : ''}` : v.label}">${v.label}</span>${v.go ? '</button>' : '</div>'}</li>`).join('');
  const bar = $('pvbar');
  if (scn === 'real') bar.hidden = true;
  else { bar.hidden = false; bar.innerHTML = `${icon('hand', '', 16)}<b>Preview, not happening now.</b> <span>${esc(SCN_NOTE[scn])}</span> ${scn === 'gate' && V.failReason ? `<button type="button" class="btn" data-item="${esc(V.failReason.item)}">Open the failed item</button>` : ''}<button type="button" class="btn quiet" data-scn="real">Back to real data</button>`; }
}

// ---------- detail tabs ----------
const TABS = [['items', 'Work items'], ['jobs', 'Jobs'], ['evidence', 'Evidence'], ['health', 'Health'], ['usage', 'Usage'], ['log', 'Activity']];
const TAB_TITLE = { items: 'Work items', jobs: 'Delegated jobs', evidence: 'Evidence and tests', health: 'Health', usage: 'Cost and usage', log: 'Activity log' };
function renderTabs() {
  $('tabs').innerHTML = TABS.map(([k, l], i) => `<button type="button" role="tab" id="t-${k}" aria-selected="${tab === k}" aria-expanded="${tab === k}" tabindex="${tab === k || (!tab && i === 0) ? 0 : -1}" title="${TAB_TITLE[k]}" data-tab="${k}">${l}</button>`).join('');
  $('tabpanel').hidden = false;
  if (tab) $('tabpanel').setAttribute('aria-labelledby', `t-${tab}`);
  $('tabpanel').innerHTML = tab ? ({ items: tItems, jobs: tJobs, evidence: tEvidence, health: tHealth, usage: tUsage, log: tLog })[tab]() : '<p class="small">Choose a tab.</p>';
}
const GROUPS = [['wait', 'Your turn', 'need', 'var(--amber)'], ['mopen', 'Merged, checks open', 'fail', 'var(--red)'], ['fail', 'Failing', 'fail', 'var(--red)'], ['done', 'Finished, not moved', 'pause', 'var(--amber)'], ['work', 'Not checked', 'idle', 'var(--muted)']];
function tItems() {
  if (!V.items.length) return '<p class="empty">No work items yet. The first one appears when you tell the factory what to build.</p>';
  const counts = Object.fromEntries(S.stageOrder.map((s) => [s, V.items.filter((i) => i.stage === s).length]));
  const head = `<ol class="stagebar" aria-label="Items per stage"><li class="lead"><span class="vh">${V.items.length} items</span></li>${S.stageOrder.map((s) => `<li class="${counts[s] ? 'has' : ''}"><span class="node2" title="${counts[s]} items are at ${STAGE_NAME[s]}">${counts[s] || ''}</span><span class="nm">${STAGE_NAME[s]}</span></li>`).join('')}<li class="end"></li></ol>`;
  const rows = (it) => {
    const k = gIcon(it.g);
    const cells = S.stageOrder.map((s) => `<span class="cell" title="${STAGE_NAME[s]}: ${it.stages[s]}">${dotSvg(dotKind(it.stages[s]), 13)}</span>`).join('');
    const chip = it.g === 'wait' ? (it.blockers.length ? `<span class="chip amber">${esc(it.blockers[0].text.replace(/\b[A-Z]{2,}-\d+\b/, '').replace(/^\s*owner live run/i, 'Your live test').replace(/\s+/g, ' ').trim())}</span>` : '<span class="chip amber">Needs your approval</span>')
      : it.g === 'mopen' ? '<span class="chip red">Merged, checks open</span>' : it.g === 'fail' ? `<span class="chip red">${it.unmet.map(gateText).join(', ')}</span>` : it.g === 'done' ? (it.pr?.state === 'MERGED' ? `<span class="chip amber">PR ${it.links.pr} merged</span>` : '<span class="chip amber">All checks passed</span>')
      : `<span class="chip">Needs ${it.unmet.map((g) => gateText(g).replace(' verified', '').replace('tests before push', 'push tests')).join(', ')}</span>`;
    return `<div class="rowmain" data-item="${esc(it.item)}" role="button" tabindex="0"><span class="tcell">${icon(k[0], '', 18, k[1])}<span class="tt"><span class="rowbtn" title="${esc(it.title)}">${esc(short(it.title))}</span><span class="chips">${chip}</span></span></span>${cells}<span class="go">${icon('chev', 'chev', 14)}</span></div>`;
  };
  return head + GROUPS.map(([key, label, ik, col]) => { const l = V.items.filter((i) => i.g === key); return l.length ? `<details class="grp"><summary>${icon('chev', 'chev', 16)}${icon(ik, '', 18, col)}<span>${label}</span><span class="n">${l.length}</span></summary>${l.map(rows).join('')}</details>` : ''; }).join('');
}
const OUTCOME_WORD = { accepted: 'Accepted', unreviewed: 'Not accepted yet', reworked: 'Redone', abandoned: 'Dropped' };
function tJobs() {
  const L = S.ledger.byOutcome;
  const note = V.hub.ok ? '' : '<p class="warnline">' + icon('fail', '', 14, 'var(--red)') + 'The hub does not answer. This list is the last one the factory kept.</p>';
  return `${note}<div class="kv"><span><b>${L.accepted ?? 0}</b> accepted</span><span><b>${L.unreviewed ?? 0}</b> not accepted yet</span><span><b>${(L.reworked ?? 0) + (L.abandoned ?? 0)}</b> redone or dropped</span></div>
  <div class="jrow head"><span>Job</span><span>Lane and model</span><span>Result</span><span>Took</span></div>` + S.ledger.recent.map((j) => `<button type="button" class="jrow" data-job="${esc(j.id)}"><span>${esc(j.id.replace('hub-remote-', '#'))} <i>${ago(j.at)}</i></span><span>${esc(j.lane)}, ${esc((j.model || 'unknown').replace('claude-', ''))}</span><span><span class="chip ${j.outcome === 'accepted' ? 'green' : j.outcome === 'unreviewed' ? 'amber' : ''}">${OUTCOME_WORD[j.outcome] ?? j.outcome}</span></span><span>${mins(j.seconds)}</span></button>`).join('') + `<p class="small">The latest ${S.ledger.recent.length} of ${S.ledger.entries} jobs. A job carries no work item, so it cannot be tied to one yet.</p>`;
}
function tEvidence() {
  const by = E.gates?.bySource ?? {}, fr = { fail: E.gates?.failed?.total, failWithOnlyShaRef: E.gates?.failed?.onlyLabelEvidence }, er = E.gates?.evidenceRefs ?? {};
  const rows = [['Recorded by a tool', (by['tool:prepush'] ?? 0) + (by['tool:sync'] ?? 0), 'ok'], ['Written afterwards from notes', by.backfill ?? 0, 'none'], ['Recorded by hand', by.hand ?? 0, 'none']];
  const pp = V.items.map((i) => latest(i, 'prepush')).filter(Boolean);
  return `<div class="hgrid"><div class="hcol"><h3>How ${E.gates?.total ?? '?'} gates were recorded</h3><p class="small">Counted on ${esc(E.ref ?? 'origin/develop')} at ${E.generatedAt ? esc(dayTime(E.generatedAt)) : 'an unknown time'} (evidence.json).</p>${rows.map(([n, v]) => `<div class="hrow2"><span>${n}</span><b>${v}</b></div>`).join('')}
  <h3>Evidence behind them</h3><div class="hrow2"><span>Gates with an evidence link</span><b>${er.all ?? '?'}</b></div><div class="hrow2"><span>Link is only a commit id</span><b>${er.labelOnly ?? '?'}</b></div></div>
  <div class="hcol"><h3>Failed gates</h3><div class="hrow2"><span>Failed gates ever recorded</span><b>${fr.fail ?? '?'}</b></div><div class="hrow2"><span>With a reason or log</span><b class="${fr.fail ? 'bad' : ''}">${(fr.fail ?? 0) - (fr.failWithOnlyShaRef ?? 0)}</b></div>
  <h3>Latest tests before push</h3><div class="hrow2"><span>Items whose latest check passed</span><b>${pp.filter((g) => g.result === 'pass').length}</b></div><div class="hrow2"><span>Items whose latest check failed</span><b>${pp.filter((g) => g.result === 'fail').length}</b></div><p class="small">Test coverage and the speed of the local run are not recorded anywhere yet.</p></div></div>`;
}
function tHealth() {
  const w = S.watchdogLastRun;
  const src = [
    ['Work item files', 'ok', `${S.items.length} read`], ['GitHub', V.gh === 'ok' ? 'ok' : 'bad', V.gh === 'ok' ? 'pull requests and runs read' : 'rate limited, numbers show unknown'],
    ['Remote hub', V.hub.ok ? 'ok' : 'bad', V.hub.ok ? 'reachable' : 'does not answer'], ['Local hub', S.hubs.local?.reachable ? 'ok' : 'bad', S.hubs.local?.reachable ? 'reachable' : 'not reachable'],
    ['Watchdog', V.dogMin != null && V.dogMin > 30 ? 'bad' : 'ok', V.dogMin == null ? 'no run found' : `last run ${Math.round(V.dogMin)} min ago, every 10 min`], ['Conductor', V.condMin ? 'bad' : 'blind', V.condMin ? `last run ${V.condMin} min ago, an off-PC check alerts after 2 hours` : 'not built yet, so nothing plans or moves items'], ['Cloud threads', 'blind', 'cannot be seen from this PC'], ['Claude usage ahead of time', 'blind', 'not readable'],
  ];
  const sIc = { ok: ['ok', 'var(--green)'], bad: ['fail', 'var(--red)'], blind: ['unk', 'var(--muted)'] };
  const speeds = V.speed.map(([name, m, limit]) => { if (V.gh !== 'ok') return `<div class="sp"><div class="lbl">${name}</div><div class="num"><span>unknown</span></div></div>`; const scale = limit * 2, over = m.p90 > limit; return `<div class="sp ${over ? 'over' : ''}"><div class="lbl">${name}</div><div class="track" role="img" aria-label="${name}: slowest 1 in 10 ${mins(m.p90)}, limit ${mins(limit)}, typical ${mins(m.median)}"><div class="fill" style="width:${Math.min(100, (m.median / scale) * 100)}%"></div><div class="p90" style="left:${Math.min(99.5, (m.p90 / scale) * 100)}%"></div><div class="lim" style="left:50%"></div></div><div class="num ${over ? 'warn' : ''}"><b>${mins(m.p90)}</b> slowest, limit ${Math.round(limit / 60)} min<br><span>typical ${mins(m.median)}</span></div></div>`; }).join('');
  const dog = w ? Object.entries(w.counts).map(([k, v]) => `<div class="hrow2"><span>${esc({ 'dead-record': 'Old session files, ignored', 'intentional-idle': 'Waiting on purpose', 'healthy-long-run': 'Long run, looks fine', 'task-info': 'Scheduled tasks seen' }[k] ?? k.replace(/-/g, ' '))}</span><b>${v}</b></div>`).join('') : '';
  const prs = V.gh === 'ok' ? S.openPrs.map((p) => `<div class="hrow2"><span>${ext(prUrl(p.number), `#${p.number} ${esc(cut(p.title, 44))}`)}</span><b>${p.draft ? 'draft' : p.checks.total === 0 ? 'no checks' : p.checks.done < p.checks.total ? `${p.checks.done}/${p.checks.total} done` : p.checks.failed ? `${p.checks.failed} failed` : 'passed'}</b></div>`).join('') : '<p class="empty">Open pull requests: unknown, GitHub could not be read.</p>';
  return `<div class="hgrid"><div class="hcol"><h3>Sources and what each cannot see</h3>${src.map(([n, k, d]) => `<div class="srow">${icon(sIc[k][0], '', 16, sIc[k][1])}<span><b>${n}</b> ${esc(d)}</span></div>`).join('')}<h3>Watchdog, last look</h3>${dog || '<p class="empty">No data.</p>'}</div><div class="hcol"><h3>Speed against the limits</h3>${speeds}<h3>Open pull requests</h3>${prs}</div></div>`;
}
function tUsage() {
  const u = V.usage; const bar = (n, v) => v == null ? `<div class="sp"><div class="lbl">${n}</div><div class="num"><span>unknown</span></div></div>` : `<div class="sp ${v >= 90 ? 'over' : ''}"><div class="lbl">${n}</div><div class="track" role="img" aria-label="${n}: ${v}% used"><div class="fill" style="width:${v}%"></div></div><div class="num ${v >= 90 ? 'warn' : ''}"><b>${v}%</b> used</div></div>`;
  const tok = S.ledger.recent.reduce((a, j) => a + (j.tokensOut || 0), 0);
  return `<div class="hgrid"><div class="hcol"><h3>Hub Claude usage (a proxy)</h3>${bar('Last 5 hours', u.five)}${bar('Last 7 days', u.week)}<p class="small">${u.resetIn ? `Resets in ${esc(u.resetIn)} (sample).` : 'The reset time is not recorded, so the board cannot say when waiting jobs start.'}</p></div>
  <div class="hcol"><h3>Hub jobs, latest ${S.ledger.recent.length}</h3><div class="hrow2"><span>Output tokens</span><b>${tok.toLocaleString('en-GB')}</b></div><div class="hrow2"><span>Cost in money</span><b>unknown</b></div><p class="small">Hub cost is estimated from tokens. Claude sessions on this PC record no cost, so cost per verified outcome cannot be computed yet.</p></div></div>`;
}
function tLog() {
  const reqs = REQ.map((r) => `<div class="lg"><span class="t">just now</span><span class="w">You</span><span>${esc(short(r.title, 10))}: ${STATUS[r.status].word}</span></div>`).join('');
  const ev = V.items.flatMap((i) => i.history.map((h) => ({ ...h, item: i.title }))).filter((h) => h.event !== 'initialized').sort((a, b) => (a.at < b.at ? 1 : -1));
  const lim = showAll.log ? ev.length : 12;
  return `<p class="lede">Every run and every request. Real factory events come from the work item files.</p>${reqs}${ev.slice(0, lim).map((h) => `<div class="lg"><span class="t">${ago(h.at)}</span><span class="w">Factory</span><span>${esc(short(h.item, 5))}: ${esc(h.event)}${h.detail && !String(h.detail).startsWith('{') ? ', ' + esc(cut(h.detail, 70)) : ''}</span></div>`).join('') || '<p class="empty">No events yet.</p>'}${moreBtn('log', ev.length, 12)}`;
}

// ---------- drawer ----------
const drawer = $('drawer');
let drawerFor = null, lastFocus = null;
const dClose = `<button type="button" class="x" data-close aria-label="Close this panel">${icon('close', '', 18)}</button>`;
const usageHigh = () => V.usage.week != null && (V.usage.five >= 95 || V.usage.week >= 95);
const guardLine = () => (V.usage.week == null ? '' : usageHigh() ? `<p class="guard warn">${icon('pause', '', 16, 'var(--amber)')}<span>Hub usage (a proxy, not your own quota) is ${V.usage.week}% this week. This waits for the reset, then starts by itself.</span></p>`
  : `<p class="guard">${icon('ok', '', 16, 'var(--green)')}<span>Claude usage is ${V.usage.five}% (5 h) and ${V.usage.week}% (week). This request would start at once.</span></p>`);
const openDrawer = (html, focusSel) => { $('help').open = false; if (drawer.hidden) lastFocus = document.activeElement; drawer.hidden = false; drawer.innerHTML = html; (drawer.querySelector(focusSel || '#dr-title') || drawer).focus(); };
function closeDrawer() { drawer.hidden = true; drawer.innerHTML = ''; drawerFor = null; if (lastFocus && document.contains(lastFocus)) lastFocus.focus(); }

function viewAction(id) {
  const a = ACT[id]; drawerFor = id; const isRun = a.kind === 'run';
  const list = a.list ? `<details class="dl"><summary>${plural(a.list.length, 'item', 'items')} included</summary><ul>${a.list.map((t) => `<li>${esc(t)}</li>`).join('')}</ul></details>` : '';
  openDrawer(`<div class="dh"><h2 id="dr-title" tabindex="-1">${esc(a.title)}</h2>${dClose}</div>
    <p class="kind ${isRun ? 'run' : 'ask'}">${isRun ? icon('play', '', 14) + 'Run: a tool command, safe to run at once' : icon('chat', '', 14) + 'Ask Claude: handed to a Claude session'}</p>
    <p>${esc(a.why)}</p>${list}
    ${isRun ? `<h3>Commands</h3><div class="cmds">${a.cmds.map((c) => cmd(c)).join('')}</div><p class="small">Every run is logged under Activity.</p>`
      : `<h3>What Claude will be told</h3><label class="vh" for="dr-prompt">Request text for Claude</label><textarea id="dr-prompt" rows="9">${esc(a.prompt)}</textarea><p class="small">You can edit this before sending.</p>${guardLine()}`}
    <div class="foot">${isRun ? `<button type="button" class="btn go-run" data-send>${icon('play', '', 13)}Run now</button>` : `<button type="button" class="btn ask" data-send>${icon('chat', '', 14)}${usageHigh() ? 'Send, starts at reset' : 'Send to Claude'}</button><button type="button" class="btn" data-copyprompt>Copy prompt</button>`}<button type="button" class="btn quiet" data-close>Cancel</button></div>
    <p class="proto">Prototype: nothing is sent or run.</p>`);
}
function viewFree(kind = 'question', seed = '') {
  drawerFor = 'free:' + kind;
  const dir = kind === 'direction';
  const opts = ['<option value="">The whole factory</option>', ...V.items.map((i) => `<option value="${esc(i.item)}">${esc(short(i.title, 8))}</option>`)].join('');
  openDrawer(`<div class="dh"><h2 id="dr-title" tabindex="-1">${dir ? 'Tell the factory' : 'Ask Claude'}</h2>${dClose}</div>
    <p class="kind ask">${icon('chat', '', 14)}Will be handed to a Claude session</p>
    ${dir ? '<label for="fa-kind">This is a</label><select id="fa-kind"><option>Direction</option><option>Feedback</option><option>Nudge</option></select>' : `<label for="fa-about">About</label><select id="fa-about">${opts}</select>`}
    <p class="small">${dir ? 'The factory turns this into work items and asks you only what it cannot decide.' : 'Claude can read the factory state, run the safe checks and report back. It changes nothing unless you say so.'}</p>
    <label for="fa-text">${dir ? 'What should the factory do?' : 'What should Claude do?'}</label><textarea id="fa-text" rows="6" placeholder="${dir ? 'For example: build the export screen next, before the charts work.' : 'For example: why is the slowest pull request check so slow?'}">${esc(seed)}</textarea>${guardLine()}
    <div class="foot"><button type="button" class="btn ask" data-sendfree="${kind}">${icon('chat', '', 14)}${usageHigh() ? 'Send, starts at reset' : 'Send'}</button><button type="button" class="btn quiet" data-close>Cancel</button></div>
    <p class="proto">Prototype: nothing is sent or run.</p>`, '#fa-text');
}
function viewApprove(id, done) {
  const it = V.items.find((i) => i.item === id); if (!it) return;
  drawerFor = 'approve:' + id;
  openDrawer(`<div class="dh"><h2 id="dr-title" tabindex="-1">Approve ${esc(short(it.title, 5))}</h2>${dClose}</div>
    ${done ? `<p class="kind ok">${icon('ok', '', 14, 'var(--green)')}Approved.</p><p>The factory now moves it on by itself.</p><p class="proto">Prototype: nothing was written.</p><div class="foot"><button type="button" class="btn quiet" data-close>Close</button></div>` : `<p>Look at the prototype first. Approving records that you accepted this exact build, and the factory carries on. It cannot be undone from here.</p>
    <div class="foot"><button type="button" class="btn ask" data-do-approve="${esc(id)}">Approve</button>${askBtn(itemAct.approve(it), 'Ask what is open')}<button type="button" class="btn quiet" data-close>Cancel</button></div><p class="proto">Prototype: nothing is written.</p>`}`);
}
function viewDecision(answer) {
  drawerFor = 'decision';
  openDrawer(`<div class="dh"><h2 id="dr-title" tabindex="-1">${answer ? 'Claude asks you something' : '5 decisions, about 6 minutes'}</h2>${dClose}</div>
    <p class="kind ask">${icon('need', '', 14)}${answer ? 'A Claude request needs your answer' : 'A decision round is waiting for you'}</p>
    <p>${answer ? 'Claude stopped and asks which branch to use. Its question and the answer options appear on the same decision page as every other question.' : 'Only you can decide these. Each has a recommended answer. Answering opens the shared decision page, the same one used for every round.'}</p>${answer ? '' : '<ol class="qs"><li>May Claude run live checks itself?</li><li>How should Claude jobs be run and paid for?</li><li>How far may the factory go without asking you?</li><li>When may the factory interrupt you?</li><li>How much Claude usage may the factory spend?</li></ol>'}
    <div class="out"><p>The decision page opens here in your browser. Your answers are saved with the round, and the factory carries on by itself.</p></div>
    <div class="foot">${answer ? '<button type="button" class="btn ask" disabled>Open the decision page</button>' : '<a class="btn ask" href="factory-decisions-round.html" target="_blank" rel="noopener">Open the decision page</a>'}<button type="button" class="btn quiet" data-close>Close</button></div>
    ${answer ? '<p class="proto">Prototype: this sample question has no page.</p>' : '<p class="small">Opens the saved round next to this file: factory-decisions-round.html.</p>'}`);
}
function viewItem(id) {
  const it = V.items.find((i) => i.item === id); if (!it) return;
  drawerFor = 'item:' + id;
  const steps = S.stageOrder.map((s) => `<li class="${s === it.stage ? 'now' : ''}" title="${STAGE_HELP[s]}">${dotSvg(dotKind(it.stages[s]), 12)}<span>${STAGE_NAME[s]}</span></li>`).join('');
  const reason = V.failReason && V.failReason.item === it.item ? V.failReason : null;
  const gates = S.stageOrder.flatMap((s) => (S.requiredGates[s] ?? []).map((gn) => { const st = it.stages[s]; if (st === 'skipped' || st === 'not-needed') return `<div class="gate"><span class="st">${dotSvg('skipped')}</span><span>${STAGE_NAME[s]}: ${gateText(gn)} <i class="gk">${GATE_KIND[gn] ?? ''}</i></span><span class="w">${st === 'skipped' ? 'Skipped' : 'Not needed'}</span></div>`;
    const g = latest(it, gn); const failed = g?.result === 'fail';
    const ev = g?.rev ? ext(commitUrl(g.rev), `commit ${g.rev.slice(0, 7)}`) : g ? 'no evidence link' : '';
    return `<div class="gate"><span class="st">${failed ? dotSvg('failed') : dotSvg(g ? 'passed' : 'pending')}</span><span>${STAGE_NAME[s]}: ${gateText(gn)} <i class="gk">${GATE_KIND[gn] ?? ''}</i></span><span class="w">${g ? (g.result === 'pass' ? 'Passed' : g.result === 'fail' ? 'Failed' : g.result) + ' · ' + who(g) + ', ' + ago(g.at) + (ev ? ' · ' + ev : '') : 'Not recorded'}</span></div>`; })).join('');
  const prLine = it.links?.pr ? `${ext(prUrl(it.links.pr), 'PR ' + it.links.pr)}: ${it.pr?.state === 'MERGED' ? 'merged ' + (it.pr.mergedAt ? day(it.pr.mergedAt) : '') : it.pr?.state === 'OPEN' ? 'open' : V.gh === 'ok' ? 'state unknown' : 'unknown, GitHub could not be read'}${V.gh === 'ok' && it.pr?.state === 'MERGED' && !latest(it, 'ci-green') ? '. No CI result is on file.' : ''}` : 'No pull request linked.';
  const fail = it.g === 'fail' || it.g === 'mopen' ? (reason ? `<div class="out reason"><p><b>Why it failed</b> (sample)</p><p>${esc(reason.step)}</p><pre>${esc(reason.log.join('\n'))}</pre></div>` : `<p><b>Why it failed:</b> not recorded. The factory kept only the commit${latest(it, 'prepush')?.rev ? ' ' + code(latest(it, 'prepush').rev.slice(0, 7)) : ''}.</p>`) : '';
  const next = { wait: it.blockers.length ? 'Waits for your live test. Nothing moves it until you record it.' : 'Waits for your approval of the prototype.', fail: 'Waits for a person. Nothing retries the failed check by itself yet.', mopen: 'Already merged. Its pre-push check failed or was never recorded. Nothing re-checks it by itself yet.', done: 'All checks passed. Nothing moves it on by itself yet; a person runs the advance command.', work: 'Checks are open. Nothing runs them by itself yet.' }[it.g];
  const btns = it.g === 'wait' ? (it.blockers.length ? helpBtn(itemAct.live(it)) : helpBtn(itemAct.approve(it))) : it.g === 'fail' || it.g === 'mopen' ? askBtn(itemAct.why(it, reason), 'Ask Claude to look into it') : it.g === 'done' ? (it.pr?.state === 'MERGED' ? runBtn(itemAct.ci(it), 'Record the merge') + ' ' : '') + runBtn(itemAct.advance(it), 'Advance it') : runBtn(itemAct.missing(it), 'Show what is missing') + ' ' + askBtn(itemAct.finish(it), 'Ask Claude to finish them');
  const notes = [...it.blockers.map((b) => `<p><b>Blocked since ${day(b.since)}:</b> ${esc(b.text)}</p>`), it.handoff ? `<p><b>Last note:</b> ${esc(cut(it.handoff.summary, 260))}</p>` : ''].join('');
  openDrawer(`<div class="dh"><h2 id="dr-title" tabindex="-1">${esc(it.title)}</h2>${dClose}</div>
    <ol class="story-steps" aria-label="Where it is">${steps}</ol>
    <h3>Gates</h3><p class="small">Observed: the factory reads it itself. Attested: a Claude job vouches for it. Owner: only you.</p><div class="gates">${gates}</div>
    ${fail}
    <h3>Pull request and checks</h3><p>${prLine}</p>
    <h3>Delegated jobs</h3><p class="unk">Unknown. Hub jobs carry no work item yet, so none of the ${E.hub?.autoRows ?? '?'} recorded jobs can be tied to this one.</p>
    <h3>What happens next</h3><p>${next}</p>
    <div class="foot">${btns}</div>
    ${notes ? `<details class="orig"><summary>Original notes</summary>${notes}</details>` : ''}
    <p class="slug">${esc(it.item)}${it.links?.branch ? ' · ' + esc(it.links.branch) : ''}</p>`);
}
function viewJob(id) {
  const j = S.ledger.recent.find((x) => x.id === id); if (!j) return;
  drawerFor = 'job:' + id;
  openDrawer(`<div class="dh"><h2 id="dr-title" tabindex="-1">Hub job ${esc(j.id.replace('hub-remote-', '#'))}</h2>${dClose}</div>
    <div class="kvs"><div><span>Lane</span><b>${esc(j.lane)}</b></div><div><span>Model</span><b>${esc(j.model ?? 'unknown')}</b></div><div><span>Started</span><b>${esc(dayTime(j.at))}, ${ago(j.at)}</b></div><div><span>Took</span><b>${mins(j.seconds)}</b></div><div><span>Output tokens</span><b>${j.tokensOut == null ? 'unknown' : j.tokensOut.toLocaleString('en-GB')}</b></div><div><span>Result</span><b>${OUTCOME_WORD[j.outcome] ?? j.outcome}</b></div></div>
    <h3>Work item</h3><p class="unk">Unknown. The ledger keeps no link from a job to a work item.</p>
    <h3>What it did</h3><p class="unk">Not recorded. The ledger keeps the job number only, not a summary or the patch.</p>
    <div class="foot">${j.outcome === 'accepted' ? '' : askBtn(itemAct.job(j), 'Ask Claude to check it')}</div>`);
}
function viewProof(name) {
  const r = V.proof.find((x) => x.n === name); if (!r) return;
  drawerFor = 'proof';
  const st = { ok: 'On target', miss: 'Target missed', unknown: 'Unknown', none: 'No target yet' }[r.st];
  openDrawer(`<div class="dh"><h2 id="dr-title" tabindex="-1">${esc(r.n)}</h2>${dClose}</div>
    <div class="kvs"><div><span>Today</span><b>${esc(r.today)}</b></div><div><span>Target</span><b>${esc(r.target === 'spec' ? 'set in the spec' : r.target)}</b></div><div><span>Status</span><b>${st}</b></div></div>
    <p>${esc(r.note)}</p>${(() => { const m = { 'PR check, slowest': /PR check is slow/, 'Merged with open checks': /merged change/, 'Hub jobs waiting': /Accept/, 'Failure reasons': /Find why d+ check/ }[r.n]; const c = m && V.can.find((x) => m.test(x.title)); return c ? `<div class="foot">${actBtn(c.act)}</div>` : r.n === 'Stuck items' ? '<div class="foot"><button type="button" class="btn" data-go="stuck">Show the stuck items</button></div>' : ''; })()}<p class="small">Source: ${esc(r.src || 'factory snapshot')}. As of ${esc(dayTime(S.capturedAt))}.</p><p class="small">Only one snapshot exists, so there is a single point and no trend.</p>`);
}
function viewStuck() {
  drawerFor = 'stuck';
  const li = (it) => `<li>${rowBtn(it)}</li>`;
  openDrawer(`<div class="dh"><h2 id="dr-title" tabindex="-1">Stuck or unhealthy</h2>${dClose}</div>
    ${V.problems.length ? `<h3>Unhealthy</h3><ul class="plain">${V.problems.map((p) => `<li>${esc(p)}</li>`).join('')}</ul>` : ''}
    ${V.mopenItems.length ? `<h3>Merged, checks open, ${V.mopenItems.length}</h3><ul class="plain">${V.mopenItems.map(li).join('')}</ul>` : ''}
    ${V.fail.length ? `<h3>Failing, ${V.fail.length}</h3><ul class="plain">${V.fail.map(li).join('')}</ul>` : ''}
    ${V.stuckList.length ? `<h3>Finished, not moved on, ${V.stuckList.length}</h3><ul class="plain">${V.stuckList.map(li).join('')}</ul>` : ''}
    ${!V.problems.length && !V.fail.length && !V.stuckList.length && !V.mopenItems.length ? '<p>Nothing is stuck.</p>' : ''}
    <div class="foot col">${V.can.slice(0, 2).map((c) => `<span class="lblbtn"><span>${esc(c.title)}</span>${actBtn(c.act)}</span>`).join('')}</div>`);
}

const PREVIEW_ORDER = { ask: ['waiting', 'queued', 'working', 'needs', 'done', 'failed'], run: ['working', 'done', 'failed'] };
const OUTCOME = {
  waiting: () => `<p>${V.usage.week != null ? `Usage is ${V.usage.week}% for the week.` : ''} The request starts by itself when your Claude limit resets. ${V.usage.resetIn ? `Sample reset time: ${V.usage.resetIn}.` : 'The factory does not record that time yet, so it cannot be shown.'} You do not need to do anything.</p>`,
  queued: () => '<p>The request file is saved. The next free Claude session picks it up.</p>',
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
function send(act, titleOverride, promptOverride, kindOverride) {
  const a = act ? ACT[act] : null; const kind = a ? a.kind : 'ask';
  const id = `r${++reqSeq}`;
  const r = { act, id, kind, title: titleOverride ?? a.title, prompt: promptOverride ?? a?.prompt, status: kind === 'run' ? 'working' : usageHigh() ? 'waiting' : 'queued', file: `req-${new Date(NOW).toISOString().slice(0, 10)}-${String(reqSeq).padStart(3, '0')}.json` };
  REQ.unshift(r); render(); viewReq(id);
}

// ---------- events ----------
function render() { V = build(scn); renderTop(); renderDesk(); renderFloor(); renderProof(); renderTabs(); }
const scnSel = $('scn');
scnSel.innerHTML = SCN.map(([k, n]) => `<option value="${k}">${n}</option>`).join('');
scnSel.addEventListener('change', () => { scn = scnSel.value; stageSel = null; Object.keys(showAll).forEach((k) => delete showAll[k]); render(); });
document.addEventListener('submit', (e) => { if (e.target.id === 'tell') { e.preventDefault(); const v = $('tell-t').value.trim(); if (!v) { $('tell-t').setAttribute('aria-invalid', 'true'); $('tell-t').placeholder = 'Write something first.'; $('tell-t').focus(); return; } viewFree('direction', v); } });
document.addEventListener('click', (e) => {
  const t = e.target;
  const cp = t.closest('.copy');
  if (cp) { navigator.clipboard?.writeText(cp.dataset.copy).catch(() => {}); cp.textContent = 'Copied'; setTimeout(() => (cp.textContent = 'Copy'), 1500); e.stopPropagation(); return; }
  if (t.closest('[data-close]')) return closeDrawer();
  const sc = t.closest('[data-scn]'); if (sc) { scn = sc.dataset.scn; scnSel.value = scn; render(); return; }
  const ab = t.closest('[data-act]'); if (ab) return viewAction(ab.dataset.act);
  if (t.closest('#free-ask') || t.closest('[data-follow]')) return viewFree('question');
  const rq = t.closest('[data-req]'); if (rq) return viewReq(rq.dataset.req);
  if (t.closest('[data-decision]')) return viewDecision(false);
  if (t.closest('[data-answer]')) return viewDecision(true);
  const ap = t.closest('[data-approve]'); if (ap) return viewApprove(ap.dataset.approve);
  const dap = t.closest('[data-do-approve]'); if (dap) { APPROVED.add(dap.dataset.doApprove); render(); return viewApprove(dap.dataset.doApprove, true); }
  const itn = t.closest('[data-item]'); if (itn) return viewItem(itn.dataset.item);
  const jb = t.closest('[data-job]'); if (jb) return viewJob(jb.dataset.job);
  const pf = t.closest('[data-proof]'); if (pf) return viewProof(pf.dataset.proof);
  const st = t.closest('[data-stage]'); if (st) { stageSel = stageSel === st.dataset.stage ? null : st.dataset.stage; delete showAll.stage; return renderFloor(); }
  const al = t.closest('[data-all]'); if (al) { showAll[al.dataset.all] = !showAll[al.dataset.all]; return al.dataset.all === 'log' ? renderTabs() : render(); }
  const tb = t.closest('[data-tab]'); if (tb) { tab = tab === tb.dataset.tab ? null : tb.dataset.tab; return renderTabs(); }
  const vg = t.closest('[data-go]'); if (vg) { const g = vg.dataset.go; if (g === 'stuck') return viewStuck(); if (g === 'proof') { showAll.proof = true; renderProof(); } const el = document.querySelector(`.zone.${g}`); el.scrollIntoView({ block: 'start' }); el.classList.remove('flash'); void el.offsetWidth; el.classList.add('flash'); return; }
  if (t.closest('[data-send]')) { const a = ACT[drawerFor]; const p = $('dr-prompt'); if (p) a.prompt = p.value; return send(drawerFor); }
  const sf = t.closest('[data-sendfree]');
  if (sf) {
    const dir = sf.dataset.sendfree === 'direction';
    const text = $('fa-text').value.trim();
    if (!text) { $('fa-text').setAttribute('aria-invalid', 'true'); $('fa-text').placeholder = 'Write something first.'; $('fa-text').focus(); return; }
    if (dir) return send(null, `Tell the factory: ${cut(text, 40)}`, `${$('fa-kind').value}: ${text}\n${TAIL}`);
    const it = V.items.find((i) => i.item === $('fa-about').value);
    return send(null, cut(text, 48), `${text}\n${it ? itemLine(it) : 'About: the whole factory.'} ${TAIL}`);
  }
  if (t.closest('[data-copyprompt]')) { const b = t.closest('[data-copyprompt]'); navigator.clipboard?.writeText($('dr-prompt').value).catch(() => {}); b.textContent = 'Copied'; setTimeout(() => (b.textContent = 'Copy prompt'), 1500); return; }
  const pv = t.closest('[data-pv]'); if (pv) { REQ.find((x) => x.id === drawerFor).status = pv.dataset.pv; render(); return viewReq(drawerFor); }
  if (t.closest('[data-cancel]')) { const i = REQ.findIndex((x) => x.id === drawerFor); if (i >= 0) REQ.splice(i, 1); render(); return closeDrawer(); }
  if (t.closest('[data-retry]')) { const r = REQ.find((x) => x.id === drawerFor); r.status = r.kind === 'run' ? 'working' : usageHigh() ? 'waiting' : 'queued'; render(); return viewReq(drawerFor); }
  if (t.closest('[data-whyfail]')) { const r = REQ.find((x) => x.id === drawerFor); return send(null, `Why did "${short(r.title, 5)}" fail?`, `The request "${r.title}" failed. Read its request file and its output, then tell me the cause and what to do next. ${TAIL}`); }
});
document.addEventListener('keydown', (e) => {
  if (e.key === 'Escape' && !drawer.hidden) closeDrawer();
  if ((e.key === 'Enter' || e.key === ' ') && e.target.matches?.('.rowmain[data-item]')) { e.preventDefault(); viewItem(e.target.dataset.item); }
  if (e.target.matches?.('[role=tab]')) { const ks = TABS.map((x) => x[0]); const i = ks.indexOf(e.target.dataset.tab); const d = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0; if (d) { tab = ks[(i + d + ks.length) % ks.length]; renderTabs(); $('t-' + tab).focus(); } }
});
render();
})();
