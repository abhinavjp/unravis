// core.js: data, truth derivation, the single store, and the model. Concatenated by build.mjs with views.js and app.js into one script.
const S = window.__SNAPSHOT__;
const E = window.__EVIDENCE__ || {};
const R = window.__REPO__ || {};
const B = window.__BUILD__ || null;
const NOW = Date.parse(S.capturedAt);
const $ = (id) => document.getElementById(id);
const esc = (s) => String(s ?? '').replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;
const cut = (s, n) => (s.length > n ? s.slice(0, n - 1).trimEnd() + '…' : s);
const short = (t, n = 7) => { const w = String(t).split(/\s+/); return w.length > n ? w.slice(0, n).join(' ').replace(/[,:;.-]+$/, '') + '…' : t; };
const mins = (sec) => (sec == null ? 'unknown' : sec < 90 ? `${Math.round(sec)} s` : `${Math.round(sec / 60)} min`);
const agoMin = (iso) => (NOW - Date.parse(iso)) / 60000;
const ago = (iso) => {
  const d = (NOW - Date.parse(iso)) / 1000;
  if (!isFinite(d)) return '';
  if (d < 0) return 'after capture';
  if (d < 3600) return `${Math.max(1, Math.round(d / 60))} min before capture`;
  if (d < 86400) return `${Math.round(d / 3600)} h before capture`;
  return `${Math.round(d / 86400)} d before capture`;
};
const dayTime = (iso) => new Date(iso).toLocaleString('en-GB', { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit', hour12: false, timeZone: 'UTC' }).replace(',', '') + ' UTC';
const day = (iso) => new Date(iso).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', timeZone: 'UTC' });
const num = (n) => (n == null ? 'unknown' : Number(n).toLocaleString('en-GB'));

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
const ORDER = S.stageOrder;
const prUrl = (n) => `https://github.com/${S.repo}/pull/${n}`;
const commitUrl = (sha) => `https://github.com/${S.repo}/commit/${sha}`;

// ---------- icons ----------
const I = {
  ok: '<circle cx="12" cy="12" r="9"/><path d="M8 12.5l3 3 5-6"/>',
  need: '<path d="M6 21V4"/><path d="M6 4h12l-3 4.5L18 13H6"/>',
  fail: '<path d="M12 3.5L22 20H2z"/><path d="M12 10v4.5"/><path d="M12 17.4v.2"/>',
  run: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3.5 2"/>',
  idle: '<circle cx="12" cy="12" r="9" stroke-dasharray="3 3"/>',
  pause: '<circle cx="12" cy="12" r="9"/><path d="M10 8.5v7M14 8.5v7"/>',
  unk: '<circle cx="12" cy="12" r="9"/><path d="M9.5 9.5a2.5 2.5 0 015 .5c0 1.7-2.5 2-2.5 3.5"/><path d="M12 17v.2"/>',
  chev: '<path d="M9 6l6 6-6 6"/>',
  play: '<path d="M8 5.5v13l10-6.5z"/>',
  chat: '<path d="M4 5.5h16v10H12l-4.5 4v-4H4z"/>',
  close: '<path d="M6 6l12 12M18 6L6 18"/>',
  link: '<path d="M7 17L17 7M9 7h8v8"/>',
  stale: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5h5"/>',
  wifi: '<path d="M3 9a14 14 0 0118 0M6 12.5a9.5 9.5 0 0112 0M9 16a5 5 0 016 0"/><path d="M4 4l16 16"/>',
  eye: '<path d="M2 12s4-6.5 10-6.5S22 12 22 12s-4 6.5-10 6.5S2 12 2 12z"/><circle cx="12" cy="12" r="2.5"/>',
};
const icon = (k, cls = '', size = 16, color = 'currentColor') =>
  `<svg class="${cls}" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="${color}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${I[k]}</svg>`;
const dotSvg = (k, size = 12) => {
  const c = size / 2;
  if (k === 'passed') return `<svg width="${size}" height="${size}" viewBox="0 0 ${size} ${size}" aria-hidden="true"><circle cx="${c}" cy="${c}" r="${c - 1}" fill="var(--green)"/></svg>`;
  if (k === 'active') return `<svg width="${size}" height="${size}" viewBox="0 0 ${size} ${size}" aria-hidden="true"><circle cx="${c}" cy="${c}" r="${c - 1}" fill="none" stroke="var(--blue)" stroke-width="2"/><circle cx="${c}" cy="${c}" r="${Math.max(1.5, c - 3.2)}" fill="var(--blue)"/></svg>`;
  if (k === 'skipped') return `<svg width="${size}" height="${size}" viewBox="0 0 ${size} ${size}" aria-hidden="true"><path d="M2 ${c}h${size - 4}" stroke="var(--muted)" stroke-width="2" stroke-linecap="round"/></svg>`;
  if (k === 'failed') return `<svg width="${size}" height="${size}" viewBox="0 0 ${size} ${size}" aria-hidden="true"><path d="M${c} 1.5l${c - 1} ${size - 3}H1.5z" fill="var(--red)"/></svg>`;
  return `<svg width="${size}" height="${size}" viewBox="0 0 ${size} ${size}" aria-hidden="true"><circle cx="${c}" cy="${c}" r="${c - 1.25}" fill="none" stroke="var(--muted)" stroke-width="1.5"/></svg>`;
};
const dotKind = (st) => (st === 'passed' ? 'passed' : st === 'active' ? 'active' : st === 'skipped' || st === 'not-needed' ? 'skipped' : 'pending');

// ---------- the single store: an append-only event log, saved in this browser only ----------
const KEY = 'unravis-factory-prototype-v4';
let LS_OK = true;
const loadStore = () => { try { const v = JSON.parse(localStorage.getItem(KEY)); if (v && v.v === 1 && Array.isArray(v.events)) return v; } catch { LS_OK = false; } return { v: 1, events: [], seq: 0 }; };
const store = loadStore();
const saveStore = () => { try { localStorage.setItem(KEY, JSON.stringify(store)); } catch { LS_OK = false; } };
// commit(event): the only way anything changes. Every counter on every page is derived from build(scenario) plus this log.
function commit(ev) {
  const e = { id: `e${++store.seq}`, at: new Date().toISOString(), ...ev };
  store.events.push(e);
  saveStore();
  if (typeof window.__render === 'function') window.__render();
  return e;
}
function resetStore() { store.events = []; store.seq = 0; saveStore(); if (typeof window.__render === 'function') window.__render(); }
const evs = (type) => store.events.filter((e) => e.type === type);

// ---------- items and truth ----------
const EM = new Map((E.items?.merged ?? []).map((m) => [m.item, m]));
function fromState(s) {
  const gates = Object.entries(s.stages).flatMap(([stage, v]) => v.gates.map((g) => ({ stage, name: g.name, result: g.result, at: g.at, note: g.note ?? '', rev: g.rev ?? null, evidence: g.evidence ?? [] })));
  return {
    item: s.item, title: s.title, stage: s.stage, stages: Object.fromEntries(Object.entries(s.stages).map(([k, v]) => [k, v.status])), links: s.links ?? {},
    blockers: s.blockers.filter((b) => !b.resolvedAt).map((b) => ({ id: b.id, text: b.text, since: b.since })), gates, handoff: s.handoff ? { summary: s.handoff.summary, next: s.handoff.next } : null,
    lastEventAt: s.history.at(-1)?.at ?? null, history: s.history.map((h) => ({ at: h.at, event: h.event, stage: h.stage, detail: String(h.detail ?? '').slice(0, 140) })), decisions: s.decisions ?? [], fromRepo: true,
  };
}
const GE = R.gateEvidence ?? {};
const BASE_ITEMS = (() => {
  const list = S.items.map((i) => ({ ...i, gates: i.gates.map((g) => ({ ...g, evidence: GE[`${i.item}|${g.name}|${g.at}`] ?? null })), fromRepo: false }));
  if (R.factoryComplete) list.push({ ...fromState(R.factoryComplete), readAt: R.readAt });
  const fc = list.find((i) => i.item === 'factory-complete');
  const abs = fc?.gates.map((g) => /absorbs ([a-z0-9-]+)/.exec(g.note)?.[1]).find(Boolean);
  list.forEach((i) => { if (abs && i.item === abs) i.absorbedBy = 'factory-complete'; if (EM.has(i.item) || (i.links?.pr && S.prState[i.links.pr]?.state === 'MERGED')) i.merged = true; i.pr = i.links?.pr ? S.prState[i.links.pr] ?? null : null; });
  return list;
})();
const latestRec = (it, name) => it.gates.filter((g) => g.name === name).sort((a, b) => (a.at < b.at ? 1 : -1))[0] ?? null;

// evidence kind of one gate record: what a reader can open
function evidenceOf(g) {
  if (!g) return { kind: 'none', text: 'no record', href: null };
  if (g.sample) return { kind: 'report', text: 'sample report', href: null };
  if (g.synthetic) return { kind: 'record', text: 'approval record in this browser', href: null };
  const refs = g.evidence;
  if (refs == null) return g.rev ? { kind: 'label', text: `label only: commit ${g.rev.slice(0, 7)}`, href: null } : { kind: 'none', text: 'no evidence reference', href: null };
  if (!refs.length) return { kind: 'none', text: 'no evidence reference', href: null };
  const file = refs.find((r) => !/^(prepush|completeness):/.test(r) && (R.fileExists ?? {})[r]);
  if (file) return { kind: /\.json$/.test(file) ? 'report' : 'file', text: file, href: `../../../${file}` };
  const missing = refs.find((r) => !/^(prepush|completeness):/.test(r));
  if (missing) return { kind: 'missing', text: `${missing} (file not found)`, href: null };
  return { kind: 'label', text: `label only: ${refs[0]}`, href: null };
}
const EV_RESOLVES = (k) => ['file', 'report', 'log', 'screenshot', 'record'].includes(k);

// one required-gate row per gate of every stage that applies to the item
function gateRows(it, approvals) {
  const cur = ORDER.indexOf(it.stage);
  const all = it.gates.concat(approvals?.[it.item] ? [approvals[it.item]] : []);
  const withSv = (name, stage) => (it.sv ? { stage, name, result: 'pass', at: it.svAt, rev: it.head, note: 'sample', evidence: [], sample: true } : null);
  const recs = (n) => all.filter((g) => g.name === n).sort((a, b) => (a.at < b.at ? 1 : -1))[0] ?? null;
  const newest = all.filter((g) => g.rev).sort((a, b) => (a.at < b.at ? 1 : -1))[0]?.rev ?? null;
  const rows = [];
  for (const stage of ORDER) {
    const st = it.stages[stage];
    if (st === 'skipped' || st === 'not-needed') continue;
    for (const name of S.requiredGates[stage] ?? []) {
      const rec = withSv(name, stage) ?? recs(name);
      const reached = ORDER.indexOf(stage) <= cur || it.merged;
      let state = rec ? (rec.result === 'pass' ? 'pass' : rec.result === 'fail' ? 'fail' : 'open') : reached ? 'open' : 'later';
      let revState = 'no revision';
      if (rec?.rev) revState = it.head ? (rec.rev === it.head ? 'current' : 'older revision') : rec.rev === newest ? 'latest recorded' : 'older than latest recorded';
      const ev = evidenceOf(rec);
      rows.push({ stage, name, kind: GATE_KIND[name] ?? '', state, rec, rev: rec?.rev ?? null, revState, ev, at: rec?.at ?? null, sample: !!rec?.sample });
    }
  }
  return rows;
}
const truthWords = {
  verified: 'Verified', 'merged-unverified': 'Merged, not verified', failing: 'Failing', 'waiting-you': 'Needs you', 'in-progress': 'In progress', stale: 'Stale', absorbed: 'Absorbed',
};
function derive(it, approvals, changes) {
  const rows = gateRows(it, approvals);
  const unmet = rows.filter((r) => r.state === 'fail' || r.state === 'open' || (it.merged && r.state === 'later'));
  const failed = rows.filter((r) => r.state === 'fail');
  const staleRows = rows.filter((r) => r.state === 'pass' && /older/.test(r.revState));
  const apNeed = it.stage === 'prototype' && rows.some((r) => r.name === 'owner-approved' && r.state === 'open') && !changes?.[it.item];
  let truth, line, why = '';
  const noHead = !it.head;
  if (it.absorbedBy) { truth = 'absorbed'; line = `Absorbed by ${it.absorbedBy}`; }
  else if (it.merged) {
    const verified = !noHead && unmet.length === 0 && rows.length > 0 && rows.every((r) => /current/.test(r.revState) && EV_RESOLVES(r.ev.kind));
    if (verified) { truth = 'verified'; line = `Verified: all ${rows.length} gates passed on the merged revision`; }
    else {
      truth = 'merged-unverified';
      const reasons = [];
      if (unmet.length) reasons.push(`${unmet.length} of ${rows.length} gates unmet${failed.length ? `, ${failed.length} failed` : ''}`);
      if (noHead) why = 'The factory does not record the head or merge revision of a PR yet (spec W2), so no gate can be proven to match it, and no merged item can be called verified.';
      if (noHead && !unmet.length) reasons.push('head revision not captured');
      else if (!noHead && !unmet.length) reasons.push('evidence does not open');
      line = `Merged, ${reasons.join(', ')}`;
    }
  } else if (it.blockers.length || apNeed) { truth = 'waiting-you'; line = it.blockers.length ? it.blockers[0].text.replace(/\b[A-Z]{2,}-\d+\b/, '').replace(/^\s*owner live run/i, 'Your live test').replace(/\s+/g, ' ').trim().replace(/ pending$/, ', waiting for you') : 'Needs your approval of the prototype'; }
  else if (failed.length) { truth = 'failing'; line = `Failing: ${failed.map((r) => gateText(r.name)).join(', ')}`; }
  else if (staleRows.length) { truth = 'stale'; line = `Stale: ${gateText(staleRows[0].name)} passed on an older revision`; }
  else { truth = 'in-progress'; const open = unmet.filter((r) => r.state === 'open'); line = open.length ? `In progress, open: ${open.slice(0, 3).map((r) => gateText(r.name)).join(', ')}${open.length > 3 ? ` and ${open.length - 3} more` : ''}` : 'In progress'; }
  if (changes?.[it.item] && !it.merged) line = `Changes requested: ${cut(changes[it.item], 60)}`;
  return { ...it, rows, unmet, failed, truth, line, why, apNeed };
}

// ---------- scenarios: prototype-only previews ----------
const SCN = [
  ['real', 'Real now'], ['healthy', 'Healthy'], ['needs', 'Needs you'], ['gate', 'Gate failed'], ['limit', 'Usage limited'], ['hub', 'Hub down'], ['source', 'Source unreadable'],
  ['dog', 'Watchdog silent'], ['answer', 'Claude asks'], ['merged', 'Merged with open gates'], ['advisory', 'Optional check red'], ['cloud', 'Cloud blind'], ['several', 'Several problems'], ['first', 'First run'],
  ['loading', 'Loading'], ['disconnected', 'Disconnected'], ['recovery', 'Recovery underway'], ['conductor', 'Conductor on (spec preview)'],
];
const SCN_NOTE = {
  healthy: 'every item handled and verified, nothing waiting. All numbers invented.', needs: 'a decision round is added to your desk. The round is invented.',
  gate: 'one failing gate with a recorded reason. Today the factory stores only the commit; recording the reason is spec W1.',
  limit: 'the hub lanes read 100%. The dispatcher (not built, spec W8) would hold requests above the reserve line. The reset time is not recorded, so none is shown.',
  hub: 'the Runner Hub does not answer.', source: 'GitHub refuses the request (rate limit).', dog: 'the watchdog has not run for 42 min.',
  answer: 'a Claude request waits for your answer. The question is invented.', merged: 'highlights what is already true in the real data: merged items with unmet gates.', cloud: 'this PC cannot see work done in cloud threads, so it is not counted.',
  several: 'four problems at once, worst first.', advisory: 'an optional workflow has been red for days and blocks nothing.', first: 'a brand new factory with no work items.',
  loading: 'the first read of the factory is still running. Nothing is known yet, so no number is shown.', disconnected: 'the local server does not answer. Everything shown is the last capture; actions are switched off.',
  recovery: 'the watchdog is restarting a stopped part. Rows are invented.', conductor: 'what the finished conductor (spec W3, not built) would show after one pass. Every row and counter is invented.',
};

// ---------- the model: everything on screen derives from here ----------
let ACTSEQ = 0;
const ACT = {};
function act(key, a) { const id = `act-${key}`; ACT[id] = { id, ...a }; ACTSEQ++; return id; }
const TAIL = 'Show me every command you ran and what it printed. Stop and ask me before anything you cannot undo.';
const itemLine = (it) => `Work item ${it.item} (${it.title}) is at the ${STAGE_NAME[it.stage]} stage${it.unmet?.length ? ', open: ' + it.unmet.map((r) => gateText(r.name)).join(', ') : ''}.`;
const jobId = (j) => j.replace('hub-remote-', '');

function model(sc, pv) {
  const approvals = {}, changes = {};
  evs('approve').forEach((e) => { approvals[e.item] = { stage: 'prototype', name: 'owner-approved', result: 'pass', at: e.at, rev: e.hash, note: 'approved in this prototype', evidence: [], synthetic: true }; delete changes[e.item]; });
  evs('changes').forEach((e) => { changes[e.item] = e.reason; delete approvals[e.item]; });
  const sample = sc !== 'real';
  const F = { sc, sample, approvals, changes, usage: { five: S.factoryStatus?.usage?.fiveHourPct ?? null, week: S.factoryStatus?.usage?.sevenDayPct ?? null } };
  F.loading = sc === 'loading'; F.disconnected = sc === 'disconnected'; F.recovering = sc === 'recovery'; F.conductorOn = sc === 'conductor'; F.firstRun = sc === 'first';
  const hubs = Object.values(S.hubs);
  F.hub = { ok: hubs.some((h) => h.reachable), waiting: S.ledger.byOutcome.unreviewed ?? 0, running: hubs.reduce((a, h) => a + (h.reachable ? h.runningNow.length : 0), 0) };
  F.gh = S.sourceStatus?.gh ?? 'ok';
  F.dogMin = S.watchdogLastRun ? agoMin(S.watchdogLastRun.at) : null;
  F.condMin = null;
  if (sc === 'limit' || sc === 'several') F.usage = { five: 100, week: 100 };
  if (sc === 'hub' || sc === 'several') F.hub = { ok: false, waiting: null, running: null };
  if (sc === 'source') F.gh = 'error';
  if (sc === 'dog' || sc === 'several') F.dogMin = 42;
  // items
  let base = BASE_ITEMS.map((i) => ({ ...i }));
  if (F.firstRun) base = [];
  const pre = base.map((i) => derive(i, approvals, changes)).filter((i) => i.merged && !i.absorbedBy);
  if (sc === 'healthy' || sc === 'conductor') {
    const movable = new Set(E.items?.atImplementWithAllGatesMetAndNoBlocker ?? []);
    let k = 0;
    base.forEach((i) => {
      if (!i.merged || i.absorbedBy) return;
      const ok = sc === 'healthy' ? true : movable.has(i.item) || k++ % 3 !== 0;
      if (ok) { i.sv = true; i.head = 'a5a5a5a'; i.svAt = S.capturedAt; }
    });
    if (sc === 'healthy') base.forEach((i) => { if (!i.merged) { i.blockers = []; } });
  }
  F.items = base.map((i) => derive(i, approvals, changes));
  if (sc === 'healthy') F.items.forEach((i) => { if (i.truth === 'waiting-you') { i.truth = 'in-progress'; i.line = 'In progress (sample)'; i.apNeed = false; } });
  if (sc === 'gate') {
    const f = F.items.find((i) => i.truth === 'in-progress' && i.item !== 'factory-board' && !i.absorbedBy && i.stage === 'implement') ?? F.items[0];
    if (f) { f.truth = 'failing'; f.line = 'Failing: tests before push (sample)'; f.sampleFail = true; F.failReason = { item: f.item, step: 'Implement: tests before push', klass: 'assertion', log: ['--- FAIL: TestRoutes (0.41s)', 'routes_test.go:88: want 200, got 500'], at: S.capturedAt }; }
  }
  F.byId = Object.fromEntries(F.items.map((i) => [i.item, i]));
  const it = F.items;
  F.merged = it.filter((i) => i.merged && !i.absorbedBy);
  F.verified = F.merged.filter((i) => i.truth === 'verified');
  F.mergedUnv = it.filter((i) => i.truth === 'merged-unverified');
  F.failing = it.filter((i) => i.truth === 'failing');
  F.stale = it.filter((i) => i.truth === 'stale');
  F.waitYou = it.filter((i) => i.truth === 'waiting-you');
  F.inProg = it.filter((i) => i.truth === 'in-progress' || i.truth === 'absorbed');
  F.blockedItems = it.filter((i) => i.blockers.length || i.truth === 'failing');
  F.stuck = F.mergedUnv.length + F.stale.length;

  // rounds and questions (decisions page)
  F.rounds = (R.rounds ?? []).map((r) => ({ ...r, status: 'answered', sample: false }));
  if (['needs', 'several'].includes(sc)) F.rounds.unshift({ id: 'S-R2', item: 'import-popup', title: 'Sample round: which import sources first?', status: 'pending', sample: true, minutes: 4, kind: 'round', questions: [
    { id: 'S-Q1', title: 'Which source should the import popup offer first?', choices: [{ id: 'a', label: 'CSV file', recommended: true }, { id: 'b', label: 'Clipboard paste' }, { id: 'c', label: 'Folder watch' }] },
    { id: 'S-Q2', title: 'Should a failed row stop the import?', choices: [{ id: 'a', label: 'No, skip it and list it', recommended: true }, { id: 'b', label: 'Yes, stop at the first failure' }] },
  ] });
  if (sc === 'answer') F.rounds.unshift({ id: 'S-C1', item: 'gate-speed-n3', title: 'Claude asks: which branch should the fix go on?', status: 'pending', sample: true, kind: 'question', minutes: 1, questions: [
    { id: 'S-C1-Q1', title: 'Which base branch should the hub fix start from?', choices: [{ id: 'dev', label: 'develop', recommended: true }, { id: 'rc', label: 'the current release candidate' }] },
  ] });
  evs('request').filter((r) => reqStatus(r) === 'needs').forEach((r) => F.rounds.unshift({ id: r.rid, item: null, title: `Claude asks: ${short(r.title, 6)}`, status: 'pending', sample: true, kind: 'question', minutes: 1, req: r.rid, questions: [{ id: `${r.rid}-Q1`, title: `Claude stopped while working on "${short(r.title, 8)}". How should it carry on?`, choices: [{ id: 'go', label: 'Carry on with your best guess', recommended: true }, { id: 'stop', label: 'Stop and show me what you found' }] }] }));
  F.answers = {};
  evs('answer').forEach((e) => { F.answers[e.round] = e; });
  evs('sim-answer').forEach((e) => { F.answers[e.round] ??= { round: e.round, at: e.at, picks: null, simulated: true }; });
  F.rounds.forEach((r) => { if (F.answers[r.id]) { r.status = 'answered'; r.answered = F.answers[r.id]; } });
  F.pendingRounds = F.rounds.filter((r) => r.status === 'pending');

  // requests
  F.requests = evs('request').map((r) => ({ ...r, status: reqStatus(r) })).reverse();

  // your desk (every row visible, never collapsed)
  F.desk = [];
  const dis = F.disconnected || F.loading;
  F.pendingRounds.forEach((r) => F.desk.push({ id: `round-${r.id}`, kind: r.kind === 'question' ? 'answer' : 'round', title: r.title.replace(/^Sample round: /, ''), why: r.kind === 'question' ? 'Claude stopped and needs your answer to carry on.' : 'Only you can decide these. Each question has a recommended answer.', time: `about ${r.minutes} min`, path: `decisions/${r.id}`, btn: 'Answer', sample: r.sample }));
  F.waitYou.forEach((i) => {
    if (i.blockers.length) F.desk.push({ id: `live-${i.item}`, kind: 'live', item: i.item, title: `${short(i.title, 4)}: your live test`, why: `${i.blockers[0].text.replace(/\b[A-Z]{2,}-\d+\b/, '').replace(/^\s*owner live run/i, 'Your live run').replace(/\s+/g, ' ').trim()}. Backlog items stay unticked until you run it.`, time: 'est. your own time', act: act(`live-${i.item}`, { kind: 'ask', title: `Prepare the live test for ${short(i.title, 4)}`, why: 'Claude reads the notes and writes the steps for your live test. It does not run the test for you.', prompt: `${itemLine(i)} It is blocked: ${i.blockers.map((b) => b.text).join('; ')}. Read .forge/${i.item}/ and write the exact steps for my live test, with what I should see at each step. Do not unblock the item; I will do that after I run it. ${TAIL}` }), btn: 'Get steps' });
    else if (i.apNeed) F.desk.push({ id: `approve-${i.item}`, kind: 'approve', item: i.item, title: i.item === 'factory-complete' ? 'Approve the factory spec and prototype' : `Approve the prototype: ${short(i.title, 4)}`, why: i.item === 'factory-complete' ? 'Nothing in the roadmap starts before this. It unblocks W6 (the read-only board) and wave 1.' : 'The prototype is ready for you to look at.', time: i.item === 'factory-complete' ? 'est. 10 min' : 'est. 5 min', path: `approve/${i.item}`, btn: 'Review and approve' });
  });
  if (sc === 'needs' && !F.desk.some((d) => d.kind === 'approve' && d.item !== 'factory-complete')) {
    const x = F.items.find((i) => i.item === 'import-popup');
    if (x && !approvals['import-popup'] && !changes['import-popup']) F.desk.push({ id: 'approve-import-popup', kind: 'approve', item: 'import-popup', title: 'Approve the prototype: Import pop-up', why: 'Sample: a prototype waits for you.', time: 'est. 5 min', path: 'approve/import-popup', btn: 'Review and approve', sample: true });
  }
  if (F.conductorOn) F.desk = F.desk.filter((d) => d.kind !== 'live' || true);
  F.needsN = F.desk.length;

  // problems (unhealthy)
  F.problems = [];
  const prob = (t, d, a) => F.problems.push({ t, d, a });
  const askAct = (key, title, why, prompt) => act(key, { kind: 'ask', title, why, prompt: `${prompt} ${TAIL}` });
  if (F.usage.week >= 100 || F.usage.five >= 100) prob('Hub lanes are at 100% load (a proxy, not your Claude quota). The dispatcher is not built; when it is, it holds requests above the reserve line (decision Q5).', 'Nothing to do here.');
  if (!F.hub.ok) prob('Hub unreachable. Jobs cannot be sent or read.', 'Check that the hub machine is on, then reload.', askAct('hub-down', 'Find why the hub does not answer', 'Claude checks both hubs and says what is down.', 'Both Runner Hubs fail to answer a GET request. Check which one is down and why, read only.'));
  if (F.gh !== 'ok') prob('GitHub could not be read. Its numbers show unknown.', 'Wait a few minutes for GitHub to allow requests again, then reload.');
  if (F.dogMin != null && F.dogMin > 30) prob(`Watchdog silent for ${Math.round(F.dogMin)} min. Stuck sessions go unseen.`, 'Ask Claude why the watchdog (the stuck-session checker) stopped.', askAct('dog', 'Find why the watchdog stopped', 'Claude reads the scheduled task and its last log.', 'The watchdog scheduled task has not run for over 30 minutes. Read its task status and last log and say why, read only.'));
  if (sc === 'cloud') prob('Cloud threads cannot be seen from this PC. Work done there is not counted.', 'Check the thread list yourself, then tell the factory about anything finished.');
  if (sc === 'merged' || sc === 'several') prob(`${plural(F.mergedUnv.filter((i) => i.failed.length).length, 'merged item has', 'merged items have')} a failed gate and ${F.mergedUnv.length} merged items are not verified.`, 'Open Work, filter Merged unverified.');
  if (sc === 'advisory') prob('UI audit, an optional check, is red. It blocks nothing, so it is easy to miss.', 'Ask Claude to find why it is red.', askAct('advisory', 'Find why UI audit is red', 'Claude reads the last runs of the optional UI audit and says what fails and whether it matters.', 'The optional UI audit workflow is red. Read its last runs with gh run list and gh run view, find the first failing step, and tell me the cause and whether it hides a real problem. Do not change anything.'));
  if (F.recovering) prob('The watchdog is restarting the housekeeping task. It stopped answering 6 min before.', 'Nothing to do; the result shows in the recovery log.');
  if (F.disconnected) prob('The local server does not answer. This page shows the last capture and every action is off.', 'Start the server, or reload when it is back.');
  F.unhealthy = F.problems.length;

  // threads and recovery
  const w = S.watchdogLastRun;
  F.watch = w ? { at: w.at, counts: w.counts, actions: w.actions ?? [], open: w.open } : null;
  F.threads = [];
  if (F.recovering || sc === 'several' || sc === 'dog') F.threads = [
    { name: 'Thread: hub fix (sample)', where: 'this PC, local session', last: '31 min before capture', state: sc === 'recovery' ? 'recovered' : 'silent', sample: true },
    { name: 'Thread: docs refresh (sample)', where: 'cloud', last: 'not seen', state: 'silent', sample: true },
    { name: 'Thread: ledger review (sample)', where: 'this PC, local session', last: '4 min before capture', state: 'working', sample: true },
    { name: 'Thread: e2e drift (sample)', where: 'this PC, local session', last: '2 h before capture', state: 'idle on purpose', sample: true },
  ];
  F.recoveryLog = (F.watch?.actions ?? []).map((a) => ({ at: F.watch.at, what: String(a.action ?? a.kind ?? JSON.stringify(a)), outcome: String(a.outcome ?? a.result ?? 'recorded') }));
  if (F.recovering) F.recoveryLog = [{ at: '2026-12-07T16:46:00.000Z', what: 'Restart the housekeeping task (allow-listed)', outcome: 'in progress, started 7 min before capture', sample: true, pending: true }, { at: '2026-12-07T15:10:00.000Z', what: 'Start the local hub (allow-listed)', outcome: 'done, answered after 40 s', sample: true }];
  if (sc === 'several') F.recoveryLog = [{ at: '2026-12-07T16:15:00.000Z', what: 'Start the local hub (allow-listed)', outcome: 'failed, hub still does not answer', sample: true }];

  // conductor plan: today (real) or on (sample)
  const mv = E.items?.atImplementWithAllGatesMetAndNoBlocker ?? [];
  const mFail = pre.filter((i) => i.failed.length), mMissing = pre.filter((i) => !i.rows.some((r) => r.name === 'prepush' && r.rec));
  const unrev = S.ledger.byOutcome.unreviewed ?? 0;
  const runsWaiting = S.runsNow.length;
  const todayRow = (kind, lvl, text, n, detail, key) => ({ kind, lvl, text, n, detail, key });
  F.plan = [
    todayRow('auto', 'L1', `Advance ${plural(mv.length, 'item', 'items')} whose current-stage gates are all met`, mv.length, mv.join(', '), 'advance'),
    todayRow('auto', 'L1', `Close ${plural(pre.length, 'merged item', 'merged items')} and list each one's unmet gates`, pre.length, 'Done on merge (spec 2.2)', 'close'),
    todayRow('claude', 'L2', `Diagnose ${plural(mFail.length, 'failed pre-push check', 'failed pre-push checks')} on merged items`, mFail.length, mFail.map((i) => i.item).join(', '), 'diag'),
    todayRow('claude', 'L2', `Check ${plural(mMissing.length, 'merged item', 'merged items')} that have no pre-push record`, mMissing.length, mMissing.map((i) => i.item).join(', '), 'miss'),
    todayRow('claude', 'L2', `Judge ${plural(unrev, 'hub job', 'hub jobs')} not yet accepted (one batched request)`, unrev, 'Only when 5 or more wait (spec 2.7)', 'judge'),
    todayRow('you', 'L0', `Put ${plural(F.desk.length, 'thing', 'things')} on your desk`, F.desk.length, 'Only decisions, approvals and live tests', 'desk'),
    todayRow('wait', 'L0', `Wait for ${plural(runsWaiting, 'GitHub run', 'GitHub runs')} to finish`, runsWaiting, 'Shown with the reason and the time to look again', 'wait'),
  ];
  if (F.conductorOn) {
    const done = F.verified.length;
    F.plan = F.plan.map((r) => ({ ...r, state: { advance: 'done', close: 'done', diag: 'queued', miss: 'queued', judge: 'queued', desk: 'you', wait: 'waiting' }[r.key] }));
    F.plan[0].detail = `${mv.length} advanced on the last pass (sample)`; F.plan[1].detail = `${done} of ${F.merged.length} now verified (sample)`;
  } else F.plan = F.plan.map((r) => ({ ...r, state: 'manual' }));
  F.ladder = [
    ['L0', 'Observe and plan', 'Dry-run plan only', 'release 1'], ['L1', 'Record observed gates, advance, link, close on merge', 'a week in shadow mode, 0 false advances', 'release 1'],
    ['L2', 'Act in a worktree, queue Claude requests, run implement and check jobs', 'L1 plus dispatcher tests', 'release 2'], ['L3', 'Merge a PR through the merge API when every gate is satisfied at head', '10 correct merge plans in shadow mode, Opus review of the guard', 'release 3'],
    ['L4', 'Pull the next item (later)', 'a separate approval', 'not scheduled'], ['L5', 'Cut a release candidate on a schedule (later)', 'a separate approval', 'not scheduled'],
  ];
  F.level = F.conductorOn ? 'L1 (sample)' : 'none: the conductor is not built, every move is manual';
  F.ceiling = 'L3';

  // jobs
  const led = S.ledger.byOutcome;
  F.jobs = S.ledger.recent.map((j) => ({ ...j, item: null, itemSource: 'The ledger row has no work item field filled in (item is null by construction until spec W4).' }));
  if (F.conductorOn) F.jobs = F.jobs.map((j, k) => ({ ...j, outcome: k < 9 ? 'accepted' : k < 11 ? 'reworked' : 'unreviewed', sampleOutcome: true }));
  F.ledgerBy = F.conductorOn ? { accepted: 12, reworked: 3, abandoned: 2, unreviewed: 12 } : led;
  F.hubWaiting = F.hub.waiting == null ? null : F.conductorOn ? 12 : F.hub.waiting;

  // proof, strip
  const prM = S.gateTimes.measured['Fast gate|pull_request'], ciM = S.gateTimes.measured['CI|push'], lim = S.gateTimes.limits;
  F.speed = [['Pull request check', prM, lim.fastGateSeconds, 'S1'], ['Full CI', ciM, lim.fullCiSeconds, 'S2']];
  const fails = E.gates?.failed?.total ?? 0, noReason = E.gates?.failed?.onlyLabelEvidence ?? 0;
  F.failTotals = { total: fails, noReason };
  F.runs = S.runsNow;
  F.running = S.runsNow.filter((r) => r.status === 'in_progress');
  F.queuedRuns = S.runsNow.filter((r) => r.status !== 'in_progress');
  // blocked: top reason and recovery state
  if (F.problems.length) F.blockTop = { text: F.problems[0].t, rec: F.recovering ? 'recovery underway' : F.problems[0].a ? 'Ask Claude can diagnose it' : 'no recovery exists' };
  else if (F.blockedItems.length) { const b = F.blockedItems[0]; F.blockTop = { text: `${short(b.title, 4)}: ${b.line}`, rec: b.blockers.length ? 'waiting for you' : 'no recovery exists' }; }
  else F.blockTop = null;
  F.blockedN = F.blockedItems.length + F.problems.length;
  F.level2 = F.loading ? 'loading' : F.firstRun ? 'first' : F.unhealthy ? 'degraded' : F.needsN || F.stuck ? 'attention' : 'healthy';
  // actions the user can take now (kept from v3, de-predicted)
  F.can = [];
  if (!F.conductorOn && mv.length && !F.firstRun) F.can.push({ title: `Advance ${plural(mv.length, 'finished item', 'finished items')}`, act: act('advance-all', { kind: 'run', title: `Advance ${plural(mv.length, 'finished item', 'finished items')}`, why: 'Their current-stage gates are recorded as met. Each one moves to its next stage.', cmds: mv.map((m) => `${FACTORY} advance ${m}`), list: mv }) });
  if (mFail.length && !F.firstRun) F.can.push({ title: `Find why ${plural(mFail.length, 'check', 'checks')} failed`, act: act('why-all', { kind: 'ask', title: `Find why ${plural(mFail.length, 'check', 'checks')} failed`, why: 'Claude runs each failed check again and reads the first failure. The factory kept only the commit, not the reason.', list: mFail.map((i) => i.title), prompt: `These merged work items have a failed pre-push check:\n${mFail.map((i) => `- ${i.item} (${i.title})${i.links?.branch ? ', branch ' + i.links.branch : ''}${latestRec(i, 'prepush')?.rev ? ', commit ' + latestRec(i, 'prepush').rev.slice(0, 7) : ''}`).join('\n')}\nFor each one run tools/ci/prepush.sh on its branch, find the first failure, and tell me the cause and the smallest fix. Do not change code until I say so. ${TAIL}` }) });
  if (F.hubWaiting && F.hub.ok && !F.conductorOn) F.can.push({ title: `Accept ${plural(F.hubWaiting, 'hub job', 'hub jobs')}`, act: act('accept-all', { kind: 'ask', title: `Accept ${plural(F.hubWaiting, 'hub job', 'hub jobs')}`, why: 'Claude reads each helper patch and accepts the good ones. It tells you about the ones it would not accept.', prompt: `The factory ledger shows ${F.hubWaiting} hub jobs not yet accepted (${led.accepted ?? 0} accepted, ${(led.reworked ?? 0) + (led.abandoned ?? 0)} redone or dropped). Go through them: read each patch, then run node tools/factory/ledger-hub.mjs <job> --outcome accepted for the good ones. List the ones you would not accept and why. ${TAIL}` }) });
  if (F.gh === 'ok' && prM.p90 > lim.fastGateSeconds && !F.firstRun) F.can.push({ title: 'Find why the PR check is slow', act: act('slow-pr', { kind: 'ask', title: 'Find why the PR check is slow', why: 'Claude looks at the last runs, finds the slow steps and proposes the smallest fix.', prompt: `The pull request check ("Fast gate", on pull_request) has a typical ${mins(prM.median)}; the slowest 1 in 10 of the last ${prM.n} runs takes ${mins(prM.p90)}. The limit is ${mins(lim.fastGateSeconds)}. Use gh run view on the slowest runs, find which steps cost the time, and propose the smallest change that brings the slowest run under the limit. Do not change anything until I say so. ${TAIL}` }) });

  // activity feed
  const feed = [];
  F.items.forEach((i) => i.history.filter((h) => h.event !== 'initialized').forEach((h) => feed.push({ at: h.at, who: 'Factory', text: `${short(i.title, 5)}: ${h.event}${h.detail && !String(h.detail).startsWith('{') ? ', ' + cut(h.detail, 80) : ''}`, item: i.item })));
  (R.rounds ?? []).forEach((r) => feed.push({ at: r.answeredAt, who: 'You', text: `Answered round ${r.id} of ${r.item} (${r.questions.length} questions)`, item: r.item }));
  store.events.forEach((e) => feed.push({ at: e.at, who: 'You', mine: true, text: eventText(e), item: e.item ?? null, eid: e.id }));
  feed.sort((a, b) => (a.at < b.at ? 1 : -1));
  F.feed = feed;
  F.touches = store.events.length;
  return F;
}
function reqStatus(r) { const s = evs('req-status').filter((e) => e.rid === r.rid).at(-1); return s ? s.status : r.kind === 'run' ? 'working' : 'queued'; }
function eventText(e) {
  switch (e.type) {
    case 'approve': return `Approved ${e.item} at revision ${String(e.hash).slice(0, 12)}`;
    case 'changes': return `Requested changes to ${e.item}: ${cut(e.reason, 90)}`;
    case 'answer': return `Answered ${e.round}${e.picks ? ' (' + Object.keys(e.picks).length + ' questions)' : ''}`;
    case 'sim-answer': return `Prototype control: the answer file for ${e.round} arrived`;
    case 'request': return `${e.kind === 'run' ? 'Ran (prototype, nothing executed)' : 'Asked Claude'}: ${cut(e.title, 80)}`;
    case 'req-status': return `Preview: request ${e.rid} shown as ${e.status}`;
    case 'recovery-ack': return `Acknowledged recovery: ${e.what}`;
    default: return e.type;
  }
}
