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
const ageWords = (ms) => { const m = Math.max(1, Math.round(ms / 60000)); if (m < 90) return `${m} min`; const h = Math.round(m / 60); return h < 36 ? `${h} h` : `${Math.round(h / 24)} d`; };
const capAgeNow = () => ageWords(Date.now() - NOW);
const dayTimeFull = (iso) => new Date(iso).toLocaleString('en-GB', { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit', hour12: false, timeZone: 'UTC' }).replace(',', '').replace(/(\d{4}) /, '$1, ') + ' UTC';
const TIPS = { W1: 'Planned work packet W1: structured results for every check, including the reason a check failed', W2: 'Planned work packet W2: a reader that records which version of the code a pull request merged and the state of sessions', W3: 'Planned work packet W3: the automatic mover (conductor), the planner that moves work along by itself', W4: 'Planned work packet W4: link every hub job to its work item', W5: 'Planned work packet W5: a log of your touches', W6: 'Planned work packet W6: the read-only board built from the approved prototype', W7: 'Planned work packet W7', W8: 'Planned work packet W8: the dispatcher that holds and starts Claude requests', W9: 'Planned work packet W9: live checks', W11: 'Planned work packet W11', S1: 'Speed target S1: the pull request check', S2: 'Speed target S2: the full CI run', S3: 'Speed target S3: the local run before push', A6: 'Spec item A6: the touch log', E4: 'Spec item E4: cost per verified outcome' };
const num = (n) => (n == null ? 'unknown' : Number(n).toLocaleString('en-GB'));
const cutw = (s, n) => { s = String(s); if (s.length <= n) return s; const c = s.slice(0, n - 1); const k = c.lastIndexOf(' '); return (k > n * 0.5 ? c.slice(0, k) : c).replace(/[,:;.\- ]+$/, '') + '…'; };
// Plain display names. The real item titles are commit subjects full of code words; the board shows a plain name and keeps the original title in the detail view. The real board would read a short name field on the work item (planned).
const PLAIN = {
  'ci-fix-ops-acl-1796600000': 'Ops audit log: accept the folder of the machine Administrator account', 'connect-tour-restore-p1': 'Restore the first-visit Connect step on the status pop-up',
  'fix-bbpath-reader-race': 'Disk path check: fix a timing bug in the reader', 'gate-speed-n3': 'Local runner: stop at the first failure and run four jobs at once',
  'localci-timeout-l1': 'Local runner: time limits and clearer timeout messages', 'ops-lint-windows-1796587639': 'Lint: fix Windows-only code warnings in the ops files',
  'ops-r4a-keeper-caller': 'Keeper: refuse system-level callers except ping and status', 'ops-r4b-live-reader': 'Live read for the AI reader: command, MCP and Code mode',
  'ops-r4b-mark-cli': 'Command to mark which sources the AI may read', 'ops-r4b-policy-keeper': 'Keeper rule for what the AI may read, and the live database read',
  'pr-289-fast-gate-manual': 'CI: the quick check runs by hand only (draft)', 'pr-714-iis-queue-counters': 'Blackbox: web server queue counters',
  'pr-723-retention-live-hosts': 'Retention on live hosts: settings for how long data is kept',
};
// Verb-led card titles, 50 characters or fewer, for the board cards and the Work list. The detail view keeps the longer plain name.
const KTITLE = {
  'blackbox-wizard-popup': 'Build the Blackbox wizard pop-up', 'charts-engine-hardening': 'Harden the charts engine', 'ci-fix-ops-acl-1796600000': 'Accept the Administrator folder in the ops log',
  'connect-tour-restore-p1': 'Restore the first-visit Connect step', 'factory-board': 'Draw the factory board', 'fix-bbpath-reader-race': 'Fix a timing bug in the disk path check',
  'gate-speed-n3': 'Speed up the local runner', 'import-popup': 'Build the import pop-up', 'investigation-timeline': 'Build the investigation timeline',
  'localci-timeout-l1': 'Add time limits to the local runner', 'ops-lint-windows-1796587639': 'Clear the Windows-only lint warnings', 'ops-r4a-keeper-caller': 'Make the Keeper refuse system-level callers',
  'ops-r4b-live-reader': "Add the AI reader's live read", 'ops-r4b-mark-cli': 'Add a command to mark readable sources', 'ops-r4b-policy-keeper': 'Add the AI-readable rule to the Keeper',
  'pr-289-fast-gate-manual': 'Make the quick check run by hand only', 'pr-636-update-reload': 'Reload the old tab after an update', 'pr-693-bb-status-fidelity': 'Rebuild Blackbox status to match its prototype',
  'pr-714-iis-queue-counters': 'Add web server queue counters to Blackbox', 'pr-723-retention-live-hosts': 'Add retention settings for live hosts', 'factory-complete': 'Complete the autonomous software factory',
};
const kTitle = (it) => KTITLE[it.item] ?? cutw(String(it.title).replace(/\s*\([^)]*\)/g, '').trim(), 50);
const plainName = (it) => PLAIN[it.item] ?? String(it.title).replace(/\s*\([^)]*\)/g, '').trim();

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
  back: '<path d="M15 6l-6 6 6 6"/>',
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
  if (k === 'marked') return `<svg width="${size}" height="${size}" viewBox="0 0 ${size} ${size}" aria-hidden="true"><circle cx="${c}" cy="${c}" r="${c - 1.25}" fill="none" stroke="var(--green)" stroke-width="1.6" stroke-dasharray="2.2 1.6"/><circle cx="${c}" cy="${c}" r="1.2" fill="var(--green)"/></svg>`;
  if (k === 'failed') return `<svg width="${size}" height="${size}" viewBox="0 0 ${size} ${size}" aria-hidden="true"><path d="M${c} 1.5l${c - 1} ${size - 3}H1.5z" fill="var(--red)"/></svg>`;
  return `<svg width="${size}" height="${size}" viewBox="0 0 ${size} ${size}" aria-hidden="true"><circle cx="${c}" cy="${c}" r="${c - 1.25}" fill="none" stroke="var(--muted)" stroke-width="1.5"/></svg>`;
};
const dotKind = (st) => (st === 'passed' || st === 'merged' ? 'passed' : st === 'marked' ? 'marked' : st === 'active' ? 'active' : st === 'skipped' || st === 'not-needed' ? 'skipped' : 'pending');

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
  // an approval recorded for an OLDER prototype build is not an approval of this one: keep it as history and ask again
  if (fc) { const k = fc.gates.findIndex((g) => g.name === 'owner-approved' && /prototype sha256 [0-9a-f]{8}/.test(g.note)); if (k >= 0) { const h8 = /prototype sha256 ([0-9a-f]{8})/.exec(fc.gates[k].note)[1]; if (!B || !B.hash.startsWith(h8)) { fc.priorApproval = { hash8: h8, at: fc.gates[k].at }; fc.gates.splice(k, 1); } } }
  list.forEach((i) => { i.rawTitle = i.title; i.title = plainName(i); i.ktitle = kTitle({ item: i.item, title: i.title }); if (abs && i.item === abs) i.absorbedBy = 'factory-complete'; if (EM.has(i.item) || (i.links?.pr && S.prState[i.links.pr]?.state === 'MERGED')) i.merged = true; i.pr = i.links?.pr ? S.prState[i.links.pr] ?? null : null; });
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
// a check counts as passed only when it passed, a reader can open its evidence, and it is tied to the right commit
const proven = (r, merged) => r.state === 'pass' && EV_RESOLVES(r.ev.kind) && (merged ? /^current$/.test(r.revState) : /^(current|latest recorded)$/.test(r.revState));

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
  verified: 'Verified', 'merged-unverified': 'Marked merged, not verified', failing: 'Failing', 'waiting-you': 'Needs you', 'in-progress': 'In progress', stale: 'Stale', absorbed: 'Absorbed',
};
// what each merged-but-unverified item needs next, so the board can group by action
const NEXT_MERGED = { failed: 'Find why a check failed', notests: 'Run the tests that were never recorded', missing: 'Record the missing checks' };
const STAGE_WORD = { passed: 'done', active: 'in progress now', pending: 'not yet', skipped: 'skipped', 'not-needed': 'not needed', marked: 'marked merged in a report, not confirmed', merged: 'merged' };
function derive(it, approvals, changes) {
  const rows = gateRows(it, approvals);
  // a merged item passes a check only with openable evidence tied to the merged commit; a recorded-but-unproven check counts as NOT passed
  const unmet = it.merged ? rows.filter((r) => !proven(r, true)) : rows.filter((r) => r.state === 'fail' || r.state === 'open');
  const failed = rows.filter((r) => r.state === 'fail');
  const unproven = rows.filter((r) => r.state === 'pass' && !proven(r, it.merged));
  const notRec = rows.filter((r) => r.state === 'open' || r.state === 'later');
  const prs0 = it.links?.pr ? S.prState[it.links.pr] : null;
  const mergeKind = !it.merged ? null : it.simMerged ? 'sample' : prs0?.state === 'MERGED' ? 'pr' : 'report';
  const stagesView = { ...it.stages };
  if (it.merged) stagesView.merge = mergeKind === 'report' ? 'marked' : 'merged';
  const staleRows = rows.filter((r) => r.state === 'pass' && /older/.test(r.revState));
  const apNeed = it.stage === 'prototype' && rows.some((r) => r.name === 'owner-approved' && r.state === 'open') && !changes?.[it.item];
  let truth, line, why = '', nextKey = null;
  const noHead = !it.head;
  const pr = it.links?.pr, prs = pr ? S.prState[pr] : null;
  const mergedLine = it.merged ? (mergeKind === 'sample' ? 'Merged (sample)' : mergeKind === 'pr' ? `PR ${pr} merged${prs?.mergedAt ? ' ' + day(prs.mergedAt) : ''}` : pr ? `Marked merged in a report; PR ${pr} is not shown as merged` : 'Marked merged in a report, no pull request linked') : '';
  if (it.absorbedBy) { truth = 'absorbed'; line = `Absorbed by ${it.absorbedBy}`; }
  else if (it.merged) {
    const verified = !noHead && unmet.length === 0 && rows.length > 0;
    if (verified) { truth = 'verified'; line = `Verified: all ${rows.length} checks proven on the merged version`; }
    else {
      truth = 'merged-unverified';
      const bits = [];
      if (failed.length) bits.push(`${failed.length} failed`);
      if (unproven.length) bits.push(`${unproven.length} unproven`);
      if (notRec.length) bits.push(`${notRec.length} not recorded`);
      if (noHead) why = 'The factory does not record which version of the code was merged yet, so no check can be proven to match it and no merged item can be called verified.';
      line = unmet.length ? `Not verified, ${unmet.length} of ${rows.length} checks not proven${bits.length ? ` (${bits.join(', ')})` : ''}` : 'Not verified, no checks recorded';
      nextKey = failed.length ? 'failed' : !rows.some((r) => r.name === 'prepush' && r.rec) ? 'notests' : 'missing';
    }
  } else if (it.blockers.length || apNeed) { truth = 'waiting-you'; line = it.blockers.length ? it.blockers[0].text.replace(/\b[A-Z]{2,}-\d+\b/, '').replace(/^\s*owner live run/i, 'Your live test').replace(/\s+/g, ' ').trim().replace(/ pending$/, ', waiting for you') : 'Needs your approval of the prototype'; }
  else if (failed.length) { truth = 'failing'; line = `Failing: ${failed.map((r) => gateText(r.name)).join(', ')}${failed.every((r) => r.rec?.sample) ? ' (sample)' : ''}`; }
  else if (staleRows.length) { truth = 'stale'; line = `Stale: ${gateText(staleRows[0].name)} passed on an older revision`; }
  else { truth = 'in-progress'; const open = unmet.filter((r) => r.state === 'open'); line = open.length ? `Still open: ${open.slice(0, 3).map((r) => gateText(r.name)).join(', ')}${open.length > 3 ? ` and ${open.length - 3} more` : ''}` : 'In progress'; }
  if (changes?.[it.item] && !it.merged) line = `Changes requested: ${cut(changes[it.item], 60)}`;
  return { ...it, rows, unmet, failed, unproven, notRec, mergeKind, stagesView, truth, line, why, apNeed, mergedLine, nextKey, group: truth === 'failing' ? 'blocked' : truth };
}

// every check record of every item, as one list (Evidence page, proof column, nav badge)
const rowsRecorded = (F) => F.items.flatMap((i) => i.rows.filter((r) => r.rec).map((r) => ({ ...r, item: i.item, title: i.title, merged: i.merged, proven: proven(r, i.merged) })));

// ---------- scenarios: prototype-only previews ----------
const SCN = [
  ['real', 'Real data (frozen copy)'], ['healthy', 'Healthy'], ['needs', 'Needs you'], ['gate', 'Check failed'], ['limit', 'Usage limited'], ['hub', 'Hub down'], ['source', 'Source unreadable'],
  ['dog', 'Watchdog silent'], ['answer', 'Claude asks'], ['advisory', 'Optional check red'], ['cloud', 'Cloud blind'], ['several', 'Several problems'], ['first', 'First run'],
  ['loading', 'Loading'], ['disconnected', 'Disconnected'], ['recovery', 'Recovery underway'], ['conductor', 'Automatic mover on (preview)'],
];
const SCN_NOTE = {
  healthy: 'every item is delivered and proven, nothing waits for you. The item states and the speed figures are invented; the other numbers are real.', needs: 'a decision round and a prototype approval are added to your To do list. Both are invented.',
  gate: 'one item has a failing test before push, with a recorded reason. Today the factory stores only the commit; recording the reason is planned work.',
  limit: 'the Runner Hub helper workers read 100% load. The 100% is invented. Nothing is held today, because the program that would hold new requests is not built, so this is a note and not a stop.',
  hub: 'the Runner Hub does not answer. Hub figures show unknown, with the last known value and its age.', source: 'GitHub refuses the request (rate limit). GitHub figures show unknown, and so does Stuck, because a stop could be hiding behind it.', dog: 'the watchdog has not run for 42 min. The 42 is invented. Stuck shows unknown, because the watchdog is what notices stops.',
  answer: 'a Claude request waits for your answer. The question is invented.', cloud: 'this PC cannot see work done in cloud threads, so it is not counted. Stuck shows unknown, because stuck cloud work would go unseen.',
  several: 'four problems at once, worst first. All four are invented.', advisory: 'an optional workflow has been red for days. It blocks nothing, so it is a note and not counted as stuck.', first: 'a brand new factory with no work items, no runs and no hub jobs.',
  loading: 'the first read of the factory is still running. Nothing is known yet, so no number is shown.', disconnected: 'the local server does not answer. Everything shown is the last capture; buttons that act are switched off.',
  recovery: 'the watchdog is restarting a stopped part. The rows are invented.', conductor: 'what the finished automatic mover (the planner that moves work along by itself; not built) would show after one pass. Every row and counter is invented.',
};

// ---------- Home: one calm screen. These helpers only read the model; nothing here invents a figure ----------
const COLS = [['plan', 'Planning', 'discover, prototype, clarify, spec, plan'], ['build', 'Building', 'implement'], ['check', 'Checking', 'review, merge'], ['done', 'Delivered', 'merged']];
// the exact stage of a card in plain words; a delivered card carries none, its lane says it
const stageTag = (i) => (i.absorbedBy ? 'Folded' : i.merged ? '' : i.stage === 'merge' ? 'Merge: waiting for the pull request' : STAGE_NAME[i.stage] ?? '');
const colOf = (i) => (i.absorbedBy ? 'plan' : i.merged ? 'done' : i.stage === 'implement' ? 'build' : i.stage === 'review' || i.stage === 'merge' ? 'check' : 'plan');
// one short plain phrase per item: tone is stuck, need, warn, ok or '' (nothing to say)
function itemPhrase(i) {
  if (i.absorbedBy) return ['Folded into another item', ''];
  if (i.merged) return i.truth === 'verified' ? ['Proven', 'ok'] : i.failed.length ? ['Check failed', 'failed'] : [i.notRec.length && !i.unproven.length ? 'Checks not recorded' : 'Not proven', 'warn'];
  if (i.truth === 'waiting-you') return [i.blockers.length ? 'Waits for your live test' : 'Waits for your approval', 'need'];
  if (i.truth === 'failing') return ['Stuck: a check failed', 'stuck'];
  if (i.truth === 'stale') return ['Stuck: a check is out of date', 'stuck'];
  if (/^Changes requested/.test(i.line)) return ['You asked for changes', 'need'];
  return ['', ''];
}
const PH_RANK = { need: 0, stuck: 1, failed: 2, warn: 3, '': 4, ok: 5 };
// what a board card shows besides its title: checks passed out of required, who acts, how long it has been in its stage
function cardFacts(i, tone, conductorOn) {
  const segs = i.rows.map((r) => (r.state === 'fail' ? 'fail' : proven(r, i.merged) ? 'proven' : r.state === 'pass' ? 'unproven' : 'open'));
  const t = i.stageUpdatedAt ?? i.history?.filter((h) => h.event !== 'initialized').at(-1)?.at ?? null;
  const ms = t ? Date.parse(S.capturedAt) - Date.parse(t) : NaN;
  const h = Number.isNaN(ms) ? null : Math.max(0, ms) / 3.6e6;
  const age = h == null ? null : h < 1 ? 'under 1 h' : h < 48 ? Math.round(h) + ' h' : Math.round(h / 24) + ' d';
  // nothing moves a card by itself today: a card is yours when it waits for you, otherwise it is worked by hand if the factory has recorded anything, else nobody
  const owner = i.merged ? null : tone === 'need' ? 'Waits for you' : tone !== 'stuck' && (i.rows.some((r) => r.rec) || i.links?.branch) ? (conductorOn ? 'Factory starts this' : 'You start this') : 'Nobody yet';
  return { segs, passed: segs.filter((s) => s === 'proven').length, unproven: segs.filter((s) => s === 'unproven').length, failedN: segs.filter((s) => s === 'fail').length, sample: !!(i.sv || i.simMerged || i.sampleFail || i.sampleNeed), age, ts: t ? Date.parse(t) : 0, owner, pr: i.links?.pr ?? null };
}
const STUCK_SENT = { hub: 'The hub does not answer, so jobs cannot be sent or read.', recovery: 'The watchdog is restarting a stopped part.', disc: 'The local server does not answer, so this page shows the last capture and buttons that act are off.' };
const upFirst = (t) => String(t).replace(/^./, (c) => c.toUpperCase());
// the state line: a colour (green, amber, red or grey), a word, ONE sentence, and where to look. Blind never reads green.
const numw = (n) => (n >= 0 && n <= 10 ? ['zero', 'one', 'two', 'three', 'four', 'five', 'six', 'seven', 'eight', 'nine', 'ten'][n] : String(n));
function homeState(F) {
  if (F.loading) return { level: 'grey', word: 'Loading', sentence: 'Reading the factory. Nothing is known yet.', link: null };
  const b = F.blocked[0], first = F.needs[0];
  if (b) {
    const item = b.type === 'item';
    const sentence = (item ? `"${b.title}" has a failed check and nothing retries it.` : STUCK_SENT[b.problem] ?? b.title) + (F.blockedUnknown ? ' Others cannot be ruled out.' : '');
    return { level: 'red', word: 'Stuck', sentence, link: item ? { path: `work/${b.item}`, text: 'Look into it' } : { path: 'health', text: 'See why' } };
  }
  if (F.blockedUnknown) return { level: 'amber', word: 'Cannot tell', sentence: `${upFirst(F.blindWhy)}, so a stop could go unseen.`, link: { path: 'health', text: 'See why' } };
  // what is true but not stuck: failed checks on delivered items, and cloud work this PC cannot see
  const nFail = F.mergedUnv.filter((i) => i.failed.length).length;
  const cav = [];
  if (nFail) cav.push(`${numw(nFail)} delivered ${nFail === 1 ? 'item has' : 'items have'} a failed check`);
  if (!F.firstRun) cav.push('cloud work cannot be seen from this PC');
  const link = nFail ? { path: 'evidence', text: 'See the failed checks', filter: 'fail' } : null;
  if (first) {
    const n = F.needsN;
    return { level: 'amber', word: 'Needs you', sentence: `${upFirst(numw(n))} ${n === 1 ? 'thing waits' : 'things wait'} for you. Nothing is stuck${cav.length ? ', but ' + cav.join(' and ') : ''}.`, link };
  }
  if (F.firstRun) return { level: 'green', word: 'All clear', sentence: 'A new factory with no work yet. Tell the factory what to build.', link: null };
  if (F.merged.length > F.verified.length) return { level: 'amber', word: 'Not proven', sentence: `Nothing needs you and nothing is stuck, but ${['delivered work is not proven yet', ...cav].join(' and ')}.`, link: link ?? { path: 'evidence', text: 'See why' } };
  return { level: 'green', word: 'All clear', sentence: `Nothing needs you and nothing is stuck${cav.length ? ', but ' + cav.join(' and ') : ''}.`, link };
}

// ---------- the model: everything on screen derives from here ----------
let ACTSEQ = 0;
const ACT = {};
function act(key, a) { const id = `act-${key}`; ACT[id] = { id, ...a }; ACTSEQ++; return id; }
const TAIL = 'Show me every command you ran and what it printed. Stop and ask me before anything you cannot undo.';
const itemLine = (it) => `Work item ${it.item} (${it.title}) is at the ${STAGE_NAME[it.stage]} stage${it.unmet?.length ? ', still open: ' + it.unmet.map((r) => gateText(r.name)).join(', ') : ''}.`;
const jobId = (j) => j.replace('hub-remote-', '');
const sentence = (t) => { const s = String(t ?? '').trim(); return !s ? '' : /[.!?…]$/.test(s) ? s : s + '.'; };
// the "ask Claude to look into it" action for a failing item; shared by the desk card and the item pane
function whyAct(it, reason) {
  const pp = it.rows.find((r) => r.name === 'prepush' && r.state === 'fail')?.rec;
  return act(`why-${it.item}`, { kind: 'ask', title: `Find why ${short(it.title, 4)} failed`, why: reason ? 'Claude reads the recorded failure, runs the check again and proposes the smallest fix.' : 'The factory kept only the commit, not the reason. Claude runs the check again and reads the first failure.', prompt: `${itemLine(it)} Its tests before push failed${pp?.rev ? ' at commit ' + pp.rev.slice(0, 7) : ''}${it.links?.branch ? ' on branch ' + it.links.branch : ''}.${reason ? ' Recorded failure: ' + reason.step + ', last lines: ' + reason.log.join(' | ') + '.' : ''} Run tools/ci/prepush.sh there, find the first failure, and tell me the cause and the smallest fix. Do not change code until I say so. ${TAIL}` });
}

function model(sc) {
  const approvals = {}, changes = {};
  evs('approve').forEach((e) => { approvals[e.item] = { stage: 'prototype', name: 'owner-approved', result: 'pass', at: e.at, rev: e.hash, note: 'approved in this prototype', evidence: [], synthetic: true }; delete changes[e.item]; });
  evs('changes').forEach((e) => { changes[e.item] = e.reason; delete approvals[e.item]; });
  const sample = sc !== 'real';
  const F = { sc, sample, approvals, changes };
  F.loading = sc === 'loading'; F.disconnected = sc === 'disconnected'; F.recovering = sc === 'recovery'; F.conductorOn = sc === 'conductor'; F.firstRun = sc === 'first';
  // sources and what each one says now; a failed source shows unknown, with its last known value
  F.usage = { five: S.factoryStatus?.usage?.fiveHourPct ?? null, week: S.factoryStatus?.usage?.sevenDayPct ?? null };
  F.usageSample = false;
  const hubs = Object.values(S.hubs);
  F.hub = { ok: hubs.some((h) => h.reachable), waiting: S.ledger.byOutcome.unreviewed ?? 0, running: hubs.reduce((a, h) => a + (h.reachable ? h.runningNow.length : 0), 0) };
  F.gh = S.sourceStatus?.gh ?? 'ok';
  F.dogMin = S.watchdogLastRun ? agoMin(S.watchdogLastRun.at) : null;
  if (sc === 'limit' || sc === 'several') { F.usage = { five: 100, week: 100 }; F.usageSample = true; }
  if (sc === 'hub' || sc === 'several') F.hub = { ok: false, waiting: null, running: null };
  if (sc === 'source') F.gh = 'error';
  if (sc === 'dog' || sc === 'several') F.dogMin = 42;
  F.usageKnown = F.hub.ok && F.usage.week != null;

  // items
  let base = BASE_ITEMS.map((i) => ({ ...i, gates: i.gates.slice() }));
  if (F.firstRun) base = [];
  const pre = base.map((i) => derive(i, approvals, changes)).filter((i) => i.merged && !i.absorbedBy);
  F.verifiedSample = false;
  if (sc === 'healthy' || sc === 'conductor') {
    const movable = new Set(E.items?.atImplementWithAllGatesMetAndNoBlocker ?? []);
    if (sc === 'healthy') base.forEach((i) => { if (!i.absorbedBy) { if (!i.merged) i.simMerged = true; i.merged = true; i.blockers = []; } });
    let k = 0;
    base.forEach((i) => { if (!i.merged || i.absorbedBy) return; const ok = sc === 'healthy' ? true : movable.has(i.item) || k++ % 3 !== 0; if (ok) { i.sv = true; i.head = 'a5a5a5a'; i.svAt = S.capturedAt; } });
    F.verifiedSample = true;
  }
  let failItem = null;
  if (sc === 'gate') {
    const probe = base.map((i) => derive(i, approvals, changes));
    const f = probe.find((i) => i.truth === 'in-progress' && !i.absorbedBy && i.stage === 'implement') ?? probe.find((i) => i.truth === 'in-progress');
    if (f) { failItem = f.item; const b = base.find((i) => i.item === f.item); b.gates = b.gates.concat([{ stage: 'implement', name: 'prepush', result: 'fail', at: S.capturedAt, note: 'sample', rev: 'b3b3b3b', evidence: [], sample: true }]); }
  }
  F.items = base.map((i) => derive(i, approvals, changes));
  if (sc === 'needs') {
    const x = F.items.find((i) => i.item === 'import-popup');
    if (x && x.truth === 'in-progress' && !approvals[x.item] && !changes[x.item]) { x.truth = 'waiting-you'; x.group = 'waiting-you'; x.line = 'Needs your approval of the prototype (sample)'; x.apNeed = true; x.sampleNeed = true; }
  }
  F.failReason = null;
  if (failItem) { const f = F.items.find((i) => i.item === failItem); if (f) { f.sampleFail = true; F.failReason = { item: f.item, step: 'Implement: tests before push', klass: 'assertion', log: ['--- FAIL: TestRoutes (0.41s)', 'routes_test.go:88: want 200, got 500'], at: S.capturedAt }; } }
  F.byId = Object.fromEntries(F.items.map((i) => [i.item, i]));
  const it = F.items;
  F.merged = it.filter((i) => i.merged && !i.absorbedBy);
  F.verified = F.merged.filter((i) => i.truth === 'verified');
  F.mergedUnv = it.filter((i) => i.truth === 'merged-unverified');
  F.failing = it.filter((i) => i.truth === 'failing');
  F.stale = it.filter((i) => i.truth === 'stale');
  F.waitYou = it.filter((i) => i.truth === 'waiting-you');
  F.inProg = it.filter((i) => i.truth === 'in-progress');
  F.notProvenN = F.mergedUnv.length + F.stale.length;
  F.mergedPr = F.merged.filter((i) => i.mergeKind === 'pr'); F.mergedRep = F.merged.filter((i) => i.mergeKind === 'report'); F.mergedSmp = F.merged.filter((i) => i.mergeKind === 'sample');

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

  // problems: each one is blocked (stopped), blind (a source is unreadable) or a note. Only blocked ones count as Blocked.
  F.problems = [];
  const askAct = (key, title, why, prompt) => act(key, { kind: 'ask', title, why, prompt: `${prompt} ${TAIL}` });
  const prob = (cls, key, t, d, a) => F.problems.push({ cls, key, t, d, a });
  if (F.usage.week >= 100 || F.usage.five >= 100) prob('note', 'limit', 'The Runner Hub helper workers read 100% load (sample; a proxy, not your Claude quota). Nothing is held today: the program that would hold new requests is not built.', 'Nothing to do here. The reset time is not recorded.');
  if (!F.hub.ok) prob('blocked', 'hub', 'The hub does not answer. Jobs cannot be sent or read.', 'Check that the hub machine is on, then reload.', askAct('hub-down', 'Find why the hub does not answer', 'Claude checks both hubs and says what is down.', 'Both Runner Hubs fail to answer a GET request. Check which one is down and why, read only.'));
  if (F.gh !== 'ok') prob('blind', 'gh', 'GitHub could not be read. Its numbers show unknown, and a stopped run could be hiding behind it.', 'Wait a few minutes for GitHub to allow requests again, then reload.');
  if (F.dogMin != null && F.dogMin > 30) prob('blind', 'dog', `The watchdog has been silent for ${Math.round(F.dogMin)} min. Stuck sessions go unseen, so Stuck cannot be known.`, 'Ask Claude why the watchdog (the stuck-session checker) stopped.', askAct('dog', 'Find why the watchdog stopped', 'Claude reads the scheduled task and its last log.', 'The watchdog scheduled task has not run for over 30 minutes. Read its task status and last log and say why, read only.'));
  if (sc === 'cloud') prob('blind', 'cloud', 'Cloud threads cannot be seen from this PC. Work done there is not counted, and a stuck cloud thread would go unseen.', 'Check the thread list yourself, then tell the factory about anything finished.');
  const nFailM = F.mergedUnv.filter((i) => i.failed.length).length;
  if (nFailM) prob('note', 'merged', `${plural(nFailM, 'item marked merged has', 'items marked merged have')} a failed check, and ${F.mergedUnv.length} ${F.mergedUnv.length === 1 ? 'is' : 'are'} not verified.`, 'Open Work and use the filter Marked merged, not verified.');
  if (sc === 'advisory') prob('note', 'advisory', 'UI audit, an optional check, is red. It blocks nothing, so it is easy to miss.', 'Ask Claude to find why it is red.', askAct('advisory', 'Find why UI audit is red', 'Claude reads the last runs of the optional UI audit and says what fails and whether it matters.', 'The optional UI audit workflow is red. Read its last runs with gh run list and gh run view, find the first failing step, and tell me the cause and whether it hides a real problem. Do not change anything.'));
  if (F.recovering) prob('blocked', 'recovery', 'The watchdog is restarting the housekeeping task. It stopped answering 6 min before.', 'Nothing to do; the result shows in the recovery log on Health.');
  if (F.disconnected) prob('blocked', 'disc', 'The local server does not answer. This page shows the last capture and every button that acts is off.', 'You restart the local server, then reload this page. Health has the details.');

  // Needs you: one row per thing only you can do. Each row is also a row on the work board, so every count agrees.
  const needsRows = [];
  const dis = F.disconnected || F.loading;
  F.pendingRounds.forEach((r) => needsRows.push({ id: `round-${r.id}`, rank: 1, kind: r.kind === 'question' ? 'answer' : 'round', type: 'round', round: r.id, title: r.title.replace(/^Sample round: /, '').replace(/^./, (c) => c.toUpperCase()), why: r.kind === 'question' ? 'Claude stopped and needs your answer to carry on.' : 'Only you can decide these. Each question has a recommended answer.', time: `about ${r.minutes} min`, path: `decisions/${r.id}`, btn: 'Answer', sample: r.sample, line: `Decision waiting: ${plural(r.questions.length, 'question', 'questions')}, about ${r.minutes} min` }));
  F.waitYou.forEach((i) => {
    if (i.blockers.length) needsRows.push({ id: `live-${i.item}`, rank: 2, kind: 'live', type: 'item', item: i.item, title: `${short(i.title, 4)}: your live test`, why: `${sentence(i.blockers[0].text.replace(/\b[A-Z]{2,}-\d+\b/, '').replace(/^\s*owner live run/i, 'Your live run').replace(/\s+/g, ' ').trim())} Backlog items stay unticked until you run it.`, time: 'about 20 min', act: act(`live-${i.item}`, { kind: 'ask', title: `Prepare the live test for ${short(i.title, 4)}`, why: 'Claude reads the notes and writes the steps for your live test. It does not run the test for you.', prompt: `${itemLine(i)} It is waiting for my live test: ${i.blockers.map((b) => b.text.replace(/\b[A-Z]{2,}-\d+\b/g, '').replace(/\s+/g, ' ').trim()).join('; ')}. Read .forge/${i.item}/ and write the exact steps for my live test, with what I should see at each step. Do not unblock the item; I will do that after I run it. ${TAIL}` }), btn: 'Ask Claude to write the steps' });
    else if (i.apNeed) needsRows.push({ id: `approve-${i.item}`, rank: 0, kind: 'approve', type: 'item', item: i.item, title: i.item === 'factory-complete' ? 'Approve the factory spec and prototype' : `Approve the prototype: ${short(i.title, 4)}`, why: i.item === 'factory-complete' ? (i.priorApproval ? `You approved an earlier, more complex build. This one is simpler, so it needs your approval again. Nothing else in the roadmap can start before it.` : 'Nothing else in the roadmap can start before this. Approving lets the read-only board and the first build wave begin.') : 'The prototype is ready for you to look at.', time: i.item === 'factory-complete' ? 'about 10 min' : 'about 5 min', path: `approve/${i.item}`, btn: 'Review and approve', sample: !!i.sampleNeed });
  });
  const apF = approvals['factory-complete'];
  if (apF && !F.loading && !evs('request').some((e) => /wave 1|first build wave/i.test(String(e.prompt ?? '') + ' ' + String(e.title ?? '')))) needsRows.push({ id: 'begin', rank: 1, kind: 'begin', type: 'item', item: 'factory-complete', title: 'Tell the factory to begin the first build wave', why: 'You approved this build. Nothing starts by itself: the factory waits until you tell it to begin.', time: 'about 2 min', btn: 'Tell the factory to begin', begin: true });
  needsRows.sort((a, b) => a.rank - b.rank || (a.sample ? 1 : 0) - (b.sample ? 1 : 0));
  needsRows.forEach((r, k) => { r.startHere = k === 0; });
  F.needs = needsRows;
  F.needsN = needsRows.length;
  F.decPending = needsRows.filter((r) => r.kind === 'approve' || r.kind === 'round' || r.kind === 'answer').length;
  F.liveN = needsRows.filter((r) => r.kind === 'live').length;
  F.beginN = needsRows.filter((r) => r.kind === 'begin').length;
  F.needsSplit = [F.decPending ? plural(F.decPending, 'decision', 'decisions') : '', F.liveN ? plural(F.liveN, 'live test', 'live tests') : '', F.beginN ? plural(F.beginN, 'go-ahead', 'go-aheads') : ''].filter(Boolean).join(', ');

  // Blocked: stopped and cannot go on by itself. Failing items and problems that stop work; never an item that only waits for you.
  const blockedRows = [];
  F.failing.forEach((i) => blockedRows.push({ id: `blk-${i.item}`, type: 'item', item: i.item, title: i.title, why: `${i.line}. Nothing retries a failed check by itself, and nobody is working on it.`, line: i.line, act: whyAct(i, F.failReason && F.failReason.item === i.item ? F.failReason : null), btn: 'Ask Claude to look into it', rec: 'nobody is on it; Ask Claude can look into it', sample: !!i.sampleFail }));
  F.problems.filter((p) => p.cls === 'blocked').forEach((p) => blockedRows.push({ id: `blk-${p.key}`, type: 'problem', problem: p.key, title: p.t, why: p.d, line: p.d, act: p.a ?? null, path: p.a ? null : 'health', btn: p.a ? 'Ask Claude' : 'Open Health', rec: F.recovering && p.key === 'recovery' ? 'the watchdog is restarting it' : p.key === 'disc' ? 'you restart the local server' : p.a ? 'Ask Claude can diagnose it' : 'no automatic recovery', sample }));
  F.blocked = blockedRows;
  F.blockedN = blockedRows.length;
  F.blindN = F.problems.filter((p) => p.cls === 'blind').length;
  F.noteN = F.problems.filter((p) => p.cls === 'note').length;
  // a stop can hide behind a blind spot: Blocked then shows unknown, or 'at least N'
  F.blockedUnknown = F.blindN > 0 && !F.loading;
  F.blockedShow = F.blockedUnknown ? (F.blockedN ? `${F.blockedN}+` : '?') : String(F.blockedN);
  F.blindWhy = F.problems.filter((p) => p.cls === 'blind').map((p) => ({ gh: 'GitHub could not be read', dog: 'the watchdog is silent', cloud: 'cloud work cannot be seen' }[p.key])).filter(Boolean).join(' and ');
  F.unhealthy = F.blockedN + F.blindN + F.noteN;

  // the work board: every item, every pending decision and every blocking problem, each in exactly one group
  F.board = [];
  needsRows.forEach((r) => F.board.push({ group: 'waiting-you', type: r.type, key: r.id, row: r, item: r.item ? F.byId[r.item] : null }));
  blockedRows.forEach((r) => F.board.push({ group: 'blocked', type: r.type, key: r.id, row: r, item: r.type === 'item' ? F.byId[r.item] : null }));
  F.items.forEach((i) => { if (i.truth === 'waiting-you' || i.truth === 'failing') return; F.board.push({ group: i.group, type: 'item', key: i.item, item: i }); });
  F.boardItems = F.board.filter((r) => r.type === 'item' && r.item);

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
  const mv = F.firstRun ? [] : E.items?.atImplementWithAllGatesMetAndNoBlocker ?? [];
  const mFail = pre.filter((i) => i.failed.length), mMissing = pre.filter((i) => !i.rows.some((r) => r.name === 'prepush' && r.rec));
  const unrev = F.firstRun ? 0 : S.ledger.byOutcome.unreviewed ?? 0;
  F.runs = F.firstRun ? [] : S.runsNow;
  F.running = F.runs.filter((r) => r.status === 'in_progress');
  F.queuedRuns = F.runs.filter((r) => r.status !== 'in_progress');
  const todayRow = (kind, lvl, text, n, detail, key) => ({ kind, lvl, text, n, detail, key });
  F.plan = [
    todayRow('auto', 'L1', `Advance ${plural(mv.length, 'item', 'items')} whose current-stage checks are all met`, mv.length, mv.join(', '), 'advance'),
    todayRow('auto', 'L1', `Close ${plural(pre.length, 'item marked merged', 'items marked merged')} and list each one's checks not proven`, pre.length, 'Done when the item merges', 'close'),
    todayRow('claude', 'L2', `Diagnose ${plural(mFail.length, 'failed test before push', 'failed tests before push')} on items marked merged`, mFail.length, mFail.map((i) => i.item).join(', '), 'diag'),
    todayRow('claude', 'L2', `Check ${plural(mMissing.length, 'item marked merged', 'items marked merged')} that have no test-before-push record`, mMissing.length, mMissing.map((i) => i.item).join(', '), 'miss'),
    todayRow('claude', 'L2', `Judge ${plural(unrev, 'hub job', 'hub jobs')} not yet accepted (one batched request)`, unrev, 'Only when 5 or more wait', 'judge'),
    todayRow('you', 'L0', `Put ${plural(F.needsN, 'thing', 'things')} in Needs you`, F.needsN, 'Only decisions, approvals and live tests', 'desk'),
    todayRow('wait', 'L0', `Wait for ${plural(F.queuedRuns.length, 'GitHub run', 'GitHub runs')} to finish`, F.queuedRuns.length, 'Shown with the reason and the time to look again', 'wait'),
  ];
  if (F.conductorOn) {
    const done = F.verified.length;
    F.plan = F.plan.map((r) => ({ ...r, state: { advance: 'done', close: 'done', diag: 'queued', miss: 'queued', judge: 'queued', desk: 'you', wait: 'waiting' }[r.key] }));
    F.plan[0].detail = `${mv.length} advanced on the last pass (sample)`; F.plan[1].detail = `${done} of ${F.merged.length} now verified (sample)`;
  } else F.plan = F.plan.map((r) => ({ ...r, state: 'manual' }));
  F.ladder = [
    ['L0', 'Observe and plan', 'Dry-run plan only', 'release 1'], ['L1', 'Record observed checks, advance, link, close on merge', 'a week in shadow mode, 0 false advances', 'release 1'],
    ['L2', 'Act in a worktree, queue Claude requests, run implement and check jobs', 'L1 plus dispatcher tests', 'release 2'], ['L3', 'Merge a PR through the merge API when every check is satisfied at head', '10 correct merge plans in shadow mode, Opus review of the guard', 'release 3'],
    ['L4', 'Pull the next item (later)', 'a separate approval', 'not scheduled'], ['L5', 'Cut a release candidate on a schedule (later)', 'a separate approval', 'not scheduled'],
  ];
  F.level = F.conductorOn ? 'L1 (sample)' : 'none: the automatic mover is not built, every move is manual';
  F.ceiling = 'L3';

  // jobs: the snapshot keeps the latest 12 jobs and a summary of all of them. Counts come from the summary, the list is what exists.
  const led = F.firstRun ? { accepted: 0, reworked: 0, abandoned: 0, unreviewed: 0 } : S.ledger.byOutcome;
  F.ledgerN = F.firstRun ? 0 : S.ledger.entries;
  F.jobs = F.firstRun ? [] : S.ledger.recent.map((j) => ({ ...j, item: null, itemSource: 'The ledger row has no work item filled in, and nothing links hub jobs to work items yet (planned work).' }));
  if (F.conductorOn) {
    const ids = F.merged.map((m) => m.item);
    F.jobs = F.jobs.map((j, k) => ({ ...j, outcome: k < 9 ? 'accepted' : k < 11 ? 'reworked' : 'unreviewed', sampleOutcome: true, item: ids[k % Math.max(1, ids.length)] ?? null, itemSample: true, itemSource: 'Sample link: a finished automatic mover would write the work item into the ledger row.' }));
  }
  F.ledgerBy = F.conductorOn ? { accepted: 12, reworked: 3, abandoned: 2, unreviewed: 12 } : led;
  if (F.conductorOn) F.ledgerN = 29;
  F.jobsListed = F.jobs.length;
  F.hubWaiting = F.hub.waiting == null ? null : F.firstRun ? 0 : F.conductorOn ? 12 : F.hub.waiting;

  // proof, speed
  const prM = S.gateTimes.measured['Fast gate|pull_request'], ciM = S.gateTimes.measured['CI|push'], lim = S.gateTimes.limits;
  F.speedSample = sc === 'healthy';
  const fast = F.speedSample ? { ...prM, p90: 240, median: 150 } : prM, full = F.speedSample ? { ...ciM, p90: 720, median: 540 } : ciM;
  F.speed = [['Pull request check', fast, lim.fastGateSeconds, 'S1'], ['Full CI', full, lim.fullCiSeconds, 'S2']];
  F.prM = fast; F.lim = lim;
  F.level2 = F.loading ? 'loading' : F.firstRun ? 'first' : F.blockedN ? 'degraded' : F.needsN || F.notProvenN ? 'attention' : 'healthy';
  F.blockTop = blockedRows[0] ?? null;

  // actions the user can take now
  F.can = [];

  // activity feed
  const feed = [];
  F.items.forEach((i) => i.history.filter((h) => h.event !== 'initialized').forEach((h) => feed.push({ at: h.at, who: 'Factory', text: `${cutw(i.title, 40)}: ${h.event}${h.detail && !String(h.detail).startsWith('{') ? ', ' + cut(h.detail, 80) : ''}${i.priorApproval && /^(owner-approved|goldfish-review)/.test(String(h.detail ?? '')) ? ' (for the earlier build ' + i.priorApproval.hash8 + ', not this one)' : ''}`, item: i.item })));
  (R.rounds ?? []).forEach((r) => feed.push({ at: r.answeredAt, who: 'You', text: `Answered round ${r.id} of ${r.item} (${r.questions.length} questions)`, item: r.item }));
  store.events.forEach((e) => feed.push({ at: e.at, who: 'You', mine: true, text: eventText(e), item: e.item ?? null, eid: e.id }));
  feed.sort((a, b) => (a.at < b.at ? 1 : -1));
  // repeated lines with the same wording in the same minute are shown once with a count
  F.feed = [];
  feed.forEach((f) => { const l = F.feed.at(-1); if (l && l.who === f.who && l.text === f.text && l.at.slice(0, 16) === f.at.slice(0, 16)) l.n = (l.n ?? 1) + 1; else F.feed.push({ ...f, after: f.mine ? 'recorded in this browser' : Date.parse(f.at) > NOW ? 'recorded after the capture' : '' }); });
  F.touches = store.events.length;
  // Home: four columns (each item in exactly one), the delivered group line, the state line and the three footer numbers
  F.cols = { plan: [], build: [], check: [], done: [] };
  F.items.forEach((i) => { const p = itemPhrase(i); F.cols[colOf(i)].push({ ...i, phrase: p[0], tone: p[1], facts: cardFacts(i, p[1], F.conductorOn) }); });
  Object.entries(F.cols).forEach(([k, l]) => l.sort((a, b) => (k === 'done' ? (b.tone === 'failed') - (a.tone === 'failed') || b.facts.ts - a.facts.ts : PH_RANK[a.tone] - PH_RANK[b.tone] || b.facts.ts - a.facts.ts)));
  F.colN = Object.fromEntries(Object.entries(F.cols).map(([k, l]) => [k, l.length]));
  F.state = homeState(F);
  const spd = F.speed;
  F.activity = { known: F.gh === 'ok' && F.hub.ok, n: F.running.length + (F.hub.running ?? 0) + F.queuedRuns.length };
  F.three = {
    verified: { n: F.verified.length, m: F.merged.length },
    speed: F.firstRun ? { st: 'none' } : F.gh !== 'ok' ? { st: 'unknown', pr: spd[0][1].p90, ci: spd[1][1].p90 } : { st: 'ok', pr: spd[0][1].p90, ci: spd[1][1].p90, limPr: spd[0][2], limCi: spd[1][2], over: spd[0][1].p90 > spd[0][2] || spd[1][1].p90 > spd[1][2] },
    hands: F.conductorOn ? { st: 'sample', text: '70%' } : { st: 'none' },
  };
  // one table of every headline figure, so a sample state can say which ones it invented (any figure that differs from the real state)
  const recs = rowsRecorded(F);
  F.fig = { needs: F.needsN, decisions: F.decPending, blocked: F.blockedShow, doing: F.running.length + (F.hub.running ?? 0) + F.queuedRuns.length, delivered: F.merged.length, verified: F.verified.length, board: F.board.length, mergedUnv: F.mergedUnv.length, inProg: F.inProg.length + F.stale.length, jobs: F.hubWaiting == null ? '?' : F.hubWaiting, evidence: recs.filter((r) => r.state === 'fail').length, evRecs: recs.length, evOpen: recs.filter((r) => EV_RESOLVES(r.ev.kind)).length, health: F.unhealthy, prMerged: F.mergedPr.length, colPlan: F.colN.plan, colBuild: F.colN.build, colCheck: F.colN.check, colDone: F.colN.done, hands: F.three.hands.text ?? 'none' };
  F.real = sc === 'real' ? F : model('real');
  return F;
}
function reqStatus(r) { const s = evs('req-status').filter((e) => e.rid === r.rid).at(-1); return s ? s.status : r.kind === 'run' ? 'working' : 'queued'; }
function eventText(e) {
  switch (e.type) {
    case 'approve': return `Approved ${e.item} at revision ${String(e.hash).slice(0, 12)}`;
    case 'changes': return `Requested changes to ${e.item}: ${cut(e.reason, 90)}`;
    case 'answer': return `Answered ${e.round}${e.picks ? ' (' + Object.keys(e.picks).length + ' questions)' : ''}`;
    case 'sim-answer': return `Prototype control: the answer file for ${e.round} arrived`;
    case 'request': return `${e.kind === 'run' ? 'Saved a run (prototype, nothing executed)' : 'Asked Claude'}: ${cut(e.title, 80)}`;
    case 'req-status': return `Preview: request ${e.rid} shown as ${e.status}`;
    case 'recovery-ack': return `Acknowledged recovery: ${e.what}`;
    default: return e.type;
  }
}
