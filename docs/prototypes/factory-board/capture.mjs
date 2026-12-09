// Captures a REAL snapshot of the factory for the board prototype. Read-only: reads .forge state files,
// the factory status files, the Runner Hubs (GET only), and GitHub (gh, read-only). Writes capture/snapshot.json.
// Usage: node capture.mjs [--root <repo with .forge>]   (run on nachi's PC)
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const repo = path.resolve(here, '..', '..', '..');
const argRoot = process.argv.indexOf('--root');
const root = argRoot > 0 ? path.resolve(process.argv[argRoot + 1]) : repo;
const { listItems, readState, unmetGates } = await import(new URL('file:///' + path.join(repo, 'tools/factory/lib/state.mjs').replace(/\\/g, '/')));
const { loadRemoteHub, loadLocalHub, hubGet } = await import(new URL('file:///' + path.join(repo, 'tools/factory/sweep/hub-jobs.mjs').replace(/\\/g, '/')));
const stagesCfg = JSON.parse(fs.readFileSync(path.join(repo, 'tools/factory/stages.json'), 'utf8'));
const GH = 'abhinavjp/unravis';
const gh = (args) => { try { return JSON.parse(execFileSync('gh', args, { encoding: 'utf8', timeout: 60000, maxBuffer: 1 << 26 })); } catch (e) { return { __error: String(e.message).slice(0, 120) }; } };
const jf = (f) => { try { return JSON.parse(fs.readFileSync(f, 'utf8')); } catch { return null; } };
const secs = (a, b) => (a && b ? (Date.parse(b) - Date.parse(a)) / 1000 : null);
const q = (xs, p) => { if (!xs.length) return null; const s = [...xs].sort((a, b) => a - b); return s[Math.min(s.length - 1, Math.floor(p * s.length))]; };

const out = { repo: GH, capturedAt: new Date().toISOString(), host: os.hostname(), sources: {} };

// 1. Work items
const items = [];
for (const name of listItems(root)) {
  let s; try { s = readState(root, name); } catch { continue; }
  const gates = Object.entries(s.stages).flatMap(([stage, v]) => v.gates.map((g) => ({ stage, name: g.name, result: g.result, at: g.at, note: g.note ?? '', rev: g.rev ?? null })));
  const openBlockers = s.blockers.filter((b) => !b.resolvedAt).map((b) => ({ id: b.id, text: b.text, since: b.since }));
  items.push({
    item: s.item, title: s.title, stage: s.stage,
    stages: Object.fromEntries(Object.entries(s.stages).map(([k, v]) => [k, v.status])),
    stageUpdatedAt: s.stages[s.stage]?.updatedAt ?? null,
    unmet: unmetGates(s), blockers: openBlockers, links: s.links ?? {},
    gates, handoff: s.handoff ? { summary: s.handoff.summary, next: s.handoff.next } : null,
    lastEventAt: s.history.at(-1)?.at ?? null,
    history: s.history.slice(-40).map((h) => ({ at: h.at, event: h.event, stage: h.stage, detail: String(h.detail ?? '').slice(0, 140) })),
    decisions: (s.decisions ?? []).map((d) => ({ id: d.id, status: d.status ?? null, text: String(d.text ?? d.question ?? '').slice(0, 120) })),
  });
}
out.items = items;
out.stageOrder = stagesCfg.order; out.requiredGates = stagesCfg.requiredGates; out.optionalStages = stagesCfg.optional;
out.sources.items = `${items.length} state.json files under ${path.relative(repo, root) || '.'}/.forge`;

// 2. PR state for linked PRs and all open PRs
const open = gh(['pr', 'list', '--repo', GH, '--state', 'open', '--limit', '40', '--json', 'number,title,headRefName,baseRefName,isDraft,updatedAt,createdAt,statusCheckRollup']);
out.sourceStatus = { gh: Array.isArray(open) ? 'ok' : 'error' };
out.openPrs = Array.isArray(open) ? open.map((p) => {
  const checks = (p.statusCheckRollup || []).filter((c) => c.__typename === 'CheckRun' || c.status);
  const done = checks.filter((c) => c.status === 'COMPLETED');
  return { number: p.number, title: p.title, branch: p.headRefName, base: p.baseRefName, draft: p.isDraft, updatedAt: p.updatedAt, createdAt: p.createdAt,
    checks: { total: checks.length, done: done.length, failed: done.filter((c) => !['SUCCESS', 'SKIPPED', 'NEUTRAL'].includes(c.conclusion)).length } };
}) : [];
const prState = {};
for (const it of items) {
  const n = it.links?.pr; if (!n || prState[n]) continue;
  const v = gh(['pr', 'view', String(n), '--repo', GH, '--json', 'state,mergedAt,title,baseRefName']);
  prState[n] = v.__error ? { state: 'UNKNOWN' } : { state: v.state, mergedAt: v.mergedAt, base: v.baseRefName };
}
out.prState = prState;

// 3. Gate times vs limits (real runs on GitHub)
const wall = {};
for (const [wf, ev] of [['Fast gate', 'pull_request'], ['CI', 'push']]) {
  const runs = gh(['run', 'list', '--repo', GH, '--workflow', wf, '--event', ev, '--status', 'completed', '--limit', '30', '--json', 'conclusion,startedAt,updatedAt,createdAt']);
  const xs = Array.isArray(runs) ? runs.filter((r) => ['success', 'failure'].includes(r.conclusion)).map((r) => secs(r.startedAt, r.updatedAt)).filter((x) => x != null && x > 0) : [];
  wall[`${wf}|${ev}`] = { n: xs.length, median: q(xs, 0.5), p90: q(xs, 0.9), max: q(xs, 1), last: xs[0] ?? null, samples: xs.slice(0, 20) };
}
out.gateTimes = { limits: { fastGateSeconds: 300, fullCiSeconds: 900, source: "nachi's SLA: per-PR gate 5 min, full CI 15 min" }, measured: wall };
// currently running or queued workflow runs
const live = gh(['run', 'list', '--repo', GH, '--limit', '30', '--json', 'workflowName,status,event,headBranch,startedAt,createdAt']);
out.runsNow = Array.isArray(live) ? live.filter((r) => ['in_progress', 'queued', 'pending'].includes(r.status)).map((r) => ({ workflow: r.workflowName, status: r.status, event: r.event, branch: r.headBranch, startedAt: r.startedAt })) : [];

// 4. Factory status files (watchdog, sweep, ledger, usage)
const fdir = path.join(process.env.LOCALAPPDATA || '', 'Unravis', 'factory');
out.factoryStatus = jf(path.join(fdir, 'status.json'));
out.escalation = jf(path.join(fdir, 'escalation.json'));
out.watchdog = jf(path.join(fdir, 'watchdog.json'));
try {
  const lines = fs.readFileSync(path.join(fdir, 'watchdog.log'), 'utf8').trim().split(/\r?\n/);
  out.watchdogLastRun = JSON.parse(lines.at(-1));
  out.watchdogRuns24h = lines.length;
} catch { out.watchdogLastRun = null; }
const ledger = [];
for (const f of [path.join(repo, 'docs/factory/ledger.jsonl'), path.join(fdir, 'ledger-auto.jsonl')]) {
  try { for (const l of fs.readFileSync(f, 'utf8').split('\n')) if (l.trim()) ledger.push(JSON.parse(l)); } catch { /* missing */ }
}
const d24 = Date.now() - 864e5;
out.ledger = { entries: ledger.length, count24h: ledger.filter((e) => Date.parse(e.at) > d24).length, byOutcome: ledger.reduce((a, e) => ((a[e.outcome] = (a[e.outcome] || 0) + 1), a), {}),
  recent: ledger.sort((a, b) => (a.at < b.at ? 1 : -1)).slice(0, 12).map((e) => ({ id: e.id, at: e.at, lane: e.lane, model: e.model, outcome: e.outcome, seconds: e.elapsedSeconds, tokensOut: e.tokensOut, task: String(e.task).slice(0, 60) })) };

// 5. Hubs
const hubs = {};
for (const [name, hub] of [['local', loadLocalHub()], ['remote', loadRemoteHub().hub]]) {
  if (!hub) { hubs[name] = { reachable: false, reason: 'no credentials' }; continue; }
  const [busy, jobs] = await Promise.all([hubGet(hub, '/api/busy', { retryMs: 500 }), hubGet(hub, '/api/jobs?limit=60', { retryMs: 500 })]);
  if (!busy.ok && !jobs.ok) { hubs[name] = { reachable: false, reason: busy.reason }; continue; }
  const list = jobs.ok ? (jobs.data.items || []) : [];
  const now = Date.now() / 1000;
  const mine = list.filter((j) => j.owner === 'claude-code');
  hubs[name] = {
    reachable: true, busy: busy.ok ? !!busy.data.busy : null,
    runningNow: list.filter((j) => ['running', 'queued', 'claimed'].includes(j.status)).map((j) => ({ id: j.id, lane: j.lane, status: j.status, owner: j.owner, startedAgoSec: j.started ? Math.round(now - j.started) : null })),
    last60: { total: list.length, owners: list.reduce((a, j) => ((a[j.owner || '(none)'] = (a[j.owner || '(none)'] || 0) + 1), a), {}) },
    claudeCode: { total: mine.length, byStatus: mine.reduce((a, j) => ((a[j.status] = (a[j.status] || 0) + 1), a), {}),
      recent: mine.slice(0, 8).map((j) => ({ id: j.id, lane: j.lane, status: j.status, seconds: j.finished && j.started ? Math.round(j.finished - j.started) : null, finishedAgoMin: j.finished ? Math.round((now - j.finished) / 60) : null })) },
  };
}
out.hubs = hubs;

// 6. Automation map (which gates are recorded by a tool vs by hand), from the real gate notes
const byGate = {};
for (const it of items) for (const g of it.gates) {
  const k = g.name; const e = (byGate[k] ||= { stage: g.stage, auto: 0, backfill: 0, hand: 0, total: 0 });
  e.total++;
  if (/recorded by tools\//.test(g.note)) e.auto++; else if (/backfill/.test(g.note)) e.backfill++; else e.hand++;
}
out.gateRecording = byGate;
out.syncFlags = ['prepush', 'completeness', 'fidelity', 'ci'];

fs.mkdirSync(path.join(here, 'capture'), { recursive: true });
fs.writeFileSync(path.join(here, 'capture', 'snapshot.json'), JSON.stringify(out, null, 1));
console.log('items', items.length, '| open PRs', out.openPrs.length, '| hubs', Object.entries(hubs).map(([k, v]) => `${k}:${v.reachable}`).join(','), '| runs now', out.runsNow.length);
