// Every check that reads the pull request text, in one run, with every problem listed at once.
// Run (repo root):
//   node tools/ci/pr-text.mjs --base origin/develop [--head HEAD] [--title <text> | --title-file <file>] [--pr-body-file <file>]
//   node tools/ci/pr-text.mjs --base origin/develop --outline     prints the sections this change needs in its pull request text
// Exit 0 = fine, 1 = something to answer (listed), 2 = a check could not run. The outline exits 1 only for a gap that no text can answer.
//
// Why (docs/ci/PR-TEXT.md): between 16 and 23 Dec 2026, 44 of 98 red fast gates on pull requests failed one of these checks, half of
// them for a missing sentence in the description. The checks ran one after another and stopped at the first problem, so a description
// with two gaps cost two full runs. Here all of them run, and an author can run the same command before opening the pull request.
import { execFileSync, spawn } from 'node:child_process';
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { pathToFileURL } from 'node:url';

/** The checks, in the order they are reported. `title`/`body` say which part of the text the script reads; `reminder: true` = the outline names it apart, because a file (or a `specs-unchanged:` line, when no screen test changed) answers it. */
export const CHECKS = [
  { name: 'Backlog id', script: 'tools/ci/check-pr-backlog-id.mjs', title: true, body: true },
  { name: "What's new note", script: 'tools/ci/check-whatsnew-note.mjs', body: true },
  { name: 'Blackbox matrix and reuse map', script: 'tools/ci/check-blackbox-matrix.mjs', body: true },
  { name: 'Blackbox expectations', script: 'tools/ci/check-blackbox-expectations.mjs' },
  { name: 'Parity', script: 'tools/ci/check-parity-answer.mjs', body: true },
  { name: 'Fidelity attestation', script: 'tools/ci/check-fidelity-attest.mjs', body: true, reminder: true },
  { name: 'Approved prototypes and contracts', script: 'tools/requirements/check-approved-edits.mjs', body: true },
];

export function argsFor(check, { base, head, title, bodyFile }) {
  const args = [check.script, '--base', base, '--head', head];
  if (check.title) args.push('--title', title);
  if (check.body && bodyFile) args.push('--pr-body-file', bodyFile);
  return args;
}

const node = (args) => new Promise((resolve) => {
  const child = spawn(process.execPath, args, { windowsHide: true });
  let out = '';
  child.stdout.on('data', (d) => { out += d; });
  child.stderr.on('data', (d) => { out += d; });
  child.on('error', (e) => resolve({ code: 2, out: out + e.message }));
  child.on('close', (code) => resolve({ code: code ?? 2, out }));
});

/** Runs every check, never stopping at the first problem. */
export async function runAll(opts, run = node, checks = CHECKS) {
  return Promise.all(checks.map(async (check) => ({ name: check.name, ...(await run(argsFor(check, opts))) })));
}

/** The worst result decides: a check that could not run is never reported as an ordinary problem, or as a pass. */
export const exitCode = (results) => (results.some((r) => r.code !== 0 && r.code !== 1) ? 2 : results.some((r) => r.code === 1) ? 1 : 0);

export function report(results) {
  const bad = results.filter((r) => r.code !== 0);
  const lines = results.map((r) => `${r.code === 0 ? 'ok  ' : r.code === 1 ? 'FAIL' : 'ERROR'} ${r.name}`);
  for (const r of bad) lines.push('', `--- ${r.name} (exit ${r.code})`, r.out.trim());
  if (bad.length) {
    lines.push('', `${bad.length} of ${results.length} checks need an answer. All of them are listed above.`,
      'If only the description or title is wrong: edit it, then re-run the failed job. No new commit is needed; the re-run reads the new text.');
  }
  return lines.join('\n');
}

function parse(argv) {
  const known = { '--base': 'base', '--head': 'head', '--title': 'title', '--title-file': 'titleFile', '--pr-body-file': 'bodyFile' };
  const opts = { base: '', head: 'HEAD', title: '', titleFile: '', bodyFile: '', outline: false };
  for (let i = 0; i < argv.length; i++) {
    if (argv[i] === '--outline') { opts.outline = true; continue; }
    if (!known[argv[i]] || argv[i + 1] === undefined) throw new Error(`unknown or incomplete option ${argv[i]}`);
    opts[known[argv[i]]] = argv[++i];
  }
  if (!opts.base) throw new Error('--base is required');
  for (const f of [opts.bodyFile, opts.titleFile]) if (f && !existsSync(f)) throw new Error(`no such file: ${f}`);
  if (opts.titleFile) opts.title = readFileSync(opts.titleFile, 'utf8').trim();
  return opts;
}

const commitText = ({ base, head }) => {
  try { return execFileSync('git', ['log', '--format=%B', `${base}..${head}`], { encoding: 'utf8', windowsHide: true, stdio: ['ignore', 'pipe', 'ignore'] }); } catch { return ''; }
};

/** The "Matrix: unchanged, <reason>" lines of the commit messages. R3 judges the change, so before a pull request exists this is where its answer can stand. */
export const matrixLines = (messages) => String(messages).split('\n').filter((l) => /^\s*Matrix\s*:/i.test(l)).join('\n');

export async function main(argv, { run = node, log = console.log, commits = commitText } = {}) {
  let opts;
  try { opts = parse(argv); } catch (e) { log(`pr-text: ${e.message}`); return 2; }
  if (opts.outline) return outline(opts, run, log, commits);
  const results = await runAll(opts, run);
  log(report(results));
  return exitCode(results);
}

/** Before the push: run the text checks against --pr-body-file, or an empty description (plus any Matrix line a commit message carries), so each one says what it will ask for. Never fails on a gap only in the text. */
async function outline(opts, run, log, commits) {
  const dir = mkdtempSync(path.join(os.tmpdir(), 'unravis-pr-text-'));
  try {
    let bodyFile = opts.bodyFile; // a written description lets "Matrix: unchanged, <reason>" answer R3, as it does in CI
    if (!bodyFile) writeFileSync((bodyFile = path.join(dir, 'empty.md')), matrixLines(commits(opts)));
    const results = await runAll({ ...opts, title: '', bodyFile }, run, CHECKS.filter((c) => c.title || c.body));
    const reminders = new Set(CHECKS.filter((c) => c.reminder).map((c) => c.name));
    const later = results.filter((r) => r.code === 1 && reminders.has(r.name));
    const need = results.filter((r) => r.code === 1 && !reminders.has(r.name)), broken = results.filter((r) => r.code > 1);
    log(need.length ? `The pull request text must answer: ${need.map((r) => r.name).join('; ')}` : 'The pull request text needs no extra section.');
    // Not a failure: the screen is compared after the last change to it. But 5 of 6 text failures in CI were this one (BL-1312).
    if (later.length) log(`Before the merge the pull request also needs: ${later.map((r) => r.name).join('; ')}. The text checks on GitHub fail until then.`);
    for (const r of [...need, ...later, ...broken]) log(`--- ${r.name}${r.code > 1 ? ' (could not run)' : ''}\n${r.out.trim()}`);
    // R1 to R4 and R6 judge the change itself (a collector without its matrix row, for example), so no text can answer them: that is a failure now.
    const change = need.filter((r) => /^R(?!5)\d: FAIL/m.test(r.out));
    if (change.length) log('The blackbox matrix rules marked FAIL above (other than R5) are about the change, not the text. Fix them before the push.');
    return broken.length ? 2 : change.length ? 1 : 0;
  } finally { rmSync(dir, { recursive: true, force: true }); }
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) process.exitCode = await main(process.argv.slice(2));
