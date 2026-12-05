import { readFileSync, writeFileSync, mkdirSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { treeHash, sha256 } from './treehash.mjs';
export function buildAttestation(screen, report, verdicts, reportDir) {
  const g = report.gate ?? report.summary ?? report;
  const states = Array.isArray(report.states) ? report.states.length : g.states;
  const list = Array.isArray(verdicts) ? verdicts : Array.isArray(verdicts.verdicts) ? verdicts.verdicts : verdicts && typeof verdicts === 'object' ? Object.values(verdicts) : null;
  if (!list || !Number.isInteger(states) || states <= 0 || list.length !== states) throw new Error('state and verdict counts must agree and be positive');
  const values = list.map(v => typeof v === 'string' ? v : v.verdict);
  const gate = { states, pass: g.pass, fail: g.fail, missing: g.missing, unreproducible: g.unreproducible, uncoveredControls: g.uncoveredControls, capsHit: g.capsHit, verdictsMatches: values.filter(v => v === 'matches').length, verdictsStructural: values.filter(v => v === 'structural').length, verdictsTotal: values.length };
  if (!Number.isInteger(gate.pass) || gate.pass < 0 || ['fail','missing','unreproducible','uncoveredControls','capsHit'].some(k => gate[k] !== 0) || gate.verdictsMatches + gate.verdictsStructural !== gate.verdictsTotal) throw new Error('report is not clean or some verdicts are neither matches nor structural');
  const pending = (report.deviations ?? []).filter(d => d.approved !== true).map(d => d.id);
  if (pending.length) throw new Error('deviations awaiting owner approval: ' + pending.join(', '));
  return { slug: screen.slug, prototypeSha256: sha256(readFileSync(screen.prototype)), builtTreeHash: treeHash(screen.builtGlobs), generatedAt: new Date().toISOString(), gate, deviations: report.deviations ?? [], reportDir };
}
export function main(args) {
  if (args.length !== 4 || args[0] !== '--slug' || args[2] !== '--report-dir') throw new Error('usage: attest.mjs --slug <slug> --report-dir <dir>');
  const screen = JSON.parse(readFileSync('docs/prototypes/registry.json')).screens.find(s => s.slug === args[1]);
  if (!screen) throw new Error(`unknown screen: ${args[1]}`);
  const report = JSON.parse(readFileSync(join(args[3], 'report.json')));
  const verdicts = JSON.parse(readFileSync(join(args[3], 'verdicts.json')));
  const attestation = buildAttestation(screen, report, verdicts, args[3]);
  mkdirSync(dirname(screen.attestation), { recursive: true });
  writeFileSync(screen.attestation, JSON.stringify(attestation, null, 2) + '\n');
  console.log(`wrote ${screen.attestation}`);
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) { try { main(process.argv.slice(2)); } catch (e) { console.error(e.message); process.exitCode = 1; } }
