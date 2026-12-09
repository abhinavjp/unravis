// Consolidated evidence report: reads existing test outputs, writes <out>/evidence.json and <out>/index.html. Never runs tests.
//   node tools/factory/evidence/report.mjs --out <dir> [--e2e <file|dir>]... [--e2e-root <dir>] [--uiaudit <dir>] [--matrix <file>]
//        [--sha <sha>] [--branch <name>] [--scope "<text>"] [--copy-shots] [--root R] [--generated-at <iso>]
// Exit 0 when a report was written (a failing test is data), 2 on bad usage or an unreadable input.
import { execFileSync } from 'node:child_process';
import { mkdirSync, writeFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { findResultFiles } from './lib/e2e.mjs';
import { renderHtml } from './lib/html.mjs';
import { buildEvidence } from './lib/model.mjs';
import { InputError, UsageError, readJson, stableJson } from './lib/util.mjs';

const VALUE_FLAGS = { '--out': 'out', '--e2e-root': 'e2eRoot', '--uiaudit': 'uiaudit', '--matrix': 'matrixFile', '--sha': 'sha', '--branch': 'branch',
  '--scope': 'scope', '--root': 'root', '--generated-at': 'generatedAt' };
const USAGE = 'usage: node report.mjs --out <dir> [--e2e <file|dir>]... [--e2e-root <dir>] [--uiaudit <dir>] [--matrix <file>] [--sha <sha>] [--branch <name>] [--scope "<text>"] [--copy-shots] [--root R] [--generated-at <iso>]';

export function parseArgs(argv) {
  const o = { e2e: [], copyShots: false };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === '--copy-shots') { o.copyShots = true; continue; }
    if (a !== '--e2e' && !VALUE_FLAGS[a]) throw new UsageError(`unknown argument: ${a}\n${USAGE}`);
    const v = argv[++i];
    if (v === undefined || v.startsWith('--')) throw new UsageError(`${a} needs a value\n${USAGE}`);
    if (a === '--e2e') o.e2e.push(v); else o[VALUE_FLAGS[a]] = v;
  }
  if (!o.out) throw new UsageError(`--out is required\n${USAGE}`);
  if (!o.e2e.length && !o.uiaudit && !o.matrixFile) throw new UsageError(`give at least one of --e2e, --uiaudit, --matrix\n${USAGE}`);
  return o;
}

function gitSha(root) {
  try { return execFileSync('git', ['rev-parse', 'HEAD'], { windowsHide: true, cwd: root, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] }).trim() || null; } catch { return null; }
}

function loadMatrix(file) {
  const m = readJson(file);
  if (!m || !Array.isArray(m.screens) || !Array.isArray(m.specs)) throw new InputError(`${file}: not a matrix (needs "screens" and "specs" arrays)`);
  return m;
}

export function run(argv) {
  const a = parseArgs(argv);
  const root = resolve(a.root ?? join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..'));
  const out = resolve(a.out);
  const evidence = buildEvidence({
    out, root, copyShots: a.copyShots, e2eRoot: a.e2eRoot ? resolve(a.e2eRoot) : null,
    files: a.e2e.length ? findResultFiles(a.e2e) : [],
    uiaudit: a.uiaudit ? resolve(a.uiaudit) : null,
    matrix: a.matrixFile ? loadMatrix(a.matrixFile) : null, matrixFile: a.matrixFile ? a.matrixFile.split(/[\\/]/).pop() : null,
    sha: a.sha ?? gitSha(root), branch: a.branch ?? null, scope: a.scope ?? null,
    generatedAt: a.generatedAt ?? new Date().toISOString()
  });
  mkdirSync(out, { recursive: true });
  writeFileSync(join(out, 'evidence.json'), stableJson(evidence));
  writeFileSync(join(out, 'index.html'), renderHtml(evidence));
  return evidence;
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    const ev = run(process.argv.slice(2));
    const t = ev.totals;
    console.log(`evidence: ${t.tests} tests, ${t.passed} passed, ${t.failed} failed, ${t.skipped} skipped, ${t.flaky} flaky, ${ev.inventory.gaps} coverage gaps -> ${resolve(process.argv[process.argv.indexOf('--out') + 1])}`);
  } catch (e) {
    if (!(e instanceof UsageError || e instanceof InputError)) throw e;
    console.error(e.message);
    process.exit(2);
  }
}
