// BL-1384: the promised text of a release, read in the programs built from the exact commit that would be frozen.
//
//   node tools/requirements/markers-built.mjs --rc 107 --ref <commit> [--root .] [--build-timeout 900] [--json]
//
// markers-sources.mjs only asks whether the text stands in some source file. rc.106 failed twice at the release step because its text stood
// in the source but not in the program the release reads. This check asks the release's own question (S3 and S8 of check.mjs) before the
// commit is frozen, from an export of that commit, never from the checkout it runs in.
//
// One thing cannot be known this early: web/dist is rebuilt by the promotion (docs/pipeline/dist-on-promotion.md), so a screen text that is
// in web/src or web/public and not yet in the app is reported as `later`, not as missing. The release still checks it.
//
// Exit 0: nothing missing. Exit 1: text missing. Exit 2: the check could not run, which is never a pass.
import { spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { normalizeMarker } from './check.mjs';
import { loadHaystack } from './proto-coverage.mjs';

const PROGRAMS = { app: './cmd/audit-explorer', blackbox: './cmd/unravis-blackbox' };
const NOT_BUILT = [':(exclude)docs', ':(exclude).forge', ':(exclude)tools'];

function run(cmd, args, { cwd, timeout, env }) {
  const r = spawnSync(cmd, args, { cwd, timeout, env, encoding: 'utf8', windowsHide: true, maxBuffer: 256 * 1024 * 1024 });
  if (r.error?.code === 'ETIMEDOUT') throw new Error(`${cmd} ${args[0]} did not finish in ${Math.round(timeout / 1000)} s`);
  if (r.error) throw new Error(`${cmd} ${args[0]} could not start: ${r.error.message}`);
  if (r.status !== 0) throw new Error(`${cmd} ${args[0]} failed (exit ${r.status}): ${(r.stderr || r.stdout || '').trim().replace(/\s+/g, ' ').slice(0, 300)}`);
  return r.stdout;
}

/** Every text the release will look for: [{ rule, id, marker, program }]. An item that names no text has marker null: the release refuses it. */
export function promisedTexts(scopeAll, shipped, rc) {
  const out = [];
  const take = (rule, items) => {
    for (const i of items ?? []) {
      if (i.artifact !== undefined && i.artifact !== 'blackbox') throw new Error(`${i.id}: unknown artifact "${i.artifact}"`);
      for (const marker of i.markers ?? []) out.push({ rule, id: i.id, marker, program: i.artifact ?? 'app' });
      if (rule === 'S3' && i.kind !== 'doc' && !i.markers?.length) out.push({ rule, id: i.id, marker: null, program: i.artifact ?? 'app' });
    }
  };
  take('S3', scopeAll[`rc.${rc}`]?.items);
  take('S8', shipped?.items);
  return out;
}

/** Sort the texts into missing and later. hay: { app, blackbox }, webSource: the text of web/src and web/public, appSource: the app's own code. */
export function judge(texts, hay, webSource, appSource = () => '') {
  const missing = []; const later = [];
  for (const t of texts) {
    if (t.marker === null) { missing.push({ ...t, why: 'the item names no text to look for' }); continue; }
    const n = normalizeMarker(t.marker);
    if (t.program === 'blackbox' && appSource().includes(n)) { missing.push({ ...t, why: "also in the app's source, so it cannot be checked as recorder text" }); continue; }
    if (hay[t.program].includes(n)) continue;
    (t.program === 'app' && webSource().includes(n) ? later : missing).push(t);
  }
  return { missing, later };
}

function webSourceText(tree) {
  const parts = [];
  const walk = (d) => {
    for (const e of readdirSync(d, { withFileTypes: true })) {
      const p = join(d, e.name);
      if (e.isDirectory()) { if (!/^(?:tests?|__tests__|testdata)$/i.test(e.name)) walk(p); }
      else if (!/\.(?:test|spec)\.[^.]+$/i.test(e.name)) parts.push(loadHaystack(p));
    }
  };
  // web/public is copied into the built page as it is, so its text reaches the app the same way as web/src.
  for (const d of ['src', 'public']) { const p = join(tree, 'web', d); if (existsSync(p)) walk(p); }
  return parts.join('\n');
}

// The same folders and files as appText in check.mjs.
function appSourceText(tree) {
  return ['web/src', 'cmd/audit-explorer', 'internal/server'].map((d) => join(tree, d)).filter((d) => existsSync(d))
    .flatMap((d) => readdirSync(d, { recursive: true }).filter((f) => /\.(go|ts|svelte)$/.test(f) && !/(_test\.go|\.test\.ts)$/.test(f)).map((f) => normalizeMarker(readFileSync(join(d, f), 'utf8')))).join('\n');
}

function goBuild(tree, pkg, out, timeout) {
  // -trimpath keeps the build cache usable although the folder is new each time.
  run('go', ['build', '-mod=readonly', '-trimpath', '-buildvcs=false', '-o', out, pkg], { cwd: tree, timeout, env: { ...process.env, GOWORK: 'off', GOFLAGS: '' } });
}

export function checkBuilt({ rc, ref, root = process.cwd(), buildTimeoutSec = 900, build = goBuild }) {
  const git = (args, timeout = 120_000) => run('git', ['-c', 'core.autocrlf=false', ...args], { cwd: root, timeout });
  const sha = git(['rev-parse', '--verify', '--end-of-options', `${ref}^{commit}`]).trim();
  const inCommit = (p) => git(['ls-tree', '--name-only', sha, '--', p]).trim() !== '';
  const json = (p) => (inCommit(p) ? JSON.parse(git(['show', `${sha}:${p}`])) : null);
  const scope = json('docs/requirements/rc-scope.json');
  if (!scope) throw new Error(`docs/requirements/rc-scope.json is not in ${sha.slice(0, 9)}`);
  const texts = promisedTexts(scope, json('docs/requirements/shipped-markers.json'), rc);
  if (!texts.length) return { sha, checked: 0, missing: [], later: [] };

  const dir = mkdtempSync(join(tmpdir(), 'unravis-markers-built-'));
  try {
    const tree = join(dir, 'tree');
    mkdirSync(tree);
    git(['archive', '--format=tar', '-o', join(dir, 'tree.tar'), sha, '--', '.', ...NOT_BUILT]);
    run('tar', ['-xf', '../tree.tar'], { cwd: tree, timeout: 300_000 }); // a relative name: some tars read "C:" as a host
    const until = Date.now() + buildTimeoutSec * 1000;
    const hay = {};
    for (const program of new Set(texts.map((t) => t.program))) {
      const exe = join(dir, `${program}.exe`);
      build(tree, PROGRAMS[program], exe, Math.max(1000, until - Date.now()));
      hay[program] = loadHaystack(exe);
      if (!hay[program]) throw new Error(`the built ${PROGRAMS[program]} has no readable text`);
    }
    let web; let app;
    return { sha, checked: texts.length, ...judge(texts, hay, () => (web ??= webSourceText(tree)), () => (app ??= appSourceText(tree))) };
  } finally {
    rmSync(dir, { recursive: true, force: true, maxRetries: 5, retryDelay: 200 });
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const a = process.argv.slice(2);
  const g = (k, d) => (a.includes(k) ? a[a.indexOf(k) + 1] : d);
  const rc = Number(g('--rc'));
  if (!rc || !g('--ref')) {
    console.error('usage: markers-built.mjs --rc <n> --ref <commit> [--root dir] [--build-timeout seconds] [--json]');
    process.exit(2);
  }
  try {
    const r = checkBuilt({ rc, ref: g('--ref'), root: g('--root', process.cwd()), buildTimeoutSec: Number(g('--build-timeout', 900)) });
    if (a.includes('--json')) console.log(JSON.stringify(r));
    else {
      for (const m of r.missing) console.error(`${m.rule} ${m.id}: ${m.marker === null ? '' : `"${m.marker}" `}${m.why ?? `is not in the built ${PROGRAMS[m.program]}`}`);
      console.log(`rc.${rc} at ${r.sha.slice(0, 9)}: ${r.checked} text(s) checked, ${r.missing.length} missing, ${r.later.length} left to the promotion's web build`);
    }
    process.exitCode = r.missing.length ? 1 : 0;
  } catch (e) {
    console.error(`could not run: ${e.message}`);
    process.exitCode = 2;
  }
}
