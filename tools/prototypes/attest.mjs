import { readFileSync, writeFileSync, mkdirSync, existsSync, readdirSync } from 'node:fs';
import { execFileSync } from 'node:child_process';
import { dirname, join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { treeHash, sha256 } from './treehash.mjs';
import { verdictKey } from './gate/runtime.mjs';
// The gate writes report.json (states, summary, uncoveredControls, capsHit, deviations) and verdicts.json (one entry per state,
// keyed by verdictKey). A flat report ({ states: N, pass, fail, ... } with a list of verdicts) is still read, for the unit test.
export function buildAttestation(screen, report, verdicts, reportDir, packets, reviewScopeApproved = false) {
  const real = Array.isArray(report.states);
  // The counts come from the states themselves, not from the summary a report carries about them.
  const count = (status) => real ? report.states.filter((state) => state.status === status).length : 0;
  const g = real ? { ...report.summary, pass: count('PASS'), fail: count('FAIL'), missing: count('MISSING'), unreproducible: count('UNREPRODUCIBLE'),
    uncoveredControls: report.uncoveredControls?.length, capsHit: report.capsHit?.length } : report;
  const states = real ? report.states.length : g.states;
  let values, stale; // stale: the first state whose verdict was given for other pictures than its current ones
  if (real) {
    if (report.mode !== 'compare' || report.incomplete) throw new Error('the report is a partial or enumerate-only run');
    if (screen.prototype && report.protoSha256 !== sha256(readFileSync(screen.prototype))) throw new Error('the report was made for a different prototype than the one on disk');
    // A run that reused earlier states is attested only if every part of "nothing else changed" came from git: a hand-written list of changed files
    // (--changed-files) or a dirty working tree is not evidence, and the run must have been made at the commit being attested.
    if (report.incremental?.used) {
      if (report.incremental.changedSource !== 'git') throw new Error('a run that reused states from a hand-written changed-files list cannot be attested; run it again without --changed-files');
      if (report.builtDirty !== false) throw new Error('a run that reused states was made from a dirty working tree');
      if (report.builtCommit !== execFileSync('git', ['rev-parse', 'HEAD'], { encoding: 'utf8', windowsHide: true }).trim()) throw new Error('a run that reused states was made at another commit than HEAD');
    }
    // A verdict counts only for the state it is keyed by, and only when it was given for that state's current pictures: a stale
    // verdict whose hashes happen to equal another state's (two states that render alike) is not a review of this one.
    values = report.states.map((state) => {
      const v = verdicts?.[verdictKey(state)];
      if (v && v.pairHash && v.builtHash && v.pairHash === state.pairHash && v.builtHash === state.builtHash) return v.verdict;
      if (v && stale === undefined) stale = verdictKey(state);
      return undefined;
    });
  } else {
    const list = Array.isArray(verdicts) ? verdicts : Array.isArray(verdicts.verdicts) ? verdicts.verdicts : null;
    if (!list) throw new Error('state and verdict counts must agree and be positive');
    values = list.map((v) => typeof v === 'string' ? v : v.verdict);
  }
  if (!Number.isInteger(states) || states <= 0 || values.length !== states) throw new Error('state and verdict counts must agree and be positive');
  const gate = { states, pass: g.pass, fail: g.fail, missing: g.missing, unreproducible: g.unreproducible, uncoveredControls: g.uncoveredControls, capsHit: g.capsHit, verdictsMatches: values.filter((v) => v === 'matches').length, verdictsStructural: values.filter((v) => v === 'structural').length, verdictsTotal: values.length };
  if (!Number.isInteger(gate.pass) || gate.pass < 0 || ['fail', 'missing', 'unreproducible', 'uncoveredControls', 'capsHit'].some((k) => gate[k] !== 0) || gate.verdictsMatches + gate.verdictsStructural !== gate.verdictsTotal) throw new Error('report is not clean or some verdicts are neither matches nor structural' +
    (stale === undefined ? '' : `; the verdict for state ${stale} was given for other pictures than that state's current ones (stale)`));
  if (gate.verdictsStructural > 0) { if (reviewScopeApproved !== true) throw new Error('structural verdicts need an approved review scope (reviewScopeApproved in the gate module)'); gate.reviewScopeApproved = true; }
  const deviations = report.deviations ?? [];
  if (deviations.some((d) => d.approved !== true)) throw new Error('a deviation is still awaiting approval: ' + deviations.filter((d) => d.approved !== true).map((d) => d.id).join(', '));
  return { slug: screen.slug, prototypeSha256: sha256(readFileSync(screen.prototype)), builtTreeHash: treeHash(screen.builtGlobs, 'HEAD'), generatedAt: new Date().toISOString(), gate, deviations, reportDir, ...(packets ? { packets } : {}) };
}
// Every work packet of a screen must be a hub job (hubJob), or a recorded lapse (strike file id) plus a hub review job (hubReviewJob).
const isJobId = (n) => Number.isInteger(n) && n > 0;
export function checkPackets(screen, driftDir = 'docs/prototypes/drift') {
  const path = screen.packets ?? screen.attestation?.replace(/\.attest\.json$/, '.packets.json');
  if (!path) throw new Error(`screen ${screen.slug}: no packets ledger path (set "packets" in the registry)`);
  if (!existsSync(path)) throw new Error(`packets ledger missing: ${path}`);
  const ledger = JSON.parse(readFileSync(path, 'utf8'));
  const rows = ledger.packets;
  if (!Array.isArray(rows) || rows.length === 0) throw new Error(`packets ledger has no packets: ${path}`);
  const strikeIds = new Set();
  if (existsSync(driftDir)) for (const f of readdirSync(driftDir).filter((f) => f.endsWith('.md'))) {
    const id = /^id:\s*(\S+)\s*$/m.exec(/^---\r?\n([\s\S]*?)\r?\n---/.exec(readFileSync(join(driftDir, f), 'utf8'))?.[1] ?? '')?.[1];
    if (id && f.startsWith(id)) strikeIds.add(id);
  }
  let withHubJob = 0, withLapse = 0;
  for (const [i, row] of rows.entries()) {
    const name = `packet ${row?.id ?? '#' + (i + 1)}`;
    if (isJobId(row?.hubJob)) { withHubJob++; continue; }
    if (row?.hubJob !== undefined) throw new Error(`${name}: hubJob must be a positive integer job id`);
    if (typeof row?.lapse !== 'string' || !isJobId(row?.hubReviewJob)) throw new Error(`${name}: needs hubJob, or lapse (strike id) with hubReviewJob (positive integer)`);
    if (!strikeIds.has(row.lapse)) throw new Error(`${name}: lapse ${row.lapse} has no strike file in ${driftDir}`);
    withLapse++;
  }
  return { count: rows.length, withHubJob, withLapse };
}
export async function main(args) {
  if (args.length !== 4 || args[0] !== '--slug' || args[2] !== '--report-dir') throw new Error('usage: attest.mjs --slug <slug> --report-dir <dir>');
  const screen = JSON.parse(readFileSync('docs/prototypes/registry.json')).screens.find(s => s.slug === args[1]);
  if (!screen) throw new Error(`unknown screen: ${args[1]}`);
  const report = JSON.parse(readFileSync(join(args[3], 'report.json')));
  const verdicts = JSON.parse(readFileSync(join(args[3], 'verdicts.json')));
  const packets = checkPackets(screen);
  const reviewScopeApproved = (await import(new URL('./gates/' + screen.slug + '/index.mjs', import.meta.url).href).catch(() => ({}))).reviewScopeApproved === true;
  const attestation = buildAttestation(screen, report, verdicts, args[3], packets, reviewScopeApproved);
  mkdirSync(dirname(screen.attestation), { recursive: true });
  writeFileSync(screen.attestation, JSON.stringify(attestation, null, 2) + '\n');
  console.log(`wrote ${screen.attestation}`);
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) { try { await main(process.argv.slice(2)); } catch (e) { console.error(e.message); process.exitCode = 1; } }
