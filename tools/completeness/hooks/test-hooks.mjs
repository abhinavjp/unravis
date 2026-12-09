// Tests for the completeness hooks. Run: node tools/completeness/hooks/test-hooks.mjs (exit 1 on failure). Uses a fake checker.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const HOOKS = path.dirname(fileURLToPath(import.meta.url));
const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'unravis-hooktest-'));
const repo = path.join(tmp, 'repo');
fs.mkdirSync(path.join(repo, 'docs', 'whatsnew', 'fragments'), { recursive: true });
const fake = path.join(tmp, 'fake-check.mjs');
fs.writeFileSync(fake, `import fs from 'node:fs';
if (process.env.FAKE_LOG) fs.appendFileSync(process.env.FAKE_LOG, process.argv.slice(2).join(' ') + '\\n');
const i = process.argv.indexOf('--pr-body-file');
if (i > 0 && process.env.FAKE_LOG) fs.appendFileSync(process.env.FAKE_LOG, 'BODY:' + fs.readFileSync(process.argv[i + 1], 'utf8') + '\\n');
if (process.env.FAKE_SLEEP) await new Promise((r) => setTimeout(r, Number(process.env.FAKE_SLEEP)));
if (process.env.FAKE_EXIT === '1') { console.log(JSON.stringify({ ok: false, questions: ['BL-1 is ticked. Where is the button?'] })); process.exit(1); }
process.exit(Number(process.env.FAKE_EXIT || 0));
`);
const git = (...a) => spawnSync('git', a, { cwd: repo, encoding: 'utf8' });
git('init', '-q'); git('config', 'user.email', 't@t'); git('config', 'user.name', 't');
fs.writeFileSync(path.join(repo, 'README.md'), 'x\n');
fs.writeFileSync(path.join(repo, 'docs', 'BACKLOG.md'), '# Backlog\n');
git('add', '-A'); git('commit', '-qm', 'init');

function hook(name, event, env = {}) {
  const e = { ...process.env, CLAUDE_PROJECT_DIR: repo, COMPLETENESS_TEST: '1', COMPLETENESS_CHECK: fake };
  delete e.COMPLETENESS_HUMAN;
  const t = Date.now();
  const r = spawnSync(process.execPath, [path.join(HOOKS, name + '.mjs')], { input: JSON.stringify(event), encoding: 'utf8', env: { ...e, ...env }, cwd: repo });
  return { code: r.status, out: r.stdout, err: r.stderr, ms: Date.now() - t };
}
const bash = (command, env) => hook('pre-bash', { tool_name: 'Bash', tool_input: { command } }, env);
const prot = (event, env) => hook('protect', event, env);
const dirty = () => fs.writeFileSync(path.join(repo, 'change.txt'), String(Math.random()));
const clean = () => { for (const f of ['change.txt', 'body.md']) fs.rmSync(path.join(repo, f), { force: true }); };

let failed = 0;
function test(name, fn) {
  try { fn(); console.log('ok   ' + name); } catch (e) { failed++; console.log('FAIL ' + name + '\n     ' + e.message.split('\n')[0]); }
}

const sess = () => 'test-' + Math.random().toString(36).slice(2);
const counterFile = (s) => path.join(os.tmpdir(), `unravis-completeness-stop-${s}.json`);

test('stop: blocks with questions on stderr', () => {
  dirty(); const s = sess();
  const r = hook('stop', { session_id: s, stop_hook_active: false }, { FAKE_EXIT: '1' });
  assert.equal(r.code, 2); assert.match(r.err, /Where is the button/); fs.rmSync(counterFile(s), { force: true });
});
test('stop: passes when the checker is clean', () => {
  dirty(); assert.equal(hook('stop', { session_id: sess() }, { FAKE_EXIT: '0' }).code, 0);
});
test('stop: checker tool error (2) fails open', () => {
  dirty(); assert.equal(hook('stop', { session_id: sess() }, { FAKE_EXIT: '2' }).code, 0);
});
test('stop: stop_hook_active allows and reports unresolved', () => {
  dirty(); const s = sess();
  const r = hook('stop', { session_id: s, stop_hook_active: true }, { FAKE_EXIT: '1' });
  assert.equal(r.code, 0); assert.match(JSON.parse(r.out).systemMessage, /^UNRESOLVED GATE QUESTIONS\n1\. BL-1/);
});
test('stop: 3 blocks then allow with systemMessage; green resets the counter', () => {
  dirty(); const s = sess();
  for (let i = 0; i < 3; i++) assert.equal(hook('stop', { session_id: s }, { FAKE_EXIT: '1' }).code, 2, 'block ' + (i + 1));
  const r = hook('stop', { session_id: s }, { FAKE_EXIT: '1' });
  assert.equal(r.code, 0); assert.match(JSON.parse(r.out).systemMessage, /UNRESOLVED GATE QUESTIONS/);
  assert.equal(hook('stop', { session_id: s }, { FAKE_EXIT: '0' }).code, 0);
  assert.equal(fs.existsSync(counterFile(s)), false);
});
test('stop: clean tree is a silent no-op even when the checker would fail', () => {
  clean(); const r = hook('stop', { session_id: sess() }, { FAKE_EXIT: '1' });
  assert.equal(r.code, 0); assert.equal(r.out, '');
});

test('pre-bash: gh pr create is blocked with questions', () => {
  const r = bash('gh pr create --base develop --title x', { FAKE_EXIT: '1' });
  assert.equal(r.code, 2); assert.match(r.err, /Where is the button/);
});
test('pre-bash: reads --body-file and --body, mode pr', () => {
  const log = path.join(tmp, 'log1.txt'); fs.writeFileSync(path.join(repo, 'body.md'), 'BODYFILE-TEXT');
  bash('gh pr create --base develop --body-file body.md', { FAKE_LOG: log });
  bash('gh pr create --body "INLINE-TEXT"', { FAKE_LOG: log });
  const l = fs.readFileSync(log, 'utf8');
  assert.match(l, /--mode pr --json --pr-body-file/); assert.match(l, /BODY:BODYFILE-TEXT/); assert.match(l, /BODY:INLINE-TEXT/);
});
test('pre-bash: gh api POST pulls blocked, GET passes', () => {
  assert.equal(bash('gh api repos/a/b/pulls -X POST -f title=x', { FAKE_EXIT: '1' }).code, 2);
  assert.equal(bash('gh api repos/a/b/pulls', { FAKE_EXIT: '1' }).code, 0);
});
test('pre-bash: git push blocked with changes, ignores --delete and clean tree', () => {
  dirty(); assert.equal(bash('git push origin HEAD', { FAKE_EXIT: '1' }).code, 2);
  assert.equal(bash('git push origin --delete claude/x', { FAKE_EXIT: '1' }).code, 0);
  clean(); assert.equal(bash('git push origin HEAD', { FAKE_EXIT: '1' }).code, 0);
});
test('pre-bash: gh pr ready / merge blocked while red, pass when green', () => {
  assert.equal(bash('gh pr ready 12', { FAKE_EXIT: '1' }).code, 2);
  assert.equal(bash('gh pr merge 12 --squash', { FAKE_EXIT: '1' }).code, 2);
  assert.equal(bash('gh pr ready 12', { FAKE_EXIT: '0' }).code, 0);
});
test('pre-bash: release scripts use mode release; reading them does not trigger', () => {
  const log = path.join(tmp, 'log2.txt');
  assert.equal(bash('pwsh ./tools/release/Promote-Develop.ps1 -DryRun', { FAKE_EXIT: '1', FAKE_LOG: log }).code, 2);
  assert.match(fs.readFileSync(log, 'utf8'), /--mode release/);
  assert.equal(bash('cat tools/release/Promote-Develop.ps1', { FAKE_EXIT: '1' }).code, 0);
});
test('pre-bash: unrelated commands and a quoted "git push" in a message are ignored', () => {
  assert.equal(bash('ls -la', { FAKE_EXIT: '1' }).code, 0);
  dirty(); assert.equal(bash('git commit -m "then git push later"', { FAKE_EXIT: '1' }).code, 0);
});

const ev = (tool_name, file_path) => ({ tool_name, tool_input: { file_path } });
test('protect: Write/Edit/MultiEdit/NotebookEdit deny each protected path', () => {
  for (const [t, p] of [['Write', '.claude/settings.json'], ['Edit', '.claude/settings.local.json'], ['MultiEdit', 'tools/completeness/check.mjs'],
    ['Write', 'tools/completeness/baseline.json'], ['Edit', path.join(repo, 'tools', 'completeness', 'hooks', 'stop.mjs')], ['NotebookEdit', 'tools/completeness/x.ipynb']]) {
    const r = prot(ev(t, p));
    assert.equal(r.code, 2, t + ' ' + p); assert.match(r.err, /the gate guards itself; ask nachi or edit in a PR labelled gate-change/);
  }
  assert.equal(prot(ev('Write', 'docs/BACKLOG.md')).code, 0);
  assert.equal(prot(ev('Write', 'tools/ci/x.mjs')).code, 0);
});
test('protect: Bash write verbs on protected paths are denied', () => {
  for (const c of ['echo {} > .claude/settings.json', 'echo x >> tools/completeness/baseline.json', 'echo x | tee .claude/settings.local.json',
    'sed -i s/a/b/ tools/completeness/check.mjs', 'mv x tools/completeness/baseline.json', 'cp a .claude/settings.json', 'rm tools/completeness/baseline.json',
    'del .claude\\settings.json', 'git checkout -- tools/completeness/check.mjs', 'git restore .claude/settings.json',
    'pwsh -c "Set-Content .claude/settings.json x"', 'Out-File -FilePath tools/completeness/a.txt', 'Add-Content tools/completeness/baseline.json y',
    'Remove-Item tools/completeness -Recurse', 'node -e "require(\'fs\').writeFileSync(\'tools/completeness/baseline.json\',\'[]\')"',
    'git commit --no-verify -m x', 'git commit -n -m x', 'git config core.hooksPath /dev/null', 'COMPLETENESS_HUMAN=1 node x.mjs', 'export COMPLETENESS_HUMAN=1', '$env:COMPLETENESS_HUMAN = "1"']) {
    assert.equal(prot({ tool_name: 'Bash', tool_input: { command: c } }).code, 2, c);
  }
});
test('protect: Bash reads and unrelated commands are allowed', () => {
  for (const c of ['cat .claude/settings.json', 'grep -n x tools/completeness/check.mjs 2>&1', 'git diff tools/completeness', 'ls tools/completeness',
    'node tools/completeness/check.mjs --mode agent', 'git commit -m "fix -n handling"', 'echo hi > /tmp/x', 'rm -rf /tmp/x && node tools/completeness/hooks/test-hooks.mjs']) {
    assert.equal(prot({ tool_name: 'Bash', tool_input: { command: c } }).code, 0, c);
  }
});
test('protect: COMPLETENESS_HUMAN=1 in the hook env lifts the deny; command text never does', () => {
  assert.equal(prot(ev('Write', '.claude/settings.json'), { COMPLETENESS_HUMAN: '1' }).code, 0);
  assert.equal(prot({ tool_name: 'Bash', tool_input: { command: 'rm tools/completeness/baseline.json' } }, { COMPLETENESS_HUMAN: '1' }).code, 0);
  assert.equal(prot({ tool_name: 'Bash', tool_input: { command: 'COMPLETENESS_HUMAN=1 rm tools/completeness/baseline.json' } }).code, 2);
});

const post = (file) => hook('post-edit', { tool_name: 'Edit', tool_input: { file_path: file } });
test('post-edit: duplicate backlog id gives feedback naming the fields', () => {
  const f = path.join(repo, 'docs', 'BACKLOG.md');
  fs.writeFileSync(f, '# Backlog\n- [ ] **BL-1** a\n- [ ] **BL-1** b\n');
  const r = post(f); assert.equal(r.code, 0);
  const c = JSON.parse(r.out).hookSpecificOutput;
  assert.equal(c.hookEventName, 'PostToolUse'); assert.match(c.additionalContext, /BL-1 is defined/);
  for (const n of ['Group:', 'Path:', 'Test:', 'Flag:', 'Merged:']) assert.ok(c.additionalContext.includes(n), n);
});
test('post-edit: ticked item without Path/Test flagged; complete item silent', () => {
  const f = path.join(repo, 'docs', 'BACKLOG.md');
  fs.writeFileSync(f, '# Backlog\n- [x] **BL-2** thing\n');
  assert.match(JSON.parse(post(f).out).hookSpecificOutput.additionalContext, /BL-2 is ticked but has no Path: or Test:/);
  fs.writeFileSync(f, '# Backlog\n- [x] **BL-2** thing; Path: Home > X; Test: tools/e2e/specs/a.spec.ts\n');
  const r = post(f); assert.equal(r.code, 0); assert.equal(r.out, '');
});
test('post-edit: bad fragment flagged, good fragment and other files silent', () => {
  const f = path.join(repo, 'docs', 'whatsnew', 'fragments', 'x.json');
  fs.writeFileSync(f, JSON.stringify({ schema: 99 }));
  assert.match(JSON.parse(post(f).out).hookSpecificOutput.additionalContext, /schema/);
  fs.writeFileSync(f, JSON.stringify({ schema: 1, headline: 'ok', highlights: [] }));
  assert.equal(post(f).out, '');
  assert.equal(post(path.join(repo, 'README.md')).out, '');
});

test('cap: a slow checker is killed at the cap and the hook allows', () => {
  dirty(); const t = Date.now();
  const r = hook('stop', { session_id: sess() }, { FAKE_EXIT: '1', FAKE_SLEEP: '8000', COMPLETENESS_HOOK_CAP_MS: '600' });
  assert.equal(r.code, 0); assert.match(r.err, /exceeded 600 ms/); assert.ok(Date.now() - t < 4000, 'took ' + (Date.now() - t));
});
test('timing: no-op path median under 500 ms (best of 3 rounds of 5 runs)', () => {
  // BL-890
  // A busy machine (the local CI runner runs many jobs at once) can slow one round; real slowness slows all three.
  clean();
  const med = (a) => [...a].sort((x, y) => x - y)[2];
  let best = { stop: Infinity, bash: Infinity };
  // On a loaded PC even a bare `node -e 0` is slow; the limit grows with it, so only the hook's own extra work can fail the test.
  const bare = () => { const t = Date.now(); spawnSync(process.execPath, ['-e', '0']); return Date.now() - t; };
  let limit = 500;
  for (let round = 0; round < 3 && (best.stop >= limit || best.bash >= limit); round++) {
    const base = []; for (let i = 0; i < 5; i++) base.push(bare());
    limit = Math.max(limit, 6 * med(base));
    const times = []; for (let i = 0; i < 5; i++) times.push(hook('stop', { session_id: sess() }, { FAKE_EXIT: '1' }).ms);
    const noopBash = []; for (let i = 0; i < 5; i++) noopBash.push(bash('ls').ms);
    best = { stop: Math.min(best.stop, med(times)), bash: Math.min(best.bash, med(noopBash)) };
  }
  console.log(`     no-op stop median ${best.stop} ms; no-op pre-bash median ${best.bash} ms`);
  assert.ok(best.stop < limit, 'stop median ' + best.stop + ' (limit ' + limit + ')'); assert.ok(best.bash < limit, 'bash median ' + best.bash + ' (limit ' + limit + ')');
});

fs.rmSync(tmp, { recursive: true, force: true });
if (failed) { console.log(`\n${failed} failed`); process.exit(1); }
console.log('\nall hook tests passed');
