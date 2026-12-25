import assert from 'node:assert/strict';
import { execFileSync, spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { after, before, describe, test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { historyDir, logDir, resultPath, validate } from '../factory/lib/gate-result.mjs';

const source = fileURLToPath(new URL('../../', import.meta.url));
const gitBash = path.join(process.env.ProgramFiles ?? 'C:/Program Files', 'Git', 'bin', 'bash.exe');
const bash = process.platform === 'win32' && fs.existsSync(gitBash) ? gitBash : 'bash';
const readJson = (file) => JSON.parse(fs.readFileSync(file, 'utf8'));
// Only a hang may reach this. On a PC that runs several gates one fixture gate takes far longer than the few seconds it takes alone, so a
// limit near the normal time fails on load and says nothing about the gate (it stopped four branches on 23 Dec 2026).
const HANG_LIMIT_MS = 180000;
let scratch, seed, env, goRepo;

function git(cwd, ...args) {
  return execFileSync('git', args, { cwd, env, encoding: 'utf8', windowsHide: true }).trim();
}

function write(cwd, file, contents, mode) {
  const target = path.join(cwd, file);
  fs.mkdirSync(path.dirname(target), { recursive: true });
  fs.writeFileSync(target, contents, { mode });
}

before(() => {
  scratch = fs.mkdtempSync(path.join(os.tmpdir(), 'prepush-result-'));
  seed = path.join(scratch, 'seed');
  fs.mkdirSync(seed);
  env = {
    ...Object.fromEntries(Object.entries(process.env).filter(([key]) => !/^(GIT_|BASH_ENV$|ENV$)/i.test(key))),
    GIT_CONFIG_NOSYSTEM: '1', GIT_CONFIG_GLOBAL: path.join(scratch, 'gitconfig'),
    GIT_AUTHOR_NAME: 'Fixture', GIT_AUTHOR_EMAIL: 'fixture@example.invalid',
    GIT_COMMITTER_NAME: 'Fixture', GIT_COMMITTER_EMAIL: 'fixture@example.invalid',
    GIT_ALLOW_PROTOCOL: 'file', GIT_TERMINAL_PROMPT: '0',
    GIT_CONFIG_COUNT: '1', GIT_CONFIG_KEY_0: 'core.excludesFile', GIT_CONFIG_VALUE_0: path.join(scratch, 'ignore'),
    BASH_ENV: path.join(scratch, 'runners.sh').replaceAll('\\', '/'),
  };
  write(scratch, 'ignore', '');
  write(scratch, 'runners.sh', `
git() {
  if [ "$1" = merge-base ] && [ "$3" = HEAD ]; then
    case "$PREPUSH_FIXTURE" in
      marker) cp .git/factory/gate-result.json running.json ;;
      hard-kill) kill -KILL "$$" ;;
    esac
  fi
  command git "$@"
}
node() {
  case "$1" in
    --input-type=module|tools/factory/sync.mjs) command node "$@" ;;
    tools/ci/fast-scope.mjs)
      printf 'go=%s\\nweb=false\\npackages=./internal\\n' "$PREPUSH_FIXTURE_GO" ;;
    tools/factory/auto-start.mjs)
      if [ "$PREPUSH_FIXTURE" = auto-start ]; then
        mkdir -p .forge/fixture
        printf '{}\\n' >.forge/fixture/state.json
        git add .forge/fixture/state.json && git commit --quiet -m auto-start
      fi ;;
    tools/ci/go-test-run.mjs) printf 'fixture test output\\n' ;;
    *) return 0 ;;
  esac
}
go() {
  if [ "$PREPUSH_FIXTURE" = interrupted ] && [ "$1" = vet ]; then kill -TERM "$$"; fi
  if [ "$PREPUSH_FIXTURE" = fail ] && [ "$1" = vet ] && [ -z "\${GOOS:-}" ]; then
    sleep 1
    local i
    for ((i=1; i<=50; i++)); do printf 'assertion line %s\\n' "$i"; done
    return 1
  fi
}
gofmt() { cat >/dev/null; }
golangci-lint() { return 0; }
uname() { printf 'Linux\\n'; }
`);
  git(seed, 'init', '-q', '-b', 'develop');
  for (const file of [
    'tools/ci/prepush.sh', 'tools/ci/prepush-lib.sh', 'tools/ci/fast-scope.mjs',
    'tools/ci/web-scope.mjs', 'tools/ci/impact-map.json',
    'tools/factory/lib/gate-result.mjs', 'tools/factory/lib/gate-class.mjs',
  ]) write(seed, file, fs.readFileSync(path.join(source, file)));
  write(seed, 'tools/factory/sync.mjs', `
import fs from 'node:fs';
const file = '.git/factory/gate-result.json';
if (fs.existsSync(file)) fs.copyFileSync(file, 'sync-result.json');
else fs.writeFileSync('sync-result.json', 'null');
`);
  git(seed, 'add', '.');
  git(seed, 'commit', '-qm', 'base fixture');
});

after(() => {
  if (scratch) fs.rmSync(scratch, { recursive: true, force: true, maxRetries: 5 });
});

function clone(name, { go = false, empty = false } = {}) {
  const cwd = path.join(scratch, `clone ${name}`);
  git(scratch, 'clone', '-q', seed, cwd);
  const changed = go ? 'internal/example.go' : 'docs/fixture.md';
  if (!empty) {
    write(cwd, changed, go ? 'package example\n' : 'fixture\n');
    git(cwd, 'add', changed);
  }
  git(cwd, 'commit', '--allow-empty', '-qm', 'fixture change');
  return {
    cwd, go, changed, head: git(cwd, 'rev-parse', 'HEAD'), base: git(cwd, 'rev-parse', 'origin/develop'),
    file: resultPath({ cwd }), env: { ...env, LOCALAPPDATA: path.join(cwd, 'local state') },
  };
}

async function run(repo, { scenario = '', args = [], cwd = repo.cwd, code = 0, timeout = HANG_LIMIT_MS } = {}) {
  const script = cwd === repo.cwd ? 'tools/ci/prepush.sh' : path.join(repo.cwd, 'tools/ci/prepush.sh');
  fs.rmSync(path.join(repo.cwd, 'sync-result.json'), { force: true });
  // Measure the script exit even if a descendant still has the console descriptors open.
  const outFile = path.join(repo.cwd, '.git', 'prepush.stdout');
  const errFile = path.join(repo.cwd, '.git', 'prepush.stderr');
  const outFd = fs.openSync(outFile, 'w');
  const errFd = fs.openSync(errFile, 'w');
  let exit;
  try {
    exit = await new Promise((resolve, reject) => {
      const child = spawn(bash, [script, '--no-fetch', ...args], {
        cwd, env: { ...repo.env, PREPUSH_FIXTURE: scenario, PREPUSH_FIXTURE_GO: String(repo.go) },
        stdio: ['ignore', outFd, errFd], signal: AbortSignal.timeout(timeout), windowsHide: true,
      });
      child.once('error', reject);
      child.once('exit', (status, signal) => resolve({ status, signal, endedAt: Date.now() }));
    });
  } finally {
    fs.closeSync(outFd);
    fs.closeSync(errFd);
  }
  const out = fs.readFileSync(outFile, 'utf8');
  const err = fs.readFileSync(errFile, 'utf8');
  if (scenario === 'hard-kill') assert.ok(exit.signal === 'SIGKILL' || exit.status > 0, out);
  else assert.equal(exit.status, code, `${out}\n${err}`);
  return { out, err, endedAt: exit.endedAt, result: fs.existsSync(repo.file) ? readJson(repo.file) : null };
}

const step = (result, id) => result.steps.find((entry) => entry.id === id);
let okRun;
async function success() {
  if (!okRun) {
    const repo = clone('successful');
    write(repo.cwd, 'untracked.txt', 'ignored for dirty status\n');
    const oldLog = path.join(logDir(repo.env), 'old.log');
    write(logDir(repo.env), 'old.log', 'old log\n');
    write(logDir(repo.env), 'recent.log', 'recent log\n');
    const old = new Date(Date.now() - 15 * 86400000);
    fs.utimesSync(oldLog, old, old);
    okRun = { ...await run(repo), repo };
  }
  return okRun;
}

describe('Prepush results', { concurrency: 6 }, () => {
  describe('Documentation-only branch', { concurrency: false }, () => {
    let trackedEditRun;
    async function runWithTrackedEdit() {
      if (!trackedEditRun) {
        const { repo } = await success();
        write(repo.cwd, repo.changed, 'tracked edit\n');
        try {
          trackedEditRun = await run(repo, { scenario: 'marker' });
        } finally {
          git(repo.cwd, 'restore', '--', repo.changed);
        }
      }
      return trackedEditRun;
    }

    test('ok-run', async () => {
      const { result, repo } = await success();
      assert.equal(result.verdict, 'pass');
      assert.equal(result.head, repo.head);
      assert.equal(result.testedHead, repo.head);
      assert.equal(result.base, repo.base);
      assert.equal(result.failing, null);
      assert.equal(result.scope, 'full');
      assert.deepEqual(result.steps.map(({ id }) => id), Array.from({ length: 13 }, (_, i) => String(i + 1)));
      assert.deepEqual(result.steps.filter(({ status }) => status === 'ok').map(({ id }) => id), result.required);
      assert.ok(fs.readFileSync(step(result, '1').logFile, 'utf8').includes('branch contains origin/develop'));
    });

    test('not-applicable-marks-na', async () => {
      const { result } = await success();
      assert.deepEqual(result.required, ['1', '2', '3', '4', '13']);
      for (let id = 5; id <= 12; id++) {
        assert.deepEqual(step(result, String(id)), { id: String(id), status: 'na', secs: 0, logFile: '' });
      }
    });

    test('result-final-before-sync', async () => {
      const { repo, result } = await success();
      const seenBySync = readJson(path.join(repo.cwd, 'sync-result.json'));
      assert.deepEqual(seenBySync, result);
      assert.equal(seenBySync.verdict, 'pass');
      assert.equal(step(seenBySync, '13').status, 'ok');
    });

    test('file-validates-against-schema', async () => {
      const { repo } = await success();
      const result = readJson(repo.file);
      const schemaFile = path.join(source, 'tools/factory/gate-result.schema.json');
      const schema = JSON.parse(fs.readFileSync(schemaFile, 'utf8').trimStart());
      assert.deepEqual(validate(result), []);
      assert.ok(schema.required.every((key) => Object.hasOwn(result, key)));
      assert.ok(schema.properties.verdict.enum.includes(result.verdict));
      for (const entry of result.steps) {
        const shape = schema.properties.steps.items;
        assert.ok(shape.required.every((key) => Object.hasOwn(entry, key)));
        assert.ok(shape.properties.status.enum.includes(entry.status));
        assert.ok(entry.secs >= shape.properties.secs.minimum);
      }
    });

    test('result-path-printed', async () => {
      const { repo, out } = await success();
      assert.equal(out.trimEnd().split(/\r?\n/).at(-1), `prepush: gate result: ${repo.file.replaceAll('\\', '/')}`);
    });

    test('history-copy-written', async () => {
      const { repo, result } = await success();
      const dir = historyDir(repo.env);
      const [file, ...others] = fs.readdirSync(dir);
      assert.deepEqual(others, []);
      assert.ok(file.endsWith(`-${result.head.slice(0, 12)}.json`));
      assert.deepEqual(readJson(path.join(dir, file)), result);
    });

    test('old-step-logs-pruned', async () => {
      const { repo } = await success();
      assert.equal(fs.existsSync(path.join(logDir(repo.env), 'old.log')), false);
      assert.equal(fs.readFileSync(path.join(logDir(repo.env), 'recent.log'), 'utf8'), 'recent log\n');
    });

    test('running-marker-written-at-start', async () => {
      const { repo, result: first } = await success();
      assert.equal(first.verdict, 'pass');
      const { result: final } = await runWithTrackedEdit();
      const marker = readJson(path.join(repo.cwd, 'running.json'));
      assert.deepEqual(validate(marker), []);
      assert.equal(marker.verdict, 'running');
      assert.equal(marker.head, repo.head);
      assert.notEqual(marker.runId, first.runId);
      assert.equal(marker.runId, final.runId);
      const killed = (await run(repo, { scenario: 'hard-kill' })).result;
      assert.equal(killed.verdict, 'running');
      assert.equal(killed.head, repo.head);
      assert.notEqual(killed.runId, final.runId);
    });

    test('early-exit-leaves-result', async () => {
      const { repo } = await success();
      const outside = path.join(scratch, 'outside');
      fs.mkdirSync(outside);
      const runs = [
        await run(repo, { args: ['--unknown'], code: 2 }),
        await run(repo, { args: ['--base'], code: 2 }),
        await run(repo, { cwd: outside, code: 2 }),
      ];
      assert.equal(new Set(runs.map(({ result }) => result.runId)).size, runs.length);
      for (const { result, out } of runs) {
        assert.deepEqual(validate(result), []);
        assert.equal(result.verdict, 'uncertain');
        assert.equal(result.reason, 'ended-early');
        assert.equal(result.head, repo.head);
        assert.ok(result.steps.every(({ status, logFile }) => status === 'ended-early' && !logFile));
        assert.match(out, /prepush: gate result: .+gate-result\.json/);
      }
    });

    test('dirty-tree-recorded', async () => {
      const { result: clean } = await success();
      assert.equal(clean.dirty, false);
      const { result } = await runWithTrackedEdit();
      assert.equal(result.dirty, true);
      assert.equal(result.verdict, 'uncertain');
    });

    test('broken-result-module-removes-stale-pass-and-still-syncs', async () => {
      const { repo, result: previous } = await success();
      assert.equal(previous.verdict, 'pass');
      fs.writeFileSync(repo.file, JSON.stringify(previous));
      write(repo.cwd, 'tools/factory/lib/gate-result.mjs', 'throw new Error("broken gate-result fixture");\n');
      const { result, out, err } = await run(repo);
      assert.equal(result, null);
      assert.equal(err.trim(), 'prepush: warning: could not initialize gate result; continuing without gate evidence.');
      assert.match(out, /prepush: ready to push\./);
      assert.doesNotMatch(out, /prepush: gate result:/);
      assert.equal(readJson(path.join(repo.cwd, 'sync-result.json')), null);
    });
  });

  describe('Go changes', { concurrency: false }, () => {
    test('failed-step-names-step', async () => {
      goRepo ??= clone('go steps', { go: true });
      const { result } = await run(goRepo, { scenario: 'fail', code: 1 });
      assert.equal(result.verdict, 'fail');
      assert.equal(step(result, '7').status, 'failed');
      assert.ok(step(result, '7').secs >= 1);
      assert.ok(result.secs >= step(result, '7').secs);
      const log = fs.readFileSync(step(result, '7').logFile, 'utf8').trimEnd().split(/\r?\n/);
      assert.ok(log.includes('assertion line 1'));
      assert.deepEqual(result.failing, { step: '7', class: 'assertion', tail: log.slice(-40) });
      assert.equal(result.failing.tail.length, 40);
    });

    test('skip-tests-marks-skipped', async () => {
      goRepo ??= clone('go steps', { go: true });
      const { result, out } = await run(goRepo, { args: ['--skip-tests', '--skip-web'] });
      assert.equal(result.verdict, 'uncertain');
      assert.equal(step(result, '8').status, 'skipped');
      assert.equal(step(result, '9').status, 'skipped');
      assert.equal(step(result, '12').status, 'skipped');
      assert.equal(step(result, '13').status, 'ok');
      assert.ok(result.required.includes('8') && result.required.includes('9'));
      assert.match(out, /build only: the test was skipped by --skip-tests/);
    });

    test('killed-run-ended-early', async () => {
      const repo = goRepo ??= clone('go steps', { go: true });
      const { result, out } = await run(repo, { scenario: 'interrupted', code: 143 });
      assert.equal(result.verdict, 'uncertain');
      assert.equal(result.reason, 'ended-early');
      // The checks that wait for nothing (steps 1 to 3, 13, 5 and 6) ran before vet (7), where this run is killed: the rest is undone.
      const done = new Set(['1', '2', '3', '5', '6', '13']);
      assert.ok(result.steps.filter(({ id }) => done.has(id)).every(({ status }) => status === 'ok'));
      assert.ok(result.steps.filter(({ id }) => /^\d+$/.test(id) && !done.has(id)).every(({ status }) => status === 'ended-early'));
      assert.match(fs.readFileSync(step(result, '7').logFile, 'utf8'), /== step 7\/13/);
      assert.deepEqual(step(result, '8'), { id: '8', status: 'ended-early', secs: 0, logFile: '' });
      assert.match(out, /NOT FINISHED/);
      assert.match(out, /NOT RUN/);
      assert.equal(fs.existsSync(path.join(repo.cwd, 'sync-result.json')), false);
    });
  });

  test('post-hook-runs-in-order', async () => {
    const repo = clone('hooks');
    const folder = 'tools/ci/prepush-post';
    write(repo.cwd, `${folder}/20-end.sh`, '#!/usr/bin/env bash\necho end >>order\n', 0o755);
    write(repo.cwd, `${folder}/10-first.sh`, '#!/usr/bin/env bash\necho first >>order\necho "fixture hook failure"\nexit 1\n', 0o755);
    write(repo.cwd, `${folder}/00-ignored.txt`, '#!/usr/bin/env bash\necho ignored >>order\n', 0o755);
    const { result } = await run(repo, { code: 1 });
    assert.equal(fs.readFileSync(path.join(repo.cwd, 'order'), 'utf8').replaceAll('\r', ''), 'first\nend\n');
    const ids = ['post/10-first.sh', 'post/20-end.sh'];
    assert.deepEqual(result.steps.slice(-2).map(({ id, status }) => [id, status]), [[ids[0], 'failed'], [ids[1], 'ok']]);
    assert.deepEqual(result.required.slice(-2), ids);
    assert.equal(result.failing.step, ids[0]);
    assert.ok(result.failing.tail.includes('fixture hook failure'));
    assert.deepEqual(readJson(path.join(repo.cwd, 'sync-result.json')), result);
  });

  test('auto-start-commit-keeps-tested-head', async () => {
    const repo = clone('auto-start');
    const { result } = await run(repo, { scenario: 'auto-start' });
    assert.equal(result.testedHead, repo.head);
    assert.equal(result.head, git(repo.cwd, 'rev-parse', 'HEAD'));
    assert.notEqual(result.head, result.testedHead);
    assert.equal(git(repo.cwd, 'diff', '--name-only', repo.head, result.head), '.forge/fixture/state.json');
    assert.deepEqual(readJson(path.join(repo.cwd, 'sync-result.json')), result);
  });

  describe('Early finish with an empty commit', { concurrency: false }, () => {
    let repo;
    before(() => { repo = clone('empty commit', { empty: true }); });

    test('nothing-changed-writes-final-pass-for-empty-commit', async () => {
      const { result, out } = await run(repo);
      assert.deepEqual(validate(result), []);
      assert.equal(result.verdict, 'pass');
      assert.equal(result.reason, undefined);
      assert.equal(result.scope, 'full');
      assert.equal(result.failing, null);
      assert.equal(step(result, '1').status, 'ok');
      assert.ok(result.steps.slice(1).every(({ status }) => status === 'na'));
      assert.match(out, /nothing changed against origin\/develop/);
      assert.equal(fs.existsSync(path.join(repo.cwd, 'sync-result.json')), false);
    });

    test('nothing-changed-preserves-failure-at-base', async () => {
      const { result, out } = await run(repo, { args: ['--base', 'HEAD'], code: 1 });
      assert.deepEqual(validate(result), []);
      assert.equal(result.verdict, 'fail');
      assert.equal(result.reason, undefined);
      assert.equal(result.failing.step, '1');
      assert.ok(result.steps.slice(1).every(({ status }) => status === 'na'));
      assert.match(out, /nothing changed against HEAD/);
    });

    test('missing-base-writes-final-failure', async () => {
      const { result, out } = await run(repo, { args: ['--base', 'missing-ref'], code: 1 });
      assert.deepEqual(validate(result), []);
      assert.equal(result.verdict, 'fail');
      assert.equal(result.reason, undefined);
      assert.equal(result.scope, 'full');
      assert.equal(result.failing.step, '1');
      assert.equal(step(result, '1').status, 'failed');
      assert.match(out, /prepush: cannot continue\./);
    });
  });

  test('leaked-post-hook-output-does-not-hold-up-the-gate', async () => {
    const repo = clone('leaked output');
    const started = path.join(repo.cwd, '.git', 'leaked-sleep');
    write(repo.cwd, 'tools/ci/prepush-post/leak.sh', '#!/usr/bin/env bash\n(sleep 600 & echo "$!" >.git/leaked-sleep)\necho "leaked output fixture"\n', 0o755);
    try {
      const { result, endedAt } = await run(repo);
      const elapsed = endedAt - fs.statSync(started).mtimeMs;
      // The leaked child lives for ten minutes: a gate that waited for it could not end anywhere near this.
      assert.ok(elapsed < 120000, `gate took ${elapsed} ms to finish after the hook leaked a child`);
      assert.equal(result.verdict, 'pass');
      assert.equal(step(result, 'post/leak.sh').status, 'ok');
    } finally {
      if (fs.existsSync(started)) {
        const pid = fs.readFileSync(started, 'utf8').trim();
        spawnSync(bash, ['-c', 'kill "$1" 2>/dev/null', 'bash', pid], { stdio: 'ignore', windowsHide: true });
      }
    }
  });
});

test('a lint run that hangs, for example behind another one, ends as a failure; a finding and a pass keep their own result', () => {
  const script = fs.readFileSync(path.join(source, 'tools/ci/prepush.sh'), 'utf8').replace(/\r\n/gu, '\n');
  assert.match(script, /^ {4}GOOS=linux lint_capped "\$gl" run --allow-serial-runners /mu);
  const functions = [/^lint_capped\(\) \{\n[\s\S]*?\n\}$/mu, /^low\(\) .*$/mu].map((re) => re.exec(script)[0]).join('\n');
  const r = spawnSync(bash, ['-c', `${functions}\nlint_capped sleep 60; echo "hung $?"; lint_capped false; echo "finding $?"; lint_capped true; echo "ok $?"`],
    { env: { ...process.env, PREPUSH_LINT_LIMIT: '2s' }, encoding: 'utf8', timeout: HANG_LIMIT_MS, windowsHide: true });
  assert.equal(r.stdout.replace(/\r/gu, ''), 'hung 124\nfinding 1\nok 0\n');
  assert.match(r.stderr, /This is a failure, not a pass/u);

  // The whole-run limit of a scoped run must still stop the lint, and must let the script write its result.
  const wrapper = /exec timeout (-k 3s) "\$\{scoped_limit\}s" bash/u.exec(script)[1];
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'lint-cap-'));
  try {
    const at = (name) => path.join(dir, name).replaceAll('\\', '/');
    fs.writeFileSync(at('run.sh'), `trap 'echo cleaned' EXIT\ntrap 'exit 143' TERM\n${functions}\nlint_capped "$1" "$2" "$3"\n`);
    // A real program, as golangci-lint is one: it shows that it lives by writing the time.
    fs.writeFileSync(at('lint.mjs'), "import fs from 'node:fs'; setInterval(() => fs.writeFileSync(process.argv[2], String(Date.now())), 100); setTimeout(() => process.exit(), 60000);");
    const cut = spawnSync(bash, ['-c', `timeout ${wrapper} 3s bash "$@"`, 'bash', at('run.sh'), process.execPath.replaceAll('\\', '/'), at('lint.mjs'), at('alive')],
      { encoding: 'utf8', timeout: HANG_LIMIT_MS, windowsHide: true });
    assert.equal(cut.status, 124, cut.stderr);
    assert.match(cut.stdout, /cleaned/u);
    const last = fs.readFileSync(at('alive'), 'utf8');
    spawnSync(process.execPath, ['-e', 'setTimeout(() => {}, 1500)'], { windowsHide: true });
    assert.equal(fs.readFileSync(at('alive'), 'utf8'), last, 'the lint is still running');
  } finally { fs.rmSync(dir, { recursive: true, force: true, maxRetries: 5, retryDelay: 200 }); }
});
