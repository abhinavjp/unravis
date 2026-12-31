// Self-test of tools/ci/fast-scope.mjs (pure parts). Run: node tools/ci/test-fast-scope.mjs
// After the checks it runs itself again against deliberately broken copies of fast-scope.mjs and ci.yml (BL-666): each run must fail.
// FAST_SCOPE_MODULE and FAST_SCOPE_CI_YML point a run at such a copy; with either set the run is a mutation run and starts no more.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const modulePath = process.env.FAST_SCOPE_MODULE || path.join(here, 'fast-scope.mjs');
const ciYmlPath = process.env.FAST_SCOPE_CI_YML || path.join(here, '..', '..', '.github', 'workflows', 'ci.yml');
const isMutationRun = Boolean(process.env.FAST_SCOPE_MODULE || process.env.FAST_SCOPE_CI_YML);
const { classify, withDependents, CROSS_WEB, HEAVY_DOCS, NOTES } = await import(pathToFileURL(modulePath).href);

const dirs = new Set(['.', 'cmd/unravis-lite', 'cmd/unravis-setup', 'cmd/audit-explorer', 'internal/store', 'internal/investigate', 'internal/server', 'internal/evidence', 'internal/setup']);
const c = (files) => classify(files, dirs);
// internal/leakcheck parses every non-test Go file of internal/ and cmd/ (impact-map "reads"), so any Go change there selects it; the checks below look past it.
const keys = (x) => ({ notes: x.notes, all: x.all, web: x.web, dirs: [...x.dirs].filter((d) => d !== 'internal/leakcheck').sort() });
assert.ok(c(['internal/store/q.go']).dirs.has('internal/leakcheck'), 'a Go change under internal/ selects leakcheck');
assert.ok(!c(['web/src/App.svelte']).dirs.has('internal/leakcheck'), 'a web change does not');
// The 611 incident: a workflow-only change must select the packages whose tests read the workflows.
assert.deepEqual([...c(['.github/workflows/fast-gate.yml']).dirs].sort(), ['internal/cicli', 'internal/hsaction', 'internal/hscli', 'internal/localci']);

// Notes only: nothing to run. A note in docs/user is not a note.
assert.deepEqual(keys(c(['docs/ci/RELEASE-TRAIN.md', '.forge/x/y.md', 'README.md', 'LICENSE'])), { notes: true, all: false, web: false, dirs: [] });
assert.equal(c(['docs/user/guide.md']).notes, false);
assert.deepEqual(keys(c(['docs/user/guide.md'])).dirs, ['.', 'internal/investigate']);
// Baseline file: every package (it changes how failures are judged).
assert.equal(c(['docs/desktop/baseline-go-tests.txt']).all, true);
assert.equal(c(['docs/desktop/baseline-go-race.txt']).all, true);
// The quarantine file is read by compare-go-failures.mjs (linux-gates, go-race, the fast gate): it is a gate input, not a note.
assert.equal(c(['docs/ci/flaky-tests.txt']).all, true);
assert.equal(c(['docs/ci/flaky-tests.txt']).notes, false);
assert.equal(c(['docs/ci/THREAD-GATE.md']).notes, true);    // the other files of docs/ci stay notes
// The HEAVY rule is case-insensitive (a Docs/ spelling of a gate input still widens); the NOTES rule is case-sensitive, so a path that
// only looks like a note on a case-insensitive disk (Docs/pkg/a.go, .FORGE/x.go) runs the heavy jobs on the case-sensitive Linux runner.
assert.equal(c(['Docs/Desktop/baseline-go-tests.txt']).all, true);
assert.equal(c(['DOCS/ci/Flaky-Tests.txt']).all, true);
assert.equal(c(['Docs/user/guide.md']).notes, false);
assert.deepEqual(keys(c(['Docs/user/guide.md'])).dirs, ['.', 'internal/investigate']);
// A Go file in a docs/user folder (any spelling) is still a Go file of its own package: it stays on the gofmt list and maps to its package,
// and it also adds what the docs/user folder adds (internal/investigate tests, the root package, the web tests).
for (const f of ['docs/user/x.go', 'Docs/User/x.go']) {
  const d = f.slice(0, f.lastIndexOf('/'));
  const r = classify([f], new Set([...dirs, d]));
  assert.deepEqual(r.gofiles, [f], `${f} stays on the gofmt list`);
  assert.deepEqual([...r.dirs].filter((x) => x !== 'internal/leakcheck').sort(), ['.', d, 'internal/investigate'].sort(), `${f} keeps its own package and the docs/user dirs`);
  assert.equal(r.all, false, `${f} does not widen to every package`);
  assert.equal(r.web, true, `${f} still runs the web tests`);
  assert.equal(r.notes, false, f);
}
// A non-Go file in docs/user keeps the old result and adds no Go file.
assert.deepEqual(c(['Docs/User/guide.md']).gofiles, []);
for (const f of ['Docs/ci/RELEASE-TRAIN.md', 'README.MD', 'license', 'Notice', 'Docs/pkg/a.go', '.FORGE/x.go']) assert.equal(c([f]).notes, false, `${f} is not a note (case-sensitive)`);
// ci.yml (job `changes`) and fast-scope.mjs must agree: compare the two grep patterns with the exports, and on sample paths.
{
  const yml = fs.readFileSync(ciYmlPath, 'utf8');
  const pats = [...yml.matchAll(/grep (-E\w*) '([^']+)'; then/g)].filter((m) => m[2].includes('docs/user/') || m[2].includes('LICENSE'));
  assert.equal(pats.length, 2, 'the heavy and the notes grep of ci.yml');
  assert.match(pats[0][1], /i/, `heavy grep flags ${pats[0][1]} must be case-insensitive`);
  assert.doesNotMatch(pats[1][1], /i/, `notes grep flags ${pats[1][1]} must stay case-sensitive`);
  assert.equal(HEAVY_DOCS.source.replaceAll('\\/', '/'), pats[0][2], 'heavy pattern differs between ci.yml and fast-scope.mjs');
  assert.equal(NOTES.source.replaceAll('\\/', '/'), pats[1][2], 'notes pattern differs between ci.yml and fast-scope.mjs');
  assert.ok(HEAVY_DOCS.flags.includes('i') && !NOTES.flags.includes('i'));
  const heavy = new RegExp(pats[0][2], 'i'), notes = new RegExp(pats[1][2]);
  for (const f of ['Docs/pkg/a.go', '.FORGE/x.go', 'README.MD','docs/ci/flaky-tests.txt', 'Docs/Desktop/baseline-go-tests.txt', 'docs/desktop/baseline-go-race.txt', 'docs/user/a.md', 'DOCS/USER/a.md', 'docs/ci/THREAD-GATE.md', 'Docs/x.md', 'README.md', 'internal/a.go', '.forge/a']) {
    const inYml = heavy.test(f) ? 'code' : notes.test(f) ? 'notes' : 'code';
    const inScope = c([f]).notes ? 'notes' : 'code';
    assert.equal(inYml, inScope, `ci.yml and fast-scope.mjs disagree on ${f}`);
  }
}
// A Go file maps to its package; a testdata file too; the root counts only for files directly in the root.
assert.deepEqual(keys(c(['internal/store/q.go'])).dirs, ['internal/store']);
assert.deepEqual(keys(c(['internal/store/testdata/a.json'])).dirs, ['internal/store']);
assert.deepEqual(keys(c(['cmd/unravis-lite/ui/index.html'])).dirs, ['cmd/unravis-lite']);
assert.deepEqual(keys(c(['assets.go'])).dirs, ['.']);
assert.equal(c(['some/new/dir/x.go']).all, true);          // unknown path: widen
for (const f of ['tools/requirements/markers-built.mjs', 'tools/glossary/generate.mjs', 'tools/uiaudit/x.mjs', 'tools/icon/x.ps1']) assert.equal(c([f]).all, false, f); // build and audit tooling: no Go test reads it
assert.equal(c(['mystery.bin']).all, false);                // root file with a root package: the root package
assert.deepEqual(keys(c(['mystery.bin'])).dirs, ['.']);
// Wide files.
for (const f of ['go.mod', 'go.sum', '.golangci.yml', 'build.ps1']) assert.equal(c([f]).all, true, f);
// Web: the source is web only; the committed build also runs the root package.
assert.deepEqual(keys(c(['web/src/App.svelte'])), { notes: false, all: false, web: true, dirs: [] });
assert.deepEqual(keys(c(['web/dist/index.html'])).dirs, ['.']);
// Outside Go: no Go packages, not notes, not web (the rest of the checks still run).
const o = c(['desktop/src/main.rs', 'tools/ci/x.mjs', '.github/dependabot.yml']);
assert.deepEqual(keys(o), { notes: false, all: false, web: false, dirs: [] });
// A .go file under tools is still Go.
assert.equal(c(['tools/release/x.go']).gofiles.length, 1);
assert.deepEqual(keys(c(['contracts/v1/schema/info.schema.json'])), { notes: false, all: false, web: false, dirs: ['internal/server'] });
// Tests that read other directories (found in the review of PR 126): web/src also tests the Go packages that read it; setup code also tests the gate test.
assert.deepEqual(keys(c(['web/src/lib/copy/wordings.ts'])), { notes: false, all: false, web: true, dirs: ['internal/blackbox/statuscards', 'internal/evidence', 'internal/server'] });
assert.deepEqual(keys(c(['internal/setup/plan.go'])).dirs, ['cmd/audit-explorer', 'internal/setup']);
assert.deepEqual(keys(c(['cmd/unravis-setup/main.go'])).dirs, ['cmd/audit-explorer', 'cmd/unravis-setup']);
assert.equal(c(['internal/server/routes.go']).web, true);   // web/tests/guidedKept reads it
assert.equal(c(['internal/store/q.go']).web, false);
assert.equal(CROSS_WEB.test('tools/e2e/archive/guided/x.json'), true);
// guided.ui.test.cjs reads these two (sweep 2026-11-22 finding 3); a Go-only change to them must run the web job. test-web-scope.mjs checks every read.
for (const f of ['internal/audit/models.go', 'internal/casestore/plan.go']) {
  assert.equal(CROSS_WEB.test(f), true, f);
  assert.equal(c([f]).web, true, f);
}
assert.equal(c(['internal/audit/other.go']).web, false);
assert.equal(c(['docs/user/guide.md']).web, true);
// Windows separators.
assert.deepEqual(keys(c(['internal\\store\\q.go'])).dirs, ['internal/store']);

// Dependents: the changed package, everything importing it, and what imports those.
const g = new Map([['m/store', []], ['m/server', ['m/store']], ['m/cmd', ['m/server']], ['m/other', ['m/util']], ['m/util', []]]);
assert.deepEqual(withDependents(g, ['m/store']), ['m/cmd', 'm/server', 'm/store']);
assert.deepEqual(withDependents(g, ['m/util']), ['m/other', 'm/util']);
assert.deepEqual(withDependents(g, []), []);
// A cycle through test imports must not loop forever.
assert.deepEqual(withDependents(new Map([['a', ['b']], ['b', ['a']]]), ['a']), ['a', 'b']);

// The checks above must notice a broken script or a broken ci.yml. Each edit below breaks a copy on purpose, and this same file is run
// on that copy in a child process: the run must fail. An edit that changes nothing proves nothing, so it fails the test too.
if (!isMutationRun) {
  const bs = (text) => text.replaceAll('~', String.fromCharCode(92)); // the patterns below write a backslash as ~
  const scriptMutants = [
    ['heavy docs rule loses its case-insensitive flag', (t) => t.replace(bs('flaky-tests~.txt$)/i;'), bs('flaky-tests~.txt$)/;'))],
    ['notes rule no longer covers docs/', (t) => t.replace(bs('|docs~/|[^/]+~.md$'), bs('|[^/]+~.md$'))],
    ['go.mod no longer widens', (t) => t.replace(bs('/^(go~.mod$|go~.sum$'), bs('/^(go~.sum$'))],
    ['an unknown path no longer widens', (t) => t.replace("else { out.all = true; out.reasons.push(`${f}: unknown path", "else { out.reasons.push(`${f}: unknown path")],
    ['Windows separators are no longer turned into slashes', (t) => t.replace(bs("const f = raw.replace(/~~/g, '/');"), 'const f = raw;')],
    ['dependents are no longer followed past one step', (t) => t.replace('seen.add(d); queue.push(d);', 'seen.add(d);')],
    ['the baseline file no longer widens', (t) => t.replace('else { out.all = true; out.reasons.push(`${f}: changes how every Linux failure', 'else { out.reasons.push(`${f}: changes how every Linux failure')],
    ['the committed web build no longer maps to the root package', (t) => t.replace("out.web = true; out.dirs.add('.'); out.reasons.push(`${f}: committed web build", "out.web = true; out.reasons.push(`${f}: committed web build")],
  ];
  const ymlMutants = [
    ['ci.yml heavy grep loses its case-insensitive flag', (t) => t.replace("grep -Eiq '^(docs/user/", "grep -Eq '^(docs/user/")],
    ['ci.yml notes grep becomes case-insensitive', (t) => t.replace(bs("grep -Eq '^(~.forge/"), bs("grep -Eiq '^(~.forge/"))],
    ['ci.yml notes grep drops NOTICE', (t) => t.replace('|LICENSE$|NOTICE$)', '|LICENSE$)')],
    ['ci.yml heavy grep drops the quarantine file', (t) => t.replace(bs('|docs/ci/flaky-tests~.txt$)'), ')')],
  ];
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'fast-scope-mutant-'));
  const self = fileURLToPath(import.meta.url);
  const run = (env) => spawnSync(process.execPath, [self], { encoding: 'utf8', env: { ...process.env, ...env } });
  try {
    fs.copyFileSync(path.join(here, 'web-scope.mjs'), path.join(dir, 'web-scope.mjs')); // fast-scope.mjs imports it from its own folder
    fs.copyFileSync(path.join(here, 'impact-map.json'), path.join(dir, 'impact-map.json')); // and reads the "reads" list from its own folder
    const source = fs.readFileSync(path.join(here, 'fast-scope.mjs'), 'utf8');
    const yml = fs.readFileSync(ciYmlPath, 'utf8');
    // An untouched copy passes, so a failure below comes from the edit and not from the way the copy is made.
    fs.writeFileSync(path.join(dir, 'fast-scope.mjs'), source);
    const same = run({ FAST_SCOPE_MODULE: path.join(dir, 'fast-scope.mjs') });
    assert.equal(same.status, 0, `an untouched copy of fast-scope.mjs fails: ${same.stderr}`);
    scriptMutants.forEach(([label, edit], n) => {
      const mutated = edit(source);
      assert.notEqual(mutated, source, `${label}: the edit changed nothing in fast-scope.mjs, so it proves nothing (update the mutant)`);
      const file = path.join(dir, `m${n}`, 'fast-scope.mjs');
      fs.mkdirSync(path.dirname(file));
      fs.copyFileSync(path.join(here, 'web-scope.mjs'), path.join(path.dirname(file), 'web-scope.mjs'));
      fs.copyFileSync(path.join(here, 'impact-map.json'), path.join(path.dirname(file), 'impact-map.json'));
      fs.writeFileSync(file, mutated);
      assert.notEqual(run({ FAST_SCOPE_MODULE: file }).status, 0, `${label}: the self-test still passes`);
    });
    ymlMutants.forEach(([label, edit], n) => {
      const mutated = edit(yml);
      assert.notEqual(mutated, yml, `${label}: the edit changed nothing in ci.yml, so it proves nothing (update the mutant)`);
      const file = path.join(dir, `ci-${n}.yml`);
      fs.writeFileSync(file, mutated);
      assert.notEqual(run({ FAST_SCOPE_CI_YML: file }).status, 0, `${label}: the self-test still passes`);
    });
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
}
console.log('fast-scope tests ok');
