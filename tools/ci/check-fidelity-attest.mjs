import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
import { matches, sha256, treeHash } from '../prototypes/treehash.mjs';
const git = (...args) => execFileSync('git', args, { windowsHide: true, maxBuffer: 128 * 1024 * 1024, stdio: ['ignore','pipe','pipe'] });
const waiverReason = (body, prefix) => { const l = body.split(/\r?\n/).find(l => l.startsWith(prefix) && /^\s|$/.test(l.slice(prefix.length))); return l === undefined ? undefined : l.slice(prefix.length).trim(); };
export function check({ base, head, body = '' }) {
  const registry = JSON.parse(readFileSync('docs/prototypes/registry.json'));
  const changed = git('diff', '--name-only', '--no-renames', '-z', `${base}...${head}`).toString().split('\0').filter(Boolean);
  const touched = registry.screens.filter(s => changed.some(p => p === s.prototype || s.builtGlobs.some(g => matches(p, g))));
  if (!touched.length) { console.log('no approved-prototype screen touched'); return 0; }
  let errors = 0;
  const fix = 'run the gate, review every pair, then node tools/prototypes/attest.mjs --slug <slug> --report-dir <dir>';
  const specsChanged = changed.some(p => p.startsWith('tools/e2e/specs/'));
  const specsReason = waiverReason(body, 'specs-unchanged:');
  for (const s of touched) {
    if (!specsChanged && !specsReason) { console.error(`${s.slug}: the built screen changed but no file under tools/e2e/specs/ did; update the e2e specs, or add a line 'specs-unchanged: <reason>' to the PR body`); errors++; }
    const reason = waiverReason(body, `Fidelity-Waiver: ${s.slug}`);
    if (reason !== undefined) {
      if (reason) { console.log(`WARNING: FIDELITY WAIVER for ${s.slug}: ${reason}`); continue; }
      console.error(`${s.slug}: fidelity waiver has no reason; ${fix}`); errors++; continue;
    }
    const problem = text => { console.error(`${s.slug}: ${text}; ${fix}`); errors++; };
    let a;
    try { a = JSON.parse(git('show', `${head}:${s.attestation}`).toString()); }
    catch { problem('the built screen changed but the fidelity attestation is missing or invalid'); continue; }
    if (a.slug !== s.slug) problem('attestation slug does not match');
    const prototype = sha256(git('show', `${head}:${s.prototype}`));
    const built = treeHash(s.builtGlobs, head);
    if (a.prototypeSha256 !== prototype) problem(`prototype attestation stale (hash ${a.prototypeSha256} vs ${prototype})`);
    if (a.builtTreeHash !== built) problem(`built screen attestation stale (hash ${a.builtTreeHash} vs ${built})`);
    for (const k of ['fail','missing','unreproducible','uncoveredControls','capsHit']) if (a.gate?.[k] !== 0) problem(`not clean: ${String(a.gate?.[k])} ${k}`);
    const g = a.gate;
    if (!Number.isInteger(g?.verdictsTotal) || g.verdictsTotal <= 0 || (g.verdictsMatches ?? 0) + (g.verdictsStructural ?? 0) !== g.verdictsTotal) problem('not clean: verdicts do not all match');
    else if (g.verdictsStructural > 0 && g.reviewScopeApproved !== true) problem('not clean: structural verdicts without an approved review scope');
  }
  return errors ? 1 : 0;
}
export function main(args) {
  const opts = {};
  while (args.length) { const key = args.shift(); if (!['--base','--head','--pr-body-file'].includes(key) || !args.length || opts[key]) throw new Error('usage: check-fidelity-attest.mjs --base <ref> --head <ref> [--pr-body-file <file>]'); opts[key] = args.shift(); }
  if (!opts['--base'] || !opts['--head']) throw new Error('both --base and --head are required');
  return check({base: opts['--base'], head: opts['--head'], body: opts['--pr-body-file'] ? readFileSync(opts['--pr-body-file'], 'utf8') : ''});
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) { try { process.exitCode = main(process.argv.slice(2)); } catch(e) { console.error(`fidelity check failed: ${e.message}`); process.exitCode = 1; } }
