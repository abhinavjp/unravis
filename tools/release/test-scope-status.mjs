import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { test } from 'node:test';
import {
  defaultTargetFromTags,
  evaluateScopeStatus,
  extractItemBodies,
  extractMergedPrNumbers,
  hasRepeatDefer,
} from './scope-status.mjs';

function git(cwd, ...args) {
  return execFileSync('git', args, {
    cwd,
    windowsHide: true,
    encoding: 'utf8',
    stdio: ['ignore', 'pipe', 'pipe'],
  });
}

function makeTempRepo() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'scope-status-test-'));
  git(dir, 'init');
  git(dir, '-c', 'user.name=Test', '-c', 'user.email=test@example.com', 'commit', '--allow-empty', '-m', 'init');
  fs.mkdirSync(path.join(dir, 'docs', 'requirements'), { recursive: true });
  return dir;
}

function commit(dir, msg) {
  git(dir, '-c', 'user.name=Test', '-c', 'user.email=test@example.com', 'commit', '--allow-empty', '-m', msg);
}

// Minimal compatible fallback when sparse workspace omits sibling CI modules.
function fallbackScopeItems(text) {
  const bodies = extractItemBodies(text);
  const items = [];
  const lines = String(text).split(/\r?\n/);
  const re = /^(\s*)- \[([ xX~])\] \*{0,2}([A-Z][A-Z0-9]*(?:-[0-9A-Za-z]+)+?)\*{0,2}(?=[\s:.)]|$)(.*)$/;
  lines.forEach((line, i) => {
    const m = re.exec(line);
    if (!m) return;
    const body = bodies.get(i + 1) ?? m[4];
    const rcMatch = /\brc\.(\d+)\b/.exec(body);
    const movedMatch = /(?:^|[\s;(])Moved:[ \t]+(.*?)(?=;\s*(?:Merged|Moved|Dropped|Owner-ack|Group|Path|Test|Flag):|$)/.exec(body);
    const ackMatch = /(?:^|[\s;(])Owner-ack:[ \t]+(.*?)(?=;\s*(?:Merged|Moved|Dropped|Owner-ack|Group|Path|Test|Flag):|$)/.exec(body);
    items.push({
      id: m[3],
      line: i + 1,
      mark: m[2].toLowerCase(),
      merged: m[2].toLowerCase() === 'x' || /\bMerged:\s*\S+/.test(body),
      dropped: m[2].toLowerCase() === '~',
      rc: rcMatch ? Number(rcMatch[1]) : null,
      must: /\[(?:[^\]]*,\s*)?Must(?:\s*,[^\]]*)?\]/i.test(body),
      ownerAsk: /owner ask/i.test(body),
      moved: movedMatch ? movedMatch[1].trim() : '',
      dropReason: '',
      ownerAck: ackMatch ? ackMatch[1].trim() : '',
    });
  });
  return items;
}

function fallbackCheckReleaseScope({ backlogText, target }) {
  const errors = [];
  for (const it of fallbackScopeItems(backlogText)) {
    if (it.rc === null || it.rc > target || it.merged || it.dropped) continue;
    errors.push(`${it.id} is promised to rc.${it.rc} and is not merged.`);
  }
  return { ok: errors.length === 0, errors, notes: [] };
}

function makeDeps(checkRequirements = () => []) {
  return {
    scopeItems: fallbackScopeItems,
    checkReleaseScope: fallbackCheckReleaseScope,
    checkRequirements,
    execGit: (args, cwd) => git(cwd, ...args),
  };
}

test('Merged PR number present in history is DONE', async () => {
  const dir = makeTempRepo();
  try {
    commit(dir, 'BL-1030 fix login (#1030)');
    fs.writeFileSync(
      path.join(dir, 'docs', 'BACKLOG.md'),
      '- [x] **BL-1030** [Must, rc.92] Login fix; Merged: PR 1030\n',
    );
    fs.writeFileSync(
      path.join(dir, 'docs', 'requirements', 'rc-scope.json'),
      JSON.stringify({ 'rc.92': { cutAt: '2026-12-20T00:00:00Z', items: [], deferrals: [] } }),
    );
    const res = await evaluateScopeStatus({
      target: 92,
      now: new Date('2026-12-15T00:00:00Z'),
      cwd: dir,
      deps: makeDeps(),
    });
    assert.equal(res.exitCode, 0);
    assert.equal(res.report.counts.DONE, 1);
    assert.equal(res.report.items[0].state, 'DONE');
    assert.equal(res.report.items[0].class, 'BLOCKER');
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('Merged PR number absent from history is FALSE-DONE and exits 1', async () => {
  const dir = makeTempRepo();
  try {
    commit(dir, 'BL-1031 something unrelated');
    fs.writeFileSync(
      path.join(dir, 'docs', 'BACKLOG.md'),
      '- [x] **BL-1031** [Must, rc.92] Missing PR; Merged: PR 9999\n',
    );
    fs.writeFileSync(
      path.join(dir, 'docs', 'requirements', 'rc-scope.json'),
      JSON.stringify({ 'rc.92': { cutAt: '2026-12-20T00:00:00Z', items: [], deferrals: [] } }),
    );
    const res = await evaluateScopeStatus({
      target: 92,
      now: new Date('2026-12-15T00:00:00Z'),
      cwd: dir,
      deps: makeDeps(),
    });
    assert.equal(res.exitCode, 1);
    assert.equal(res.report.counts['FALSE-DONE'], 1);
    assert.equal(res.report.items[0].state, 'FALSE-DONE');
    assert.equal(res.report.items[0].hardProblem, true);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('[x] item without a commit mentioning its id is FALSE-DONE', async () => {
  const dir = makeTempRepo();
  try {
    fs.writeFileSync(
      path.join(dir, 'docs', 'BACKLOG.md'),
      '- [x] **BL-2001** [Should, rc.92] Ticked without commit\n',
    );
    fs.writeFileSync(
      path.join(dir, 'docs', 'requirements', 'rc-scope.json'),
      JSON.stringify({ 'rc.92': { cutAt: '2026-12-20T00:00:00Z', items: [], deferrals: [] } }),
    );
    const res = await evaluateScopeStatus({
      target: 92,
      now: new Date('2026-12-15T00:00:00Z'),
      cwd: dir,
      deps: makeDeps(),
    });
    assert.equal(res.exitCode, 1);
    assert.equal(res.report.counts['FALSE-DONE'], 1);
    assert.equal(res.report.items[0].state, 'FALSE-DONE');
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('two Moved entries without a later Owner-ack is REPEAT-DEFER warning and exits 0', async () => {
  const dir = makeTempRepo();
  try {
    fs.writeFileSync(
      path.join(dir, 'docs', 'BACKLOG.md'),
      '- [ ] **BL-3001** [Must, rc.92] Deferred twice; Moved: rc.90 -> rc.91; waiting on vendor; Owner-ack: 2026-12-01; Moved: rc.91 -> rc.92; still waiting on vendor\n',
    );
    fs.writeFileSync(
      path.join(dir, 'docs', 'requirements', 'rc-scope.json'),
      JSON.stringify({ 'rc.92': { cutAt: '2026-12-20T00:00:00Z', items: [], deferrals: [] } }),
    );
    const res = await evaluateScopeStatus({
      target: 92,
      now: new Date('2026-12-15T00:00:00Z'),
      cwd: dir,
      deps: makeDeps(),
    });
    assert.equal(res.exitCode, 0);
    assert.equal(res.report.counts['REPEAT-DEFER'], 1);
    assert.equal(res.report.items[0].repeatDefer, true);
    assert.match(res.report.items[0].why, /REPEAT-DEFER/);
    assert.match(res.report.warnings.join('\n'), /REPEAT-DEFER/);
    assert.ok(!res.report.hardProblems.some((p) => /REPEAT-DEFER/.test(p)));
    assert.match(res.markdown, /goes first in the next cycle/);

    assert.equal(
      hasRepeatDefer('Moved: rc.90 -> rc.91; aaaaaaaaaaa; Moved: rc.91 -> rc.92; bbbbbbbbbbb; Owner-ack: 2026-12-10'),
      false,
    );
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('unbuilt Must with cutAt 48h away exits 0 with warning, with cutAt 10h away exits 1', async () => {
  const dir = makeTempRepo();
  try {
    fs.writeFileSync(
      path.join(dir, 'docs', 'BACKLOG.md'),
      '- [ ] **BL-4001** [Must, rc.92] Unbuilt must item\n',
    );
    fs.writeFileSync(
      path.join(dir, 'docs', 'requirements', 'rc-scope.json'),
      JSON.stringify({ 'rc.92': { cutAt: '2026-12-17T00:00:00Z', items: [], deferrals: [] } }),
    );

    const res48 = await evaluateScopeStatus({
      target: 92,
      now: new Date('2026-12-15T00:00:00Z'),
      cwd: dir,
      deps: makeDeps(),
    });
    assert.equal(res48.exitCode, 0);
    assert.equal(res48.report.items[0].class, 'BLOCKER');
    assert.equal(res48.report.items[0].state, 'NOT-STARTED');
    assert.ok(res48.report.warnings.length > 0, 'should emit warning when 48h away');
    assert.match(res48.markdown, /WARNING \(AT RISK\)/);

    const res10 = await evaluateScopeStatus({
      target: 92,
      now: new Date('2026-12-16T14:00:00Z'),
      cwd: dir,
      deps: makeDeps(),
    });
    assert.equal(res10.exitCode, 1);
    assert.ok(res10.report.hardProblems.length > 0, 'should fail when 10h away');
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('Should items are TARGET and never fail on NOT-STARTED', async () => {
  const dir = makeTempRepo();
  try {
    fs.writeFileSync(
      path.join(dir, 'docs', 'BACKLOG.md'),
      '- [ ] **BL-5001** [Should, rc.92] Nice to have\n',
    );
    fs.writeFileSync(
      path.join(dir, 'docs', 'requirements', 'rc-scope.json'),
      JSON.stringify({ 'rc.92': { cutAt: '2026-12-17T00:00:00Z', items: [], deferrals: [] } }),
    );
    const res = await evaluateScopeStatus({
      target: 92,
      now: new Date('2026-12-15T00:00:00Z'),
      cwd: dir,
      deps: makeDeps(),
    });
    assert.equal(res.exitCode, 0);
    assert.equal(res.report.items[0].class, 'TARGET');
    assert.equal(res.report.items[0].state, 'NOT-STARTED');
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('--json output is valid JSON and report structure matches', async () => {
  const dir = makeTempRepo();
  try {
    commit(dir, 'BL-6001 work in progress');
    fs.writeFileSync(
      path.join(dir, 'docs', 'BACKLOG.md'),
      '- [ ] **BL-6001** [Must, rc.92] In flight item\n',
    );
    fs.writeFileSync(
      path.join(dir, 'docs', 'requirements', 'rc-scope.json'),
      JSON.stringify({ 'rc.92': { cutAt: '2026-12-20T00:00:00Z', items: [], deferrals: [] } }),
    );
    const res = await evaluateScopeStatus({
      target: 92,
      now: new Date('2026-12-15T00:00:00Z'),
      cwd: dir,
      deps: makeDeps(),
    });
    const parsed = JSON.parse(JSON.stringify(res.report));
    assert.equal(parsed.target, 92);
    assert.equal(parsed.items[0].state, 'IN-FLIGHT');
    assert.equal(parsed.counts['IN-FLIGHT'], 1);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('defaultTargetFromTags uses semver order and adds 1', () => {
  const fakeGit = () => ['v0.1.0-rc.9', 'v0.1.0-rc.10', 'v0.1.0-rc.2'].join('\n');
  assert.equal(defaultTargetFromTags(fakeGit), 11);
});

test('extractMergedPrNumbers parses PR and # forms', () => {
  assert.deepEqual(extractMergedPrNumbers('Merged: PR 1030'), ['1030']);
  assert.deepEqual(extractMergedPrNumbers('Merged: #1031, PR #1032'), ['1031', '1032']);
});

test('CLI exits 2 on invalid --target', () => {
  let code = 0;
  try {
    execFileSync(process.execPath, ['tools/release/scope-status.mjs', '--target', 'not-an-rc'], {
      stdio: 'pipe',
    });
  } catch (e) {
    code = e.status;
  }
  assert.equal(code, 2);
});

test('--markers reports MARKER-MISSING-SOURCE and exits 1 when a marker is missing from sources', async () => {
  const dir = makeTempRepo();
  try {
    commit(dir, 'BL-7001 add feature (#7001)');
    fs.writeFileSync(
      path.join(dir, 'docs', 'BACKLOG.md'),
      '- [x] **BL-7001** [Must, rc.92] Feature; Merged: PR 7001\n',
    );
    fs.writeFileSync(
      path.join(dir, 'docs', 'requirements', 'rc-scope.json'),
      JSON.stringify({
        'rc.92': {
          cutAt: '2026-12-20T00:00:00Z',
          items: [{ id: 'BL-7001', kind: 'ui', markers: ['Present Label', 'Missing Label'] }],
          deferrals: [],
        },
      }),
    );
    fs.mkdirSync(path.join(dir, 'web', 'src'), { recursive: true });
    fs.writeFileSync(path.join(dir, 'web', 'src', 'App.svelte'), '<div>Present Label</div>');
    git(dir, 'add', 'web/src/App.svelte');

    const res = await evaluateScopeStatus({
      target: 92,
      now: new Date('2026-12-15T00:00:00Z'),
      cwd: dir,
      deps: makeDeps(),
      markers: true,
    });
    assert.equal(res.exitCode, 1);
    assert.equal(res.report.ok, false);
    assert.equal(res.report.hardProblems.length, 1);
    assert.match(res.report.hardProblems[0], /MARKER-MISSING-SOURCE/);
    assert.match(res.report.hardProblems[0], /BL-7001/);
    assert.match(res.report.hardProblems[0], /Missing Label/);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('--markers exits 0 when all non-doc markers are present in tracked sources', async () => {
  const dir = makeTempRepo();
  try {
    commit(dir, 'BL-7002 add feature (#7002)');
    fs.writeFileSync(
      path.join(dir, 'docs', 'BACKLOG.md'),
      '- [x] **BL-7002** [Must, rc.92] Feature; Merged: PR 7002\n',
    );
    fs.writeFileSync(
      path.join(dir, 'docs', 'requirements', 'rc-scope.json'),
      JSON.stringify({
        'rc.92': {
          cutAt: '2026-12-20T00:00:00Z',
          items: [
            { id: 'BL-7002', kind: 'ui', markers: ['Present Label'] },
            { id: 'BL-7003', kind: 'doc', markers: ['Doc Only Marker'] },
          ],
          deferrals: [],
        },
      }),
    );
    fs.mkdirSync(path.join(dir, 'web', 'src'), { recursive: true });
    fs.writeFileSync(path.join(dir, 'web', 'src', 'App.svelte'), '<div>Present Label</div>');
    git(dir, 'add', 'web/src/App.svelte');

    const res = await evaluateScopeStatus({
      target: 92,
      now: new Date('2026-12-15T00:00:00Z'),
      cwd: dir,
      deps: makeDeps(),
      markers: true,
    });
    assert.equal(res.exitCode, 0);
    assert.equal(res.report.ok, true);
    assert.equal(res.report.hardProblems.length, 0);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});
