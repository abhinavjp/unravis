// Tests for the completeness hooks. Run: node tools/completeness/hooks/test-hooks.mjs (exit 1 on failure). Uses a fake checker.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { gitCommand, parse, pushSources, shellPath, steps } from './command.mjs';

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
if (!process.env.FAKE_EXIT || process.env.FAKE_EXIT === '0') console.log(JSON.stringify({ questions: [] }));
process.exit(Number(process.env.FAKE_EXIT || 0) || 0);
`);
const git = (...a) => spawnSync('git', a, { cwd: repo, encoding: 'utf8' });
git('init', '-q'); git('config', 'user.email', 't@t'); git('config', 'user.name', 't');
fs.writeFileSync(path.join(repo, 'README.md'), 'x\n');
fs.writeFileSync(path.join(repo, 'docs', 'BACKLOG.md'), '# Backlog\n');
git('add', '-A'); git('commit', '-qm', 'init');
git('update-ref', 'refs/remotes/origin/develop', 'HEAD');
// A second copy of the project, one commit ahead: the push is often made from another folder than the session's own.
const other = path.join(tmp, 'other copy');
const inOther = (...a) => spawnSync('git', a, { cwd: other, encoding: 'utf8' });
git('worktree', 'add', '-q', '-b', 'work', other);
fs.writeFileSync(path.join(other, 'new.txt'), 'x\n'); inOther('add', '-A'); inOther('commit', '-qm', 'ahead');
const ahead = inOther('rev-parse', 'HEAD').stdout.trim();
const slash = (p) => p.replaceAll('\\', '/');

function hook(name, event, env = {}) {
  const e = { ...process.env, CLAUDE_PROJECT_DIR: repo, COMPLETENESS_TEST: '1', COMPLETENESS_CHECK: fake };
  delete e.COMPLETENESS_HUMAN;
  const t = Date.now();
  const r = spawnSync(process.execPath, [path.join(HOOKS, name + '.mjs')], { input: JSON.stringify(event), encoding: 'utf8', env: { ...e, ...env }, cwd: repo });
  return { code: r.status, out: r.stdout, err: r.stderr, ms: Date.now() - t };
}
const bash = (command, env, cwd) => hook('pre-bash', { tool_name: 'Bash', tool_input: { command }, ...(cwd && { cwd }) }, env);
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
  dirty(); assert.equal(bash('git push', { FAKE_EXIT: '1' }).code, 0, 'uncommitted files are not pushed');
  assert.equal(bash('git push origin work', { FAKE_EXIT: '1' }).code, 2);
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
test('pre-bash: a push after a commit in the same command is refused, because the check would look too early', () => {
  clean();
  for (const c of ['git add -A && git commit -m x && git push', 'git commit -qm x; git push origin HEAD', 'git merge origin/develop && git push', 'git pull && gh pr create --fill', 'npm run build; git push']) {
    const r = bash(c, { FAKE_EXIT: '0' });
    assert.equal(r.code, 2, c); assert.match(r.err, /runs first in the same command/, c);
  }
  assert.equal(bash('git fetch origin && git status && git push', { FAKE_EXIT: '0' }).code, 0);
  assert.equal(bash('git push && git checkout other', { FAKE_EXIT: '0' }).code, 0);
});

test('pre-bash: unrelated commands and a quoted "git push" in a message are ignored', () => {
  assert.equal(bash('ls -la', { FAKE_EXIT: '1' }).code, 0);
  dirty(); assert.equal(bash('git commit -m "then git push later"', { FAKE_EXIT: '1' }).code, 0);
});

test('push check: judges the folder and the commit being pushed, not the session folder', () => {
  clean();
  const log = path.join(tmp, 'log3.txt');
  const o = slash(other);
  const ways = [`git -C "${o}" push -u origin work`, `cd "${o}" && git push`, `cd "${o}" && (git push 2>&1 | tail -3)`, `timeout 60 git -C "${o}" push`];
  if (process.platform === 'win32') ways.push(`git -C "/${o[0].toLowerCase()}${o.slice(2)}" push`);
  for (const way of ways) assert.equal(bash(way, { FAKE_EXIT: '1' }).code, 2, way);
  assert.equal(bash('git push', { FAKE_EXIT: '1' }, other).code, 2, 'the folder of the event');
  assert.equal(bash('git push', { FAKE_EXIT: '1' }).code, 0, 'nothing to publish from the session folder');
  assert.equal(bash(`git push origin ${ahead}:refs/heads/x`, { FAKE_LOG: log }).code, 0);
  bash(`git -C "${o}" push`, { FAKE_LOG: log });
  const [named, inFolder] = fs.readFileSync(log, 'utf8').trim().split('\n').map((l) => slash(l).toLowerCase());
  assert.ok(named.endsWith('--head ' + ahead), named); assert.ok(inFolder.includes('/other copy'), inFolder);
});
test('push check: running out of time, a broken checker or a missing one refuses', () => {
  const at = `git -C "${slash(other)}" push`;
  const slow = bash(at, { FAKE_SLEEP: '20000', COMPLETENESS_HOOK_CAP_MS: '1500' });
  assert.equal(slow.code, 2); assert.match(slow.err, /could not check this command, so it is refused: it did not finish in 1500 ms/); assert.ok(slow.ms < 8000);
  const broken = bash(at, { FAKE_EXIT: '3' });
  assert.equal(broken.code, 2); assert.match(broken.err, /exit 3/);
  assert.equal(bash('gh pr create --title x', { FAKE_EXIT: '2' }).code, 2);
});
test('push check: a missing base or checker refuses and says how to fix it; another project is left alone', () => {
  const bare = path.join(tmp, 'bare'); fs.mkdirSync(path.join(bare, 'tools', 'completeness'), { recursive: true });
  const g = (...a) => spawnSync('git', a, { cwd: bare, encoding: 'utf8' });
  g('init', '-q'); g('config', 'user.email', 't@t'); g('config', 'user.name', 't');
  fs.writeFileSync(path.join(bare, 'a.txt'), 'x'); g('add', '-A'); g('commit', '-qm', 'one');
  const push = (env) => bash('git push origin HEAD', { COMPLETENESS_CHECK: '', ...env }, bare);
  assert.equal(push().code, 0, 'a project without the checker');
  const checker = path.join(bare, 'tools', 'completeness', 'check.mjs');
  fs.copyFileSync(fake, checker); g('add', '-A'); g('commit', '-qm', 'two');
  const noBase = push(); assert.equal(noBase.code, 2); assert.match(noBase.err, /fetch origin \+refs\/heads\/develop:refs\/remotes\/origin\/develop/);
  g('update-ref', 'refs/remotes/origin/develop', 'HEAD~1');
  assert.equal(push().code, 0); assert.equal(push({ FAKE_EXIT: '1' }).code, 2);
  fs.rmSync(checker);
  const gone = push(); assert.equal(gone.code, 2); assert.match(gone.err, /check\.mjs is missing/);
});
test('push check: what cannot be worked out refuses', () => {
  for (const c of ['git -C "$S/w" push', 'cd $S && git push', 'cd - && git push', 'git push --all', 'git push origin no-such-branch',
    'git --git-dir=/x/.git push', 'GIT_DIR=/x git push', 'git -C /no/such/folder push']) {
    const r = bash(c); assert.equal(r.code, 2, c); assert.match(r.err, /refused/, c);
  }
});
test('push check: an unreadable event refuses only when it is about publishing', () => {
  const raw = (input) => spawnSync(process.execPath, [path.join(HOOKS, 'pre-bash.mjs')], { input, encoding: 'utf8', cwd: repo, env: { ...process.env, CLAUDE_PROJECT_DIR: repo } });
  assert.equal(raw('{"tool_input":{"command":"git -C x push origin').status, 2);
  assert.equal(raw(String.raw`{"tool_input":{"command":"cd x\ngit push`).status, 2);
  assert.equal(raw('{"tool_input":{"command":"ls').status, 0);
});
test('release scripts: a slow or broken early look never blocks, and does not claim a pass', () => {
  const r = bash('pwsh ./tools/release/Promote-Develop.ps1', { FAKE_SLEEP: '20000', COMPLETENESS_HOOK_CAP_MS: '1500' });
  assert.equal(r.code, 0); assert.match(r.err, /this is not a result.*its own gate/);
  assert.equal(bash('pwsh ./tools/release/Promote-Develop.ps1', { FAKE_EXIT: '2' }).code, 0);
});
test('settings: the push check may run 60 seconds and answers before that', () => {
  const settings = JSON.parse(fs.readFileSync(path.join(HOOKS, '..', '..', '..', '.claude', 'settings.json'), 'utf8'));
  const entry = settings.hooks.PreToolUse.flatMap((x) => x.hooks).find((x) => x.command.includes('pre-bash.mjs'));
  const cap = Number(/--cap-ms (\d+)/.exec(entry.command)[1]);
  assert.ok(entry.timeout <= 60 && cap + 5000 <= entry.timeout * 1000, `cap ${cap}, timeout ${entry.timeout}`);
});
test('push check: a cd counts only where it still holds, and a doubtful one refuses', () => {
  clean();
  const o = slash(other), r = slash(repo);
  // The push runs in the event's folder (ahead of develop), whatever the cd in the pipe or capture did.
  for (const c of [`cd "${r}" | cat; git push`, `x=$(cd "${r}" && pwd); git push`]) {
    const res = bash(c, { FAKE_EXIT: '1' }, other);
    assert.equal(res.code, 2, c); assert.match(res.err, /Where is the button/, c);
  }
  for (const c of [`(cd "${r}" && git status); git push`, `(cd "${r}" && gh repo view); gh pr create --fill`, `if true; then cd "${r}"; fi; git push`, `go() { cd "${r}"; }; go; git push`, `for d in a b; do cd "$d"; git push; done`]) {
    const res = bash(c, { FAKE_EXIT: '0' }, other);
    assert.equal(res.code, 2, c); assert.match(res.err, /depends on how that runs|"go" runs first/, c);
  }
  // Bash drops the backslashes of an unquoted Windows path, so that cd fails and the push would run where it started.
  for (const c of [`test -d nope && cd "${r}"; git push`, `test -d "${r}" || cd "${r}"; git push`, `cd ${repo.replaceAll(' ', '').replaceAll('/', '\\')}; git push`, `test -d nope &&\n\n# next\ncd "${r}"\ngit push`]) {
    const res = bash(c, { FAKE_EXIT: '0' }, other);
    assert.equal(res.code, 2, c); assert.match(res.err, /is not known before it runs/, c);
  }
  assert.equal(bash(`cd "${o}" && git status && git push`, { FAKE_EXIT: '0' }).code, 0);
});
test('push check: a push inside a script text, a capture or another program refuses', () => {
  for (const c of ['bash -lc "cd /x && git push origin HEAD"', "bash -c 'npm test; git push origin HEAD'", 'powershell -c "cd x; git push origin HEAD"', "eval 'git push'",
    'result="$(cd . && git push origin HEAD 2>&1)"; echo $result', 'out=$(git push origin HEAD 2>&1)', 'if ! out=$(git push 2>&1); then echo no; fi', 'echo "$(git push 2>&1)"',
    'PR=$(gh pr create --fill)', 'PR=`gh pr create --fill`', 'echo x | xargs git push', "echo 'git push' | bash", "echo 'git push' > a.sh; cat a.sh | sh", 'c="git push"; $c',
    "python -c 'import os; os.system(\"git push\")'", 'cat <<EOF\n$(git push)\nEOF', "git config alias.p 'push'; git -c alias.x='!git push' x", 'find . -exec git push \\;', 'echo "git push']) {
    const res = bash(c, { FAKE_EXIT: '0' }, other);
    assert.equal(res.code, 2, c); assert.match(res.err, /as its own plain command/, c);
  }
});
test('push check: variables, wrappers and options in front do not hide a push or PR', () => {
  for (const c of ['GIT_SSH_COMMAND="ssh -i k" git push', "FOO='a b' gh pr create --fill", 'env -u GITHUB_TOKEN git push', 'timeout -k 5 60 git push', 'gh pr new --fill', 'gh pr -R o/r create --fill',
    'gh -R o/r pr merge 5', 'gh api repos/a/b/pulls/5/merge -X PUT', 'git push |& tail -3', 'git \\\n  push origin HEAD']) {
    const res = bash(c, { FAKE_EXIT: '1' }, other);
    assert.equal(res.code, 2, c); assert.match(res.err, /Where is the button/, c);
  }
});
test('push check: text that only mentions a push is allowed', () => {
  for (const c of ['grep -rn "git push" docs | head', "echo 'run git push now' >> notes.txt", 'rg "gh pr create" .', "cat > n.md <<'EOF'\nit's: git push\nEOF",
    'git commit -m "$(cat <<\'EOF\'\nThen git push; gh pr create (later)\nEOF\n)"', 'git log --grep="git push"', "sed -n '/git push/p' a.txt", 'gh pr view 5 --json title # then gh pr merge', 'gh pr comment 5 --body "do not gh pr merge"',
    'node a.mjs <<\'EOF\'\nconst t = "git push";\nEOF', 'gh pr list --search "create"', 'git stash push -m x']) {
    assert.equal(bash(c, { FAKE_EXIT: '1' }, other).code, 0, c);
  }
});
test('push check: the usual ways to name a branch or tag work', () => {
  const log = path.join(tmp, 'log4.txt');
  inOther('tag', 'v9');
  for (const c of ['git push origin tag v9', 'git push -u origin "$(git branch --show-current)"']) {
    const res = bash(c, { FAKE_LOG: log }, other); assert.equal(res.code, 0, c + res.err);
  }
  assert.equal(fs.readFileSync(log, 'utf8').trim().split('\n').length, 2, 'each was checked');
  for (const c of ['git push --tags', 'git push origin :', 'git push origin --mirror']) assert.equal(bash(c, {}, other).code, 2, c);
  // The PR is judged by the branch it names, not by what is checked out.
  bash('gh pr create --fill --head work', { FAKE_LOG: log });
  assert.match(fs.readFileSync(log, 'utf8'), new RegExp('--head ' + ahead + '\\s*$'));
});
/** Runs commands in the copy that is one commit ahead, with a checker that always objects, and says what each came to. */
const expectEach = (pattern, commands) => {
  for (const command of commands) {
    const r = bash(command, { FAKE_EXIT: '1' }, other);
    if (pattern) { assert.equal(r.code, 2, 'not stopped: ' + command); assert.match(r.err, pattern, command + ' -> ' + r.err.slice(0, 200)); } else assert.equal(r.code, 0, command + ' -> ' + r.err.slice(0, 200));
  }
};

test('push check: quotes in the middle of a word and escaped spaces do not hide a push', () => {
  const there = slash(other);
  expectEach(/Where is the button/, [
    "git -C " + there.replaceAll(' ', '\\ ') + ' push origin work',
    'git -C "' + slash(tmp) + '"/other\\ copy push origin work',
    'cd "' + slash(tmp) + '"/"other copy" && git push origin work',
    'gh pr create -t "a; b" -b "git push && x"',
  ]);
  expectEach(/It gives git the option -c/, ['git -c core.sshCommand="ssh -i key" push origin work', "git -c credential.helper='!gh auth git-credential' push origin work", 'git -c user.name="A B" -c a.b=c push origin work']);
  expectEach(/runs first in the same command/, ['git -c user.name="A B" commit -qm x && git push origin HEAD', 'git branch -f stale work && git push origin stale', 'gh pr checkout 5 && git push']);
  const r = bash('cd "' + slash(tmp) + '"/"other copy" && git push origin work', { FAKE_EXIT: '1' }, repo);
  assert.match(r.err, /Where is the button/, 'judged in the folder it moved to');
});

test('push check: every spelling of a gh api call that opens or merges a PR is checked', () => {
  expectEach(/Where is the button/, [
    'gh api -XPUT repos/o/r/pulls/5/merge', 'gh api --method=PUT repos/o/r/pulls/5/merge', 'gh api -X PUT repos/o/r/pulls/5/merge',
    'gh api -XPOST repos/o/r/pulls -ftitle=x', 'gh api repos/o/r/pulls --input=b.json', 'gh api repos/o/r/pulls -f title=x -f head=work',
  ]);
  expectEach(null, [
    'gh api repos/o/r/pulls/5/comments/9/replies -f body="done"', 'gh api repos/o/r/pulls', 'gh api -X GET repos/o/r/pulls -f state=open',
    "gh api graphql -f query='mutation { addPullRequestReviewThreadReply(input: {}) { clientMutationId } }'",
    "gh api graphql -f query='query { node(id: 1) { ... on PullRequest { title } } }'",
  ]);
});

test('push check: a branch name taken from git is read in the folder the command runs in, not the -C folder', () => {
  const log = path.join(tmp, 'log-current');
  const judged = (command, cwd) => { fs.rmSync(log, { force: true }); const r = bash(command, { FAKE_LOG: log }, cwd); return { ...r, log: fs.existsSync(log) ? fs.readFileSync(log, 'utf8') : '' }; };
  const same = judged('git push -u origin "$(git branch --show-current)"', other);
  assert.equal(same.code, 0, same.err); assert.ok(same.log.includes(ahead), same.log);
  // Run from the other copy, so the name is "work", whatever the repo folder has checked out.
  const from = judged('git -C "' + slash(repo) + '" push origin $(git branch --show-current)', other);
  assert.equal(from.code, 0, from.err); assert.ok(from.log.includes(ahead), 'judged ' + from.log);
  expectEach(/runs first in the same command/, ['git checkout -b fresh && git -C "' + slash(repo) + '" push origin $(git branch --show-current)']);
});

test('push check: ordinary commands that only name a push are allowed', () => {
  expectEach(null, ['chmod +x .git/hooks/pre-push', 'git config push.autoSetupRemote true', 'git log --grep "git push"', 'grep -rn "gh pr create" docs']);
  expectEach(/Where is the button/, ['git push origin HEAD &>/dev/null', 'git push origin HEAD 2>&1 | tail -3']);
});

test('push check: a very long command is answered quickly, and refused when it names a push', () => {
  for (const piece of ['git push x; ', 'gh api "a ', "'$(", 'gh pr -x ', '\\\n']) {
    const r = bash(piece.repeat(Math.ceil(90000 / piece.length)), { FAKE_EXIT: '1' }, other);
    assert.ok(r.ms < 8000, JSON.stringify(piece) + ' took ' + r.ms + ' ms');
  }
  for (const start of ['', 'echo hi &&']) {
    const r = bash(start + '\n'.repeat(190000) + 'git push origin HEAD', { FAKE_EXIT: '1' }, other);
    assert.equal(r.code, 2); assert.ok(r.ms < 8000, start + ' blank lines took ' + r.ms + ' ms');
  }
  expectEach(/could not check this command/, ['git push origin work # ' + 'x'.repeat(210000)]);
  expectEach(null, ['git status # ' + 'x'.repeat(210000)]);
});

test('push check: nothing that can change what is published may run before a push in the same command', () => {
  inOther('tag', 'v1'); inOther('branch', 'stale');
  expectEach(/runs first in the same command/, [
    'git tag -d v1 && git tag v1 && git push -f origin v1', 'git tag -d v1; git tag v1 HEAD; git push -f origin v1', 'git tag -d v1\ngit tag -a v1 -m rel\ngit push -f origin v1',
    'git tag v1-new && git push origin v1-new', 'git branch -D stale && git checkout -b stale && git push -f origin stale', 'git branch -D stale; git switch -c stale; git push -f origin stale',
    'git branch -D stale && git branch stale && git push -f origin stale', 'git checkout -b fresh && git push origin fresh', 'git update-ref refs/heads/stale HEAD; git push origin stale',
    'D=$(date +%s) git commit -qm x && git push origin HEAD', "bash -c 'git commit -am x' && git push", 'git fetch origin pull/5/head:stale && git push origin stale', 'git fetch -f origin; git push',
    './make-commit.sh; git push', 'node tools/x.mjs && git push', 'git pull --rebase && git push', 'export GIT_DIR=/x; git push',
  ]);
  expectEach(/depends on how that runs/, [
    'if ! git push; then echo no; fi', '{ git push; }', '(git push origin HEAD)', 'for i in 1 2; do git push && break; git pull --rebase; done', 'until git push; do sleep 5; done', 'while ! git push; do git pull --rebase; done',
  ]);
  expectEach(/as its own plain command/, ['bash <<EOF\ngit push\nEOF']);
  expectEach(/in the background/, ['cd "' + slash(repo) + '" && npm run dev & git push', 'sleep 1 & git push origin HEAD']);
  expectEach(/changes what git or gh works on/, ['GIT_INDEX_FILE=x git push', 'GH_REPO=o/r gh pr create --fill', 'PATH=/x:$PATH; git push']);
  expectEach(/is not a form of git push/, ['git push origin $B', 'git push origin "refs/heads/*"', 'git push --repo=x', 'git push origin {a,b}', 'git push origin $(git rev-parse HEAD~1):x']);
  expectEach(/can still change/, ['git fetch origin && git push origin origin/develop:x', 'git fetch origin x; git push origin FETCH_HEAD:x',
    'git fetch upstream && git push origin upstream/develop:refs/heads/sync', 'git fetch --all && git push origin upstream/develop~1:x', 'git fetch origin && git push origin v1:x']);
  expectEach(/Where is the button/, ['git fetch origin && git push origin HEAD~0:x', 'git fetch upstream && git push origin ' + spawnSync('git', ['-C', other, 'rev-parse', 'HEAD'], { encoding: 'utf8' }).stdout.trim() + ':refs/heads/x']);
  expectEach(/could not check|as its own plain command/, ['case "$x" in (a) git push;; esac']);
  expectEach(/Where is the button/, ['git add -A; git status --short | head; git fetch -q origin develop && git log --oneline -3 && echo ok && git push origin HEAD', 'cd . && git push -u origin HEAD && gh pr create --fill', 'git push origin :old && git push origin HEAD']);
});

test('push check: a merge or a PR that cannot be read from the command is refused, not passed', () => {
  expectEach(/as its own plain command/, [
    "Q='mutation($id:ID!){mergePullRequest(input:{pullRequestId:$id}){clientMutationId}}'\ngh api graphql -f query=\"$Q\" -f id=x",
    "Q='mutation{markPullRequestReadyForReview(input:{})}'; gh api graphql -f query=\"$Q\"", "Q='mutation{enablePullRequestAutoMerge(input:{})}'; gh api graphql -f query=\"$Q\"",
    "read -r -d '' Q <<'EOF'\nmutation{mergePullRequest(input:{})}\nEOF\ngh api graphql -f query=\"$Q\"", "gh api graphql --input - <<'EOF'\n{\"query\":\"mutation{mergePullRequest(input:{})}\"}\nEOF",
    "cat > q.graphql <<'EOF'\nmutation{mergePullRequest(input:{})}\nEOF\ngh api graphql -F query=@q.graphql", 'URL=repos/o/r/pulls/5/merge; gh api -X PUT "$URL"',
    'gh api repos/o/r/merges -f base=develop -f head=x', 'gh api -X PATCH repos/o/r/git/refs/heads/x -f sha=abc', "gh api graphql -f query='mutation{createCommitOnBranch(input:{})}'", 'gh pr create $ARGS', 'gh pr create --draft "$X"',
  ]);
  expectEach(/writes a file first/, ['echo hi > b.md && gh pr create --title x --body-file b.md', 'cat > b.md <<EOF\nhi\nEOF\ngh pr create --title x -F b.md']);
  expectEach(/text cannot be read before/, ["gh pr create --title x --body-file - <<'EOF'\nhi\nEOF", 'gh pr create --title x -F nope.md', 'gh pr create -dF nope.md --title x', 'gh pr create --title x --body-file=nope.md']);
  expectEach(/Where is the button/, ['gh pr create --title x -b"text"', 'gh pr create --title "$T" --body "$B"', 'gh pr create --draft --title "$T"']);
});

test('push check: a checker that ends well but says nothing is not a pass', () => {
  const r = bash('git push origin HEAD', { FAKE_EXIT: 'silent' }, other);
  assert.equal(r.code, 2); assert.match(r.err, /ended without a result/);
  for (const c of ['gh pr merge 5 && git push', 'git push origin HEAD; git commit -qm y; git push origin HEAD']) assert.match(bash(c, { FAKE_EXIT: '0' }, other).err, /runs first in the same command/, c);
});

test('command reader: operators, comments, heredocs, quotes and wrappers', () => {
  const read = (text) => parse(text).map((x) => x.text ?? x.op);
  assert.deepEqual(read('a "x; y" && b # c; d\ne | f 2>&1 & g'), ['a "x; y"', '&&', 'b', ';', 'e', '|', 'f 2>&1', '&', 'g']);
  assert.deepEqual(read("cat > n.md <<'EOF'\ngit push\nEOF\nls"), ['cat > n.md', ';', 'ls']);
  assert.ok(read('bash <<EOF\ngit push\nEOF').includes('git push'));
  assert.deepEqual(read('(a; b) && c'), ['(', 'a', ';', 'b', ')', '&&', 'c']);
  assert.ok(read("echo it's\ngit push").includes('broken'), 'a quote that never ends is reported');
  assert.deepEqual(gitCommand(['git', '-C', 'a', '-c', 'k=v', '--no-pager', 'push', 'o']), { dirs: ['a'], options: ['-c'], verb: 'push', args: ['o'] });
  assert.deepEqual(pushSources(['-u', 'origin', 'a:b', '+c', '2>&1']), { sources: ['a', 'c'] });
  assert.deepEqual(pushSources(['origin', ':old']), { deletes: true });
  assert.deepEqual(pushSources([]), { sources: [] });
  assert.equal(shellPath('$X/y', repo), undefined);
  assert.deepEqual([...steps(parse('cd docs; git push'), repo)].at(-1).dir, path.join(repo, 'docs'));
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
