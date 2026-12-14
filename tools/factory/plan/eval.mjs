// Task eval runner: runs the json eval block of a task and checks the changed files against its write scope.
// Usage: node tools/factory/plan/eval.mjs <TSK-id> [--base <rev>] [--root <plan dir>]
import { execFileSync, spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { DEFAULT_ROOT, globToRegExp, inScope, loadPlan } from './lint.mjs';

const norm = (p) => String(p).replace(/\\/g, '/').replace(/^\.\//, '');
const TOOL_TESTS = 'tools/ci/tool-tests.txt';

function git(cwd, args, { allowFail = false } = {}) {
  try {
    return execFileSync('git', args, { windowsHide: true, cwd, encoding: 'utf8', maxBuffer: 256 * 1024 * 1024, stdio: ['ignore', 'pipe', 'pipe'] });
  } catch (e) {
    if (allowFail) return null;
    throw new Error(`git ${args.join(' ')} failed: ${String(e.stderr || e.message).trim()}`);
  }
}

// Default command runner; tests inject their own. NODE_TEST_CONTEXT is dropped so a nested `node --test` reports normally.
export function defaultRunner(cmd, { cwd }) {
  const env = { ...process.env };
  delete env.NODE_TEST_CONTEXT;
  const r = spawnSync(cmd, { windowsHide: true, cwd, shell: true, encoding: 'utf8', maxBuffer: 256 * 1024 * 1024, env });
  return { status: r.status ?? (r.error ? 127 : 1), stdout: r.stdout ?? '', stderr: r.stderr ?? '' };
}

// TAP check: every case must be an exact "ok N - case" line without directive; any "not ok" fails.
export function checkTap(output, cases) {
  const errors = [];
  const okCases = new Set();
  const directive = new Map();
  for (const raw of output.split(/\r?\n/)) {
    const line = raw.trim();
    if (/^not ok\b/.test(line)) { errors.push(`TAP failure line: ${line}`); continue; }
    const m = /^ok\s+\d+\s+-\s+(.*)$/.exec(line);
    if (!m) continue;
    const d = /\s#\s*(SKIP|TODO)\b/i.exec(m[1]);
    if (d) { directive.set(m[1].slice(0, d.index).trim(), d[1].toUpperCase()); continue; }
    okCases.add(m[1].trim());
  }
  for (const c of cases) {
    if (okCases.has(c)) continue;
    if (directive.has(c)) errors.push(`case "${c}" has a ${directive.get(c)} directive`);
    else errors.push(`case "${c}" did not print an ok line`);
  }
  return errors;
}

const sha256 = (file) => createHash('sha256').update(fs.readFileSync(file)).digest('hex');

function getPath(obj, p) {
  let cur = obj;
  for (const key of String(p).split('.').filter(Boolean)) {
    if (cur === null || typeof cur !== 'object' || !(key in cur)) return { found: false };
    cur = cur[key];
  }
  return { found: true, value: cur };
}

function checkJson(c, cwd, errors) {
  const file = path.resolve(cwd, c.file);
  let data;
  try { data = JSON.parse(fs.readFileSync(file, 'utf8')); } catch (e) { errors.push(`jsonCheck ${c.file}: cannot read JSON (${e.message})`); return; }
  const { found, value } = getPath(data, c.path);
  const label = `jsonCheck ${c.file} ${c.path}`;
  if ('exists' in c) { if (found !== Boolean(c.exists)) errors.push(`${label}: exists is ${found}, expected ${Boolean(c.exists)}`); return; }
  if (!found) { errors.push(`${label}: path not found`); return; }
  if ('eq' in c && JSON.stringify(value) !== JSON.stringify(c.eq)) errors.push(`${label}: ${JSON.stringify(value)} is not equal to ${JSON.stringify(c.eq)}`);
  if ('gte' in c && !(value >= c.gte)) errors.push(`${label}: ${JSON.stringify(value)} is not >= ${c.gte}`);
  if ('lte' in c && !(value <= c.lte)) errors.push(`${label}: ${JSON.stringify(value)} is not <= ${c.lte}`);
  if ('in' in c && !(Array.isArray(c.in) && c.in.some((x) => JSON.stringify(x) === JSON.stringify(value)))) errors.push(`${label}: ${JSON.stringify(value)} is not in the allowed list`);
  if (!['eq', 'gte', 'lte', 'in'].some((k) => k in c)) errors.push(`${label}: no eq, gte, lte, exists or in given`);
}

function walk(dir, rel, out) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (entry.name === '.git' || entry.name === 'node_modules') continue;
    const r = rel ? `${rel}/${entry.name}` : entry.name;
    if (entry.isDirectory()) walk(path.join(dir, entry.name), r, out);
    else out.push(r);
  }
  return out;
}

function checkContent(c, cwd, errors) {
  let text;
  try { text = fs.readFileSync(path.resolve(cwd, c.file), 'utf8'); } catch (e) { errors.push(`contentCheck ${c.file}: cannot read (${e.message})`); return; }
  let re;
  try { re = new RegExp(c.regex, 'gm'); } catch (e) { errors.push(`contentCheck ${c.file}: bad regex (${e.message})`); return; }
  const count = (text.match(re) ?? []).length;
  const min = c.min ?? 1;
  if (count < min) errors.push(`contentCheck ${c.file} /${c.regex}/: ${count} match(es), need ${min}`);
}

// Added-only check of one shared file against the base.
function removedLines(cwd, base, file, untracked) {
  if (untracked) return [];
  const diff = git(cwd, ['diff', '--no-color', '-U0', base, '--', file]);
  return diff.split('\n').filter((l) => l.startsWith('-') && !l.startsWith('---'));
}

function testFilesIn(run) {
  return (run.match(/[\w./\\-]+\.mjs\b/g) ?? []).map(norm).filter((f) => path.posix.basename(f).startsWith('test-'));
}

function isAccepted(plan, depId) {
  const dep = plan.tasks.get(depId);
  if (!dep) return `dependency ${depId} is not in the plan`;
  const progressFile = path.join(dep.phaseDir, 'progress.md');
  const progress = fs.existsSync(progressFile) ? fs.readFileSync(progressFile, 'utf8') : '';
  const line = progress.split(/\r?\n/).find((l) => new RegExp(`^\\s*-\\s*\\[[ xX]\\]\\s*${depId.replace('.', '\\.')}\\b`).test(l));
  if (!line) return `dependency ${depId} has no line in its phase progress.md`;
  if (!/\[[xX]\]/.test(line)) return `dependency ${depId} is not accepted (progress.md line unticked)`;
  return null;
}

// evalTask(id, {root, cwd, base, run}) -> {id, ok, verdict, errors, head, base, hashes, resultLine, changed}
export function evalTask(id, opts = {}) {
  const cwd = path.resolve(opts.cwd ?? process.cwd());
  const run = opts.run ?? defaultRunner;
  const errors = [];
  const result = { id, ok: false, verdict: 'FAIL', errors, head: '', base: '', hashes: {}, resultLine: '', changed: [] };
  const finish = (verdict) => {
    result.verdict = verdict;
    result.ok = verdict === 'PASS';
    const hashes = Object.entries(result.hashes).map(([f, h]) => `${f}=sha256:${h}`).join(' ');
    result.resultLine = `EVAL ${id} HEAD=${result.head || 'unknown'} BASE=${result.base || 'unknown'} VERDICT=${verdict}${hashes ? ` ${hashes}` : ''}`;
    return result;
  };

  let plan;
  try { plan = loadPlan(opts.root ?? DEFAULT_ROOT, { cwd }); } catch (e) { errors.push(`cannot load plan: ${e.message}`); return finish('FAIL'); }
  const task = plan.tasks.get(id);
  if (!task) { errors.push(`unknown task ${id}`); return finish('FAIL'); }
  const ev = task.eval;
  if (!ev) { errors.push(`${id}: no usable eval block (${task.evalError})`); return finish('FAIL'); }
  const commands = Array.isArray(ev.commands) ? ev.commands : [];
  const jsonChecks = ev.jsonChecks ?? [];
  const contentChecks = ev.contentChecks ?? [];
  const globCount = ev.globCount ?? [];
  if (!commands.length && !jsonChecks.length && !contentChecks.length && !globCount.length) errors.push(`${id}: eval block needs commands, jsonChecks, contentChecks or globCount`);
  for (const c of commands) if (/(^|[\s/\\"'=])eval\.mjs\b/.test(c.run ?? '')) errors.push(`${id}: command invokes eval.mjs: ${c.run}`);
  if (errors.length) return finish('FAIL');

  result.head = git(cwd, ['rev-parse', 'HEAD'], { allowFail: true })?.trim() ?? '';
  if (!result.head) { errors.push('not a git repository with a HEAD commit'); return finish('FAIL'); }

  // Dependencies must be accepted before anything runs.
  const refusals = [];
  for (const dep of task.deps) {
    const why = isAccepted(plan, dep);
    if (why) { refusals.push(why); continue; }
    for (const f of plan.tasks.get(dep).eval?.filesExist ?? []) if (!fs.existsSync(path.resolve(cwd, f))) refusals.push(`dependency ${dep}: filesExist file ${f} is missing`);
  }
  if (refusals.length) { errors.push(...refusals.map((r) => `refused: ${r}`)); return finish('REFUSED'); }

  // The recorded task start: explicit --base, else the merge-base with origin/develop (never a moving tip).
  let base = opts.base ? git(cwd, ['rev-parse', '--verify', `${opts.base}^{commit}`], { allowFail: true })?.trim() : git(cwd, ['merge-base', 'HEAD', 'origin/develop'], { allowFail: true })?.trim();
  if (!base) { errors.push(opts.base ? `cannot resolve base ${opts.base}` : 'cannot compute merge-base HEAD origin/develop; pass --base <rev>'); return finish('FAIL'); }
  result.base = base;
  if (ev.freshBase) {
    const fresh = spawnSync('git', ['merge-base', '--is-ancestor', 'origin/develop', 'HEAD'], { windowsHide: true, cwd });
    if (fresh.status !== 0) errors.push('freshBase: origin/develop is not an ancestor of HEAD (rebase first)');
  }

  // Scope: committed diff against the base UNION untracked files; plus dirty tree outside scope.
  const write = ev.scope?.write ?? task.writeScope;
  const sharedList = (ev.scope?.sharedAppendOnly ?? []).map(norm);
  // --no-renames: a rename must list its old path too, or moving a file out of the write scope would hide the removal.
  const diffNames = git(cwd, ['diff', '--name-only', '--no-renames', base]).split('\n').map((s) => s.trim()).filter(Boolean);
  const untracked = new Set(git(cwd, ['ls-files', '--others', '--exclude-standard']).split('\n').map((s) => s.trim()).filter(Boolean));
  const dirtyTracked = new Set();
  for (const line of git(cwd, ['status', '--porcelain', '--untracked-files=no']).split('\n')) {
    if (!line.trim()) continue;
    // A staged rename reads "old -> new": both paths changed. A copy ("C") reads
    // the same way, but its source is unchanged, so only the new path counts.
    const names = line.slice(3).split(' -> ');
    for (const name of line.slice(0, 2).includes('R') ? names : names.slice(-1)) dirtyTracked.add(norm(name.replace(/^"|"$/g, '')));
  }
  const changed = [...new Set([...diffNames.map(norm), ...[...untracked].map(norm)])].sort();
  result.changed = changed;
  for (const f of changed) {
    if (inScope(f, write)) continue;
    if (sharedList.includes(f)) {
      const removed = removedLines(cwd, base, f, untracked.has(f));
      if (removed.length) errors.push(`shared file ${f} lost or changed ${removed.length} line(s); shared files are add-only`);
      continue;
    }
    if (untracked.has(f)) errors.push(`untracked file outside scope: ${f}`);
    else if (dirtyTracked.has(f)) errors.push(`uncommitted change outside scope (dirty tree): ${f}`);
    else errors.push(`changed file outside write scope: ${f}`);
  }

  // Test files named in commands must be registered.
  const registry = fs.existsSync(path.resolve(cwd, TOOL_TESTS)) ? fs.readFileSync(path.resolve(cwd, TOOL_TESTS), 'utf8') : '';
  const registered = registry.split(/\r?\n/).filter((l) => l.trim() && !l.trim().startsWith('#')).flatMap((l) => l.split(/\s+/).map(norm));
  for (const c of commands) for (const f of testFilesIn(c.run ?? '')) if (!registered.includes(f)) errors.push(`test file ${f} has no run line in ${TOOL_TESTS}`);

  // Commands.
  for (const c of commands) {
    const r = run(c.run, { cwd });
    const out = `${r.stdout ?? ''}\n${r.stderr ?? ''}`;
    if (r.status !== c.exit) errors.push(`command exited ${r.status}, expected ${c.exit}: ${c.run}`);
    for (const e of checkTap(out, c.tapCases ?? [])) errors.push(`${e} (${c.run})`);
  }

  // File assertions.
  for (const f of ev.filesExist ?? []) {
    const full = path.resolve(cwd, f);
    if (!fs.existsSync(full)) { errors.push(`filesExist: ${f} is missing`); continue; }
    if (git(cwd, ['ls-files', '--error-unmatch', '--', f], { allowFail: true }) === null) { errors.push(`filesExist: ${f} is untracked or ignored by git`); continue; }
    result.hashes[f] = sha256(full);
  }
  for (const f of ev.filesAbsent ?? []) if (fs.existsSync(path.resolve(cwd, f))) errors.push(`filesAbsent: ${f} exists`);
  for (const c of jsonChecks) checkJson(c, cwd, errors);
  for (const c of contentChecks) checkContent(c, cwd, errors);
  if (globCount.length) {
    const files = walk(cwd, '', []);
    for (const g of globCount) {
      const re = globToRegExp(g.glob);
      const n = files.filter((f) => re.test(f)).length;
      if (n < (g.min ?? 1)) errors.push(`globCount ${g.glob}: ${n} file(s), need ${g.min ?? 1}`);
    }
  }
  return finish(errors.length ? 'FAIL' : 'PASS');
}

function main(argv) {
  const args = { id: null, base: undefined, root: undefined };
  for (let i = 0; i < argv.length; i++) {
    if (argv[i] === '--base') args.base = argv[++i];
    else if (argv[i] === '--root') args.root = argv[++i];
    else if (!args.id) args.id = argv[i];
  }
  if (!args.id) { process.stderr.write('usage: eval.mjs <TSK-id> [--base <rev>] [--root <plan dir>]\n'); return 2; }
  const result = evalTask(args.id, { base: args.base, root: args.root });
  for (const e of result.errors) process.stderr.write(`eval: ${e}\n`);
  process.stdout.write(`${result.resultLine}\n`);
  return result.ok ? 0 : 1;
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) process.exitCode = main(process.argv.slice(2));
