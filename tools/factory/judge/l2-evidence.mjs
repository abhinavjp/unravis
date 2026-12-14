// Produce switch-on artifacts only after the current tree has passed all checks.
// Usage: node tools/factory/judge/l2-evidence.mjs <committed Opus review path> | --verify
// Follow-up: autonomy.verify must call verifyL2Evidence from
// tools/factory/judge/l2-evidence.mjs for L2; refactor the current verify(2)
// call in verifyL2Evidence to avoid recursion when wiring it in.
import { spawnSync } from 'node:child_process';
import { createHash, randomUUID } from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { verify } from '../conduct/autonomy.mjs';
import { runCommand } from '../lib/control.mjs';

const evidenceDir = 'docs/factory/vision/evidence';
const paths = ['tools/factory/lib', 'tools/factory/conduct', 'tools/factory/dispatch', 'tools/factory/attest',
  'tools/factory/judge', 'tools/factory/actors', 'tools/factory/merge'];
const autonomyPath = 'tools/factory/autonomy.json';
const reviewPaths = ['tools/factory/dispatch', 'tools/factory/attest'];
const tests = ['test-store.mjs', 'test-guard.mjs', 'test-dispatch.mjs', 'test-recovery.mjs']
  .map((name) => `tools/factory/dispatch/${name}`);
const hash = (value) => typeof value === 'string' && /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u.test(value);
const digest = (value) => createHash('sha256').update(value).digest('hex');

function output(run, root, args) {
  try {
    const result = run('git', args, root);
    return result?.status === 0 && !result.error && typeof result.stdout === 'string' ? result.stdout : null;
  } catch { return null; }
}

function subject(run, root) {
  // Tests can import code outside the authority paths, so the whole working
  // tree must match the commit tested, not just the dispatcher directory.
  if (output(run, root, ['status', '--porcelain', '--untracked-files=all']) !== '') {
    throw new Error('working tree has uncommitted changes or cannot be read');
  }
  const tree = output(run, root, ['rev-parse', 'HEAD^{tree}'])?.trim();
  const optional = output(run, root, ['ls-tree', 'HEAD', '--', autonomyPath]);
  if (optional === null) throw new Error('cannot read tested tree');
  const subjectPaths = optional.trim() ? [...paths, autonomyPath] : paths;
  const treeHash = {};
  for (const file of subjectPaths) treeHash[file] = output(run, root, ['rev-parse', `HEAD:${file}`])?.trim();
  if (!hash(tree) || subjectPaths.some((file) => !hash(treeHash[file]))) throw new Error('cannot read tested tree');
  if (subjectPaths.some((file) => output(run, root, ['rev-parse', `${tree}:${file}`])?.trim() !== treeHash[file])) {
    throw new Error('tested tree does not match subject');
  }
  return { tree, paths: subjectPaths, treeHash };
}

function authorityRevision(run, root) {
  const revision = output(run, root, ['rev-parse', 'origin/develop^{commit}'])?.trim();
  if (!hash(revision)) throw new Error('authority revision unavailable');
  return revision;
}

function passed(result) {
  const text = result?.stdout;
  if (result?.status !== 0 || result.error || typeof text !== 'string' ||
      !/^TAP version 13\r?$/mu.test(text) || /^\s*not ok\b/mu.test(text) ||
      /^\s*ok\b[^\r\n]*#\s*(?:SKIP|TODO)\b/imu.test(text)) return false;
  const count = (key) => {
    const lines = [...text.matchAll(new RegExp(`^# ${key} (\\d+)\\s*$`, 'gmu'))];
    return lines.length === 1 ? Number(lines[0][1]) : null;
  };
  const total = count('tests');
  return Number.isSafeInteger(total) && total > 0 && count('pass') === total &&
    count('fail') === 0 && count('cancelled') === 0 && count('skipped') === 0 && count('todo') === 0 &&
    /^ok \d+ - /mu.test(text);
}

function runTests(file, root) {
  return spawnSync(process.execPath, ['--test', '--test-reporter=tap', file], {
    cwd: root, encoding: 'utf8', timeout: 120000, maxBuffer: 16 * 1024 * 1024, windowsHide: true,
  });
}

function reviewMatches(review, treeHash) {
  return review?.reviewer === 'opus' && review?.status === 'approved' &&
    review.treeHash && typeof review.treeHash === 'object' && !Array.isArray(review.treeHash) &&
    Object.keys(review.treeHash).length === reviewPaths.length &&
    reviewPaths.every((file) => review.treeHash[file] === treeHash[file]);
}

function writeAtomic(file, content) {
  const temporary = `${file}.${randomUUID()}.tmp`;
  try {
    fs.writeFileSync(temporary, content, { mode: 0o600, flag: 'wx' });
    fs.renameSync(temporary, file);
  } finally {
    if (fs.existsSync(temporary)) fs.unlinkSync(temporary);
  }
}

// This does not switch on L2 or commit anything. Both the evidence and its
// referenced TAP must later be committed to origin/develop for verify().
export function writeL2Evidence({ reviewPath }, {
  root = process.cwd(), run = runCommand, testRunner = runTests, now = Date.now,
} = {}) {
  root = path.resolve(root);
  if (typeof reviewPath !== 'string' ||
      !new RegExp(`^${evidenceDir}/[a-zA-Z0-9._-]+\\.json$`, 'u').test(reviewPath) ||
      /^autonomy-l[123]\.json$/u.test(path.posix.basename(reviewPath))) {
    throw new Error('invalid Opus review path');
  }
  const before = subject(run, root);
  const authority = authorityRevision(run, root);
  if (!verify(1, { root, run, now: now() }).valid) throw new Error('clean shadow week required');
  const reviewText = output(run, root, ['show', `origin/develop:${reviewPath}`]);
  let review;
  try { review = JSON.parse(reviewText); } catch { /* invalid review */ }
  if (!reviewMatches(review, before.treeHash)) {
    throw new Error('Opus review missing or invalid');
  }
  const results = [];
  for (const file of tests) {
    let result;
    try { result = testRunner(file, root); } catch { /* unknown is not a pass */ }
    if (!passed(result)) throw new Error(`${file.endsWith('test-recovery.mjs') ? 'recovery' : 'dispatcher'} tests failed or unavailable: ${file}`);
    results.push({ file, output: result.stdout });
  }
  const after = subject(run, root);
  if (JSON.stringify(before) !== JSON.stringify(after) ||
      authorityRevision(run, root) !== authority ||
      !verify(1, { root, run, now: now() }).valid ||
      output(run, root, ['show', `origin/develop:${reviewPath}`]) !== reviewText) {
    throw new Error('tree or authority changed during tests');
  }
  const tap = `TAP version 13\ntree: ${before.treeHash['tools/factory/dispatch']}\n` +
    `# tested tree: ${before.tree}\n# Opus review: ${reviewPath} ${digest(reviewText)}\n` +
    results.map(({ file, output: text }, i) =>
      `ok ${i + 1} - ${file}\n# TAP base64: ${Buffer.from(text).toString('base64')}\n`).join('') +
    `# tests ${results.length}\n# pass ${results.length}\n# fail 0\n`;
  const tapPath = `${evidenceDir}/dispatcher-l2-${digest(tap)}.tap`;
  const evidence = {
    subject: { paths: before.paths, treeHash: before.treeHash },
    testedTree: before.tree,
    dispatcherResult: { path: tapPath, sha256: digest(tap), treeHash: before.treeHash['tools/factory/dispatch'] },
    opusReview: { path: reviewPath, sha256: digest(reviewText) },
  };
  const directory = path.join(root, ...evidenceDir.split('/'));
  fs.mkdirSync(directory, { recursive: true });
  const tapFile = path.join(root, ...tapPath.split('/'));
  try { fs.writeFileSync(tapFile, tap, { mode: 0o600, flag: 'wx' }); }
  catch (error) {
    if (error.code !== 'EEXIST' || fs.readFileSync(tapFile, 'utf8') !== tap) throw error;
  }
  writeAtomic(path.join(directory, 'autonomy-l2.json'), `${JSON.stringify(evidence, null, 2)}\n`);
  return evidence;
}

// This stricter reader is available to the switch-on verifier. The existing
// autonomy reader is outside this packet and does not yet call it.
export function verifyL2Evidence({ root = process.cwd(), run = runCommand, now = Date.now } = {}) {
  root = path.resolve(root);
  if (!verify(2, { root, run, now: now() }).valid) return false;
  const read = (file) => output(run, root, ['show', `origin/develop:${file}`]);
  const json = (text) => { try { return JSON.parse(text); } catch { return null; } };
  const evidence = json(read(`${evidenceDir}/autonomy-l2.json`));
  const treeHash = evidence?.subject?.treeHash;
  if (!evidence || !Array.isArray(evidence.subject?.paths) || !hash(evidence.testedTree) ||
      !treeHash || typeof treeHash !== 'object' || Array.isArray(treeHash)) return false;
  const optional = output(run, root, ['ls-tree', evidence.testedTree, '--', autonomyPath]);
  if (optional === null) return false;
  const subjectPaths = optional.trim() ? [...paths, autonomyPath] : paths;
  if (evidence.subject.paths.length !== subjectPaths.length ||
      !subjectPaths.every((file) => evidence.subject.paths.includes(file))) return false;
  if (evidence.subject.paths.some((file) =>
    output(run, root, ['rev-parse', `${evidence.testedTree}:${file}`])?.trim() !== evidence.subject.treeHash[file])) return false;
  const reviewRef = evidence.opusReview;
  if (typeof reviewRef?.path !== 'string' ||
      !new RegExp(`^${evidenceDir}/[a-zA-Z0-9._-]+\\.json$`, 'u').test(reviewRef.path)) return false;
  const reviewText = read(reviewRef.path);
  if (reviewText === null || digest(reviewText) !== reviewRef.sha256 ||
      !reviewMatches(json(reviewText), evidence.subject.treeHash)) return false;
  const ref = evidence.dispatcherResult;
  const text = typeof ref?.path === 'string' &&
    new RegExp(`^${evidenceDir}/dispatcher-l2-[a-f0-9]{64}\\.tap$`, 'u').test(ref.path) ? read(ref.path) : null;
  if (text === null || digest(text) !== ref.sha256 ||
      ref.path !== `${evidenceDir}/dispatcher-l2-${ref.sha256}.tap`) return false;
  const lines = text.split('\n');
  if (lines.length !== 8 + tests.length * 2 || lines[0] !== 'TAP version 13' ||
      lines[1] !== `tree: ${evidence.subject.treeHash['tools/factory/dispatch']}` ||
      lines[2] !== `# tested tree: ${evidence.testedTree}` ||
      lines[3] !== `# Opus review: ${reviewRef.path} ${reviewRef.sha256}`) return false;
  for (let i = 0; i < tests.length; i++) {
    if (lines[4 + i * 2] !== `ok ${i + 1} - ${tests[i]}`) return false;
    const encoded = lines[5 + i * 2]?.match(/^# TAP base64: ([A-Za-z0-9+/]+={0,2})$/u)?.[1];
    if (!encoded) return false;
    const bytes = Buffer.from(encoded, 'base64');
    if (bytes.toString('base64') !== encoded || !passed({ status: 0, stdout: bytes.toString('utf8') })) return false;
  }
  return lines[4 + tests.length * 2] === `# tests ${tests.length}` &&
    lines[5 + tests.length * 2] === `# pass ${tests.length}` &&
    lines[6 + tests.length * 2] === '# fail 0' && lines[7 + tests.length * 2] === '';
}

export function main(args) {
  if (args.length !== 1) {
    process.stderr.write('usage: l2-evidence.mjs <committed Opus review path> | --verify\n');
    return 2;
  }
  try {
    if (args[0] === '--verify') {
      if (!verifyL2Evidence()) throw new Error('L2 evidence invalid');
      process.stdout.write('L2 evidence: OK\n');
      return 0;
    }
    const evidence = writeL2Evidence({ reviewPath: args[0] });
    process.stdout.write(`${JSON.stringify(evidence)}\n`);
    return 0;
  } catch (error) {
    process.stderr.write(`L2 evidence: ${error.message}\n`);
    return 1;
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  process.exitCode = main(process.argv.slice(2));
}
