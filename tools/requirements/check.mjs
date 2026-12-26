#!/usr/bin/env node
// Release-scope reconciliation: completeness BEFORE correctness.
// A release may not be cut while anything committed to it is absent from the code or from the built artifact.
// It does not look at tests or at the screens that exist; it starts from what SHOULD exist.
//   node tools/requirements/check.mjs --rc 91 [--exe path/to/unravis.exe] [--blackbox-exe path/to/unravis-blackbox.exe] [--scope docs/requirements/rc-scope.json] [--ref HEAD] [--files-from-ref <sha>] [--json]
// --files-from-ref reads the backlog and the scope file from that commit instead of the working tree.
// Rules:
//   S1 every backlog item whose tag says rc.N is in the scope file for rc.N, or has a cited deferral (owner message id).
//   S2 every scope item is implemented: a commit whose subject names the id and changes non-doc, non-test code is on the ref.
//   S3 every marker of every scope item (UI string, CLI verb, route) is present in the built artifact (--exe).
//   S4 every deferral and every scope approval cites an owner message id (cmsg_...) so "approved" is never a claim.
//   S0 the scope file exists and declares this rc at all (an undeclared scope is not an empty scope).
//   S7 a backlog item ticked done for rc.N must be in the scope with markers, and a scope item's `absent` strings (a wrong default, a removed option) must NOT be in the artifact.
//   S8 regression ratchet: every marker in docs/requirements/shipped-markers.json (features already delivered and seen in a real build) must still be in the artifact; a delivered feature cannot silently disappear.
//   S5 prototype coverage may not fall below docs/requirements/screens.json baselines; mustHave strings must be present.
//      A screen's `deviations` list names approved text the artifact leaves out on purpose, each with `why` and `cite` (an owner
//      message id or the prototype's own "not part of the product" marker). It changes no percentage; each entry must be text the
//      prototype shows and still be missing from the artifact, so a stale or invented entry fails.
import { readFileSync, existsSync, mkdtempSync, writeFileSync, rmSync, readdirSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { blCommits, parseBacklog, git } from './lib/sources.mjs';
import { coverage, extractStrings, loadHaystack, norm } from './proto-coverage.mjs';

export const normalizeMarker = m => String(m).toLowerCase().replace(/\s+/g, ' ');

export function check({ rc, exe, scopePath = 'docs/requirements/rc-scope.json', ref = 'HEAD', screensPath = 'docs/requirements/screens.json', backlogPath = 'docs/BACKLOG.md', commits, blackboxExe, appSourceDirs = ['web/src', 'cmd/audit-explorer', 'internal/server'], requireArtifact = false, only = null, shippedPath = 'docs/requirements/shipped-markers.json' }) {
  const problems = [];
  const on = r => !only || only.includes(r);
  const scopeAll = existsSync(scopePath) ? JSON.parse(readFileSync(scopePath, 'utf8')) : {};
  if (on('S0') && !existsSync(scopePath)) problems.push({ rule: 'S0', id: `rc.${rc}`, msg: `scope file ${scopePath} does not exist: nothing is declared for rc.${rc}` });
  else if (on('S0') && !scopeAll[`rc.${rc}`]) problems.push({ rule: 'S0', id: `rc.${rc}`, msg: `${scopePath} has no entry for rc.${rc}: declare its scope (an empty list is a decision, an absent one is a gap)` });
  const scope = scopeAll[`rc.${rc}`] ?? { items: [], deferrals: [] };
  const inScope = new Map(scope.items.map(i => [i.id, i]));
  const deferred = new Map((scope.deferrals ?? []).map(d => [d.id, d]));
  const bc = commits ?? (on('S2') ? blCommits(ref, new Map()) : new Map()); // git history only when S2 asks for it (it is the slow part)
  const backlog = parseBacklog(backlogPath);
  const cmsg = v => typeof v === 'string' && /^cmsg_[A-Za-z0-9]+$/.test(v);
  // S1
  for (const it of backlog) if (on('S1') && it.targetRc === rc && !it.ticked && !inScope.has(it.id) && !deferred.has(it.id))
    problems.push({ rule: 'S1', id: it.id, msg: `${it.id} is tagged rc.${rc} in the backlog but is neither in the rc.${rc} scope nor deferred with an owner citation (silently omitted)` });
  // S7a: a done-claim with nothing that can be checked
  for (const it of backlog) if (on('S7') && it.targetRc === rc && it.ticked && !inScope.has(it.id) && !deferred.has(it.id))
    problems.push({ rule: 'S7', id: it.id, msg: `${it.id} is ticked done for rc.${rc} but is not in the rc.${rc} scope with markers, so nothing proves it shipped (a false completion claim cannot be told from a true one)` });
  // S4
  const ownerIds = new Set(backlog.filter(b => b.ownerAsk).map(b => b.id));
  for (const d of scope.deferrals ?? []) if (on('S4') && !cmsg(d.ref) && !(d.ref === 'agent-plan' && !ownerIds.has(d.id))) problems.push({ rule: 'S4', id: d.id, msg: `deferral of ${d.id} cites no owner message id (cmsg_...); only an item the owner never asked for may be deferred as ref "agent-plan"` });
  for (const i of scope.items) if (on('S4') && !cmsg(i.approvedRef)) problems.push({ rule: 'S4', id: i.id, msg: `scope item ${i.id} cites no owner message id as its approval (approvedRef)` });
  // S2 / S3
  const hay = exe && existsSync(exe) ? loadHaystack(exe) : null;
  // A scope or shipped item with "artifact": "blackbox" is text of the recorder's own program, which the app never contains: its markers
  // are read in unravis-blackbox.exe instead (rc.106). The default is the app alone, so the recorder never vouches for a missing app string.
  const bbHay = blackboxExe && existsSync(blackboxExe) ? loadHaystack(blackboxExe) : null;
  const hayOf = i => i.artifact === undefined ? hay : i.artifact === 'blackbox' ? bbHay : null;
  // Text the app's own source also holds could be an app feature wearing the recorder flag, whether or not the app still carries it.
  let appSrc = null;
  const appText = () => appSrc ??= appSourceDirs.filter(existsSync).flatMap(d => readdirSync(d, { recursive: true }).filter(f => /\.(go|ts|svelte)$/.test(f) && !/(_test\.go|\.test\.ts)$/.test(f)).map(f => normalizeMarker(readFileSync(`${d}/${f}`, 'utf8')))).join('\n');
  const badArtifact = i => {
    if (i.artifact === undefined) return false;
    if (i.artifact !== 'blackbox') problems.push({ rule: 'S3', id: i.id, msg: `${i.id}: unknown artifact "${i.artifact}" (only "blackbox", or none for the app)` });
    else if (requireArtifact && !bbHay) problems.push({ rule: 'S3', id: i.id, msg: `${i.id} is checked in the recorder program, which ${blackboxExe ? `"${blackboxExe}" does not exist or has no readable text` : 'was not given (--blackbox-exe)'}` });
    else {
      const shared = (i.markers ?? []).filter(m => appText().includes(normalizeMarker(m)));
      for (const m of shared) problems.push({ rule: 'S3', id: i.id, msg: `${i.id}: "${m}" is also in the app's source, so it cannot be checked as recorder text` });
      return shared.length > 0;
    }
    return true;
  };
  // With --require-artifact a missing or unreadable exe is a problem in itself: otherwise S5, S7 (absent strings) and S8 would pass
  // without looking at anything, and S3 too whenever the scope has no markers.
  // Only when a check that reads the artifact is selected: `--only S1` asks nothing of it.
  if (requireArtifact && !hay && ['S3', 'S5', 'S7', 'S8'].some(on)) problems.push({ rule: 'S3', id: `rc.${rc}`, msg: `the built artifact ${exe ? `"${exe}" does not exist or has no readable text` : 'was not given (--exe)'}, so nothing could be checked against it` });
  for (const i of scope.items) {
    if (on('S2') && i.kind !== 'doc' && /^BL-/.test(i.id)) {
      const c = (bc.get(i.id) ?? []).filter(x => x.code > 0 && x.inSubject);
      if (!c.length) problems.push({ rule: 'S2', id: i.id, msg: `${i.id} (${i.title ?? ''}) has no implementing commit: nothing in code changed under a commit that names it` });
    }
    const h = hayOf(i);
    if (['S3', 'S7'].some(on) && badArtifact(i)) continue;
    if (on('S7')) for (const m of i.absent ?? []) if ([hay, bbHay].some(x => x?.includes(normalizeMarker(m)))) problems.push({ rule: 'S7', id: i.id, msg: `${i.id}: "${m}" must NOT be in the built artifact (a wrong default or a removed choice is still there)` });
    if (!on('S3')) continue;
    for (const m of i.markers ?? []) {
      if (!h) { if (requireArtifact) problems.push({ rule: 'S3', id: i.id, msg: `${i.id}: marker "${m}" cannot be checked, no --exe given` }); continue; }
      const n = normalizeMarker(m);
      if (!h.includes(n)) problems.push({ rule: 'S3', id: i.id, msg: `${i.id}: "${m}" is not in the built artifact` });
    }
    if (!(i.markers ?? []).length && i.kind !== 'doc') problems.push({ rule: 'S3', id: i.id, msg: `${i.id} has no markers: say which UI string, CLI verb or route proves it shipped` });
  }
  // S8
  if (on('S8') && hay && existsSync(shippedPath)) for (const i of JSON.parse(readFileSync(shippedPath, 'utf8')).items ?? []) for (const m of (badArtifact(i) ? [] : i.markers ?? []))
    if (hayOf(i) && !hayOf(i).includes(normalizeMarker(m))) problems.push({ rule: 'S8', id: i.id, msg: `${i.id}: "${m}" shipped before and is no longer in the built artifact (a regression of delivered work)` });
  // S5
  if (on('S5') && hay && existsSync(screensPath)) for (const s of JSON.parse(readFileSync(screensPath, 'utf8')).screens ?? []) {
    if (!existsSync(s.prototype)) { problems.push({ rule: 'S5', id: s.slug, msg: `${s.slug}: prototype file ${s.prototype} is missing` }); continue; }
    const r = coverage(s.prototype, hay);
    if (r.pct < s.minPct) problems.push({ rule: 'S5', id: s.slug, msg: `${s.slug}: only ${r.pct}% of the approved prototype's text is in the artifact (baseline ${s.minPct}%)` });
    for (const m of s.mustHave ?? []) if (!hay.includes(m.toLowerCase())) problems.push({ rule: 'S5', id: s.slug, msg: `${s.slug}: approved text "${m}" is not in the artifact` });
    const shown = extractStrings(readFileSync(s.prototype, 'utf8'));
    const left = new Set(r.missingStrings.map((m) => norm(m.replace(/<[^>]+>/g, ' '))));
    for (const d of s.deviations ?? []) {
      const n = norm(String(d.text ?? '').replace(/<[^>]+>/g, ' '));
      if (!String(d.why ?? '').trim() || !String(d.cite ?? '').trim()) problems.push({ rule: 'S5', id: s.slug, msg: `${s.slug}: deviation "${d.text}" needs a why and a cite` });
      if (!shown.has(n)) problems.push({ rule: 'S5', id: s.slug, msg: `${s.slug}: deviation "${d.text}" is not text the prototype shows` });
      else if (!left.has(n)) problems.push({ rule: 'S5', id: s.slug, msg: `${s.slug}: deviation "${d.text}" is in the artifact now; take it off the list` });
    }
  }
  return problems;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const a = process.argv.slice(2); const g = (k, d) => (a.includes(k) ? a[a.indexOf(k) + 1] : d);
  const rcArg = g('--rc'); const rc = rcArg === 'auto' ? Math.max(0, ...git('tag', '--list', 'v0.1.0-rc.*').split('\n').map(t => Number(t.split('rc.')[1])).filter(Number.isFinite)) + 1 : Number(rcArg); if (!rc) { console.error('usage: check.mjs --rc <n> [--exe <unravis.exe>] [--scope file] [--backlog file] [--screens file] [--ref ref] [--files-from-ref sha] [--only S1,S3] [--json]'); process.exit(2); }
  const only = g('--only') ? g('--only').split(',') : null;
  let scopePath = g('--scope', 'docs/requirements/rc-scope.json'), backlogPath = g('--backlog', 'docs/BACKLOG.md');
  const from = g('--files-from-ref');
  if (a.includes('--files-from-ref')) {
    // Exit 2, never 1: "could not read the commit" must not look like "the chain is broken".
    let dir;
    try {
      if (!/^[0-9a-f]{7,40}$/.test(from ?? '')) throw new Error('--files-from-ref needs a commit sha');
      dir = mkdtempSync(join(tmpdir(), 'req-check-'));
      process.on('exit', () => rmSync(dir, { recursive: true, force: true }));
      const copy = (repoPath, name) => { const text = git('show', `${from}:${repoPath}`); if (!text) throw new Error(`${repoPath} is not readable at ${from}`); const f = join(dir, name); writeFileSync(f, text); return f; };
      scopePath = copy(scopePath, 'rc-scope.json'); backlogPath = copy(backlogPath, 'BACKLOG.md');
    } catch (e) { console.error(`check.mjs could not judge: ${e.message}`); process.exit(2); }
  }
  const p = check({ rc, exe: g('--exe'), blackboxExe: g('--blackbox-exe'), scopePath, ref: g('--ref', 'HEAD'), backlogPath, shippedPath: g('--shipped', 'docs/requirements/shipped-markers.json'), screensPath: g('--screens', 'docs/requirements/screens.json'), requireArtifact: a.includes('--require-artifact'), only });
  if (a.includes('--json')) console.log(JSON.stringify(p, null, 1)); else for (const x of p) console.error(`${x.rule} ${x.msg}`);
  console.log(p.length ? `rc.${rc} scope check FAILED: ${p.length} problem(s)` : `rc.${rc} scope check passed`);
  process.exit(p.length ? 1 : 0);
}
