// Adversarial tests for the release pre-flight scripts against minimal temp git repos.
// Run: node tools/release/test-preflight-adversarial.mjs
import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { OWNER_DELEGATION_ID } from './check-release-scope.mjs';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(HERE, '..', '..');

const SCRIPTS = {
  releaseScope: path.join(ROOT, 'tools', 'release', 'check-release-scope.mjs'),
  reqCheck: path.join(ROOT, 'tools', 'requirements', 'check.mjs'),
  reconcile: path.join(ROOT, 'tools', 'requirements', 'reconcile-untagged.mjs'),
  markers: path.join(ROOT, 'tools', 'requirements', 'markers-sources.mjs'),
  scopeStatus: path.join(ROOT, 'tools', 'release', 'scope-status.mjs'),
};

function git(cwd, ...args) {
  return execFileSync('git', args, {
    cwd,
    windowsHide: true,
    encoding: 'utf8',
    stdio: ['ignore', 'pipe', 'pipe'],
  });
}

function runNode(scriptPath, args, cwd) {
  return spawnSync(process.execPath, [scriptPath, ...args], {
    cwd,
    windowsHide: true,
    encoding: 'utf8',
  });
}

function makeFixtureRepo({
  backlog,
  scope,
  sourceContent = 'package main\nconst MarkerOne = "Save this connection"\n',
  commits = [{ file: 'cmd/app/main.go', msg: 'BL-1001 implement feature (#101)' }],
} = {}) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'preflight-adv-'));
  git(dir, 'init');
  fs.mkdirSync(path.join(dir, 'docs', 'requirements'), { recursive: true });
  fs.mkdirSync(path.join(dir, 'cmd', 'app'), { recursive: true });
  fs.writeFileSync(path.join(dir, 'cmd', 'app', 'main.go'), sourceContent, 'utf8');
  fs.writeFileSync(path.join(dir, 'docs', 'BACKLOG.md'), backlog, 'utf8');
  fs.writeFileSync(path.join(dir, 'docs', 'requirements', 'rc-scope.json'), JSON.stringify(scope, null, 2), 'utf8');
  git(dir, 'add', '.');
  git(dir, '-c', 'user.name=Test', '-c', 'user.email=test@example.com', 'commit', '-m', 'init');
  git(dir, 'tag', 'v0.1.0-rc.4');
  for (const c of commits) {
    const targetFile = path.join(dir, c.file);
    fs.mkdirSync(path.dirname(targetFile), { recursive: true });
    fs.appendFileSync(targetFile, `\n// ${c.msg.split('\n')[0]}\n`, 'utf8');
    git(dir, 'add', c.file);
    git(dir, '-c', 'user.name=Test', '-c', 'user.email=test@example.com', 'commit', '-m', c.msg);
  }
  return dir;
}

test('control case: all five pre-flight scripts pass when everything is consistent', () => {
  const dir = makeFixtureRepo({
    backlog: '- [x] **BL-1001** [Must, rc.5] Feature one; Merged: PR #101\n',
    scope: {
      'rc.5': {
        cutAt: '2026-12-20T00:00:00Z',
        items: [
          {
            id: 'BL-1001',
            title: 'Feature one',
            approvedRef: 'cmsg_0154i2a1DFEjyop1DCimMhQM1odxLWgC1WBjGmf9zjNvP1',
            markers: ['Save this connection'],
          },
        ],
        deferrals: [],
      },
    },
  });
  try {
    const r1 = runNode(SCRIPTS.releaseScope, ['--target', '5', '--backlog', 'docs/BACKLOG.md', '--scope', 'docs/requirements/rc-scope.json'], dir);
    assert.equal(r1.status, 0, r1.stderr);

    const r2 = runNode(SCRIPTS.reqCheck, ['--rc', '5', '--only', 'S1,S2', '--scope', 'docs/requirements/rc-scope.json', '--backlog', 'docs/BACKLOG.md'], dir);
    assert.equal(r2.status, 0, r2.stderr);

    const r3 = runNode(SCRIPTS.reconcile, ['--rc', '5', '--scope', 'docs/requirements/rc-scope.json', '--backlog', 'docs/BACKLOG.md'], dir);
    assert.equal(r3.status, 0, r3.stderr);

    const r4 = runNode(SCRIPTS.markers, ['--rc', '5', '--scope', 'docs/requirements/rc-scope.json', '--root', dir], dir);
    assert.equal(r4.status, 0, r4.stderr);

    const r5 = runNode(SCRIPTS.scopeStatus, ['--target', '5', '--markers', '--json'], dir);
    assert.equal(r5.status, 0, r5.stderr);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('1. MISSING TAG: approved item in rc-scope.json rc.N without rc tag in BACKLOG fails reconcile-untagged', () => {
  const dir = makeFixtureRepo({
    backlog: '- [ ] **BL-1001** [Must] Missing rc tag\n',
    scope: {
      'rc.5': {
        items: [{ id: 'BL-1001', approvedRef: 'cmsg_abc123', markers: ['Save this connection'] }],
        deferrals: [],
      },
    },
  });
  try {
    const r = runNode(SCRIPTS.reconcile, ['--rc', '5', '--scope', 'docs/requirements/rc-scope.json', '--backlog', 'docs/BACKLOG.md'], dir);
    assert.equal(r.status, 1);
    assert.match(r.stderr, /UNTAGGED-IN-SCOPE BL-1001/);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('2. MISSING IMPLEMENTATION: missing marker fails markers-sources, id collision only in unrelated commit fails S2', () => {
  const dir = makeFixtureRepo({
    backlog: [
      '- [x] **BL-1001** [Must, rc.5] Missing marker; Merged: PR #101',
      '- [ ] **BL-1103** [Must, rc.5] Id collision only',
    ].join('\n') + '\n',
    scope: {
      'rc.5': {
        items: [
          { id: 'BL-1001', approvedRef: 'cmsg_abc123', markers: ['Nonexistent UI String'] },
          { id: 'BL-1103', approvedRef: 'cmsg_abc123', markers: ['Save this connection'] },
        ],
        deferrals: [],
      },
    },
    commits: [
      { file: 'cmd/app/main.go', msg: 'BL-1001 implement feature (#101)' },
      { file: 'cmd/app/main.go', msg: 'unrelated refactor\n\nMentions BL-1103 in body for another thing' },
    ],
  });
  try {
    const rm = runNode(SCRIPTS.markers, ['--rc', '5', '--scope', 'docs/requirements/rc-scope.json', '--root', dir], dir);
    assert.equal(rm.status, 1);
    assert.match(rm.stderr, /MARKER-MISSING-SOURCE BL-1001/);

    const rc = runNode(SCRIPTS.reqCheck, ['--rc', '5', '--only', 'S1,S2', '--scope', 'docs/requirements/rc-scope.json', '--backlog', 'docs/BACKLOG.md'], dir);
    assert.equal(rc.status, 1);
    assert.match(rc.stderr, /S2 BL-1103/);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('3. UNRESOLVED DEPENDENCY: Depends: BL-x open in a later rc triggers BLOCKED-BY in scope-status', () => {
  const dir = makeFixtureRepo({
    backlog: [
      '- [ ] **BL-1001** [Must, rc.5] Needs later item; Depends: BL-1002',
      '- [ ] **BL-1002** [Should, rc.6] Later dependency',
    ].join('\n') + '\n',
    scope: {
      'rc.5': {
        cutAt: '2026-12-20T00:00:00Z',
        items: [{ id: 'BL-1001', approvedRef: 'cmsg_abc123', markers: ['Save this connection'] }],
        deferrals: [],
      },
    },
  });
  try {
    const r = runNode(SCRIPTS.scopeStatus, ['--target', '5', '--now', '2026-12-15T00:00:00Z', '--json'], dir);
    assert.equal(r.status, 1);
    const report = JSON.parse(r.stdout);
    assert.ok(report.hardProblems.some((p) => p.includes('BL-1001') && p.includes('BLOCKED-BY BL-1002')));
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('4. CONFLICTING COMMITMENTS: duplicate rc-scope entries and mismatched backlog/scope rc tags fail', () => {
  // 4a: same item in rc.5 and rc.6 of rc-scope.json
  const dirDup = makeFixtureRepo({
    backlog: '- [x] **BL-1001** [Must, rc.5] Feature one; Merged: PR #101\n',
    scope: {
      'rc.5': { items: [{ id: 'BL-1001', approvedRef: 'cmsg_abc123', markers: ['Save this connection'] }] },
      'rc.6': { items: [{ id: 'BL-1001', approvedRef: 'cmsg_abc123', markers: ['Save this connection'] }] },
    },
  });
  try {
    const rDup = runNode(SCRIPTS.reconcile, ['--rc', '5', '--scope', 'docs/requirements/rc-scope.json', '--backlog', 'docs/BACKLOG.md'], dirDup);
    assert.equal(rDup.status, 1);
    assert.match(rDup.stderr, /CONFLICTING-COMMITMENT: BL-1001/);
  } finally {
    fs.rmSync(dirDup, { recursive: true, force: true });
  }

  // 4b: tagged rc.5 in backlog, listed under rc.6 in rc-scope.json
  const dirMismatch = makeFixtureRepo({
    backlog: '- [ ] **BL-1001** [Must, rc.5] Feature one\n',
    scope: {
      'rc.5': { items: [] },
      'rc.6': { items: [{ id: 'BL-1001', approvedRef: 'cmsg_abc123', markers: ['Save this connection'] }] },
    },
  });
  try {
    const rS1 = runNode(SCRIPTS.reqCheck, ['--rc', '5', '--only', 'S1,S2', '--scope', 'docs/requirements/rc-scope.json', '--backlog', 'docs/BACKLOG.md'], dirMismatch);
    assert.equal(rS1.status, 1);
    assert.match(rS1.stderr, /S1 BL-1001/);

    const rRec = runNode(SCRIPTS.reconcile, ['--rc', '6', '--scope', 'docs/requirements/rc-scope.json', '--backlog', 'docs/BACKLOG.md'], dirMismatch);
    assert.equal(rRec.status, 1);
    assert.match(rRec.stderr, /UNTAGGED-IN-SCOPE BL-1001/);
  } finally {
    fs.rmSync(dirMismatch, { recursive: true, force: true });
  }
});

test('5. REPEATED DEFERRAL: two Moved: lines flagged REPEAT-DEFER and listed first by scope-status', () => {
  const dir = makeFixtureRepo({
    backlog: [
      '- [ ] **BL-1000** [Must, rc.5] Regular blocker item',
      `- [ ] **BL-1002** [Should, rc.5] Twice moved item; Moved: rc.3 -> rc.4; first deferral reason; Moved: rc.4 -> rc.5; second deferral reason; Owner-Delegation: ${OWNER_DELEGATION_ID}`,
    ].join('\n') + '\n',
    scope: {
      'rc.5': {
        cutAt: '2026-12-20T00:00:00Z',
        items: [
          { id: 'BL-1000', approvedRef: 'cmsg_abc123', markers: ['Save this connection'] },
          { id: 'BL-1002', approvedRef: 'cmsg_abc123', markers: ['Save this connection'] },
        ],
      },
    },
  });
  try {
    const r = runNode(SCRIPTS.scopeStatus, ['--target', '5', '--now', '2026-12-15T00:00:00Z', '--json'], dir);
    assert.equal(r.status, 0, r.stdout); // a repeat deferral is a flag, never an approval gate (SCHEDULING-AUTHORITY.md)
    const report = JSON.parse(r.stdout);
    assert.equal(report.counts['REPEAT-DEFER'], 1);
    assert.equal(report.items[0].id, 'BL-1002');
    assert.equal(report.items[0].repeatDefer, true);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('6. BLOCKER MOVED WITHOUT OWNER WORDS: blocker: true moved with only Owner-Delegation fails', () => {
  const dir = makeFixtureRepo({
    backlog: `- [ ] **BL-1001** [Must, rc.6] Blocker item; Moved: rc.5 -> rc.6; trying delegation alone; Owner-Delegation: ${OWNER_DELEGATION_ID}\n`,
    scope: {
      'rc.5': {
        items: [{ id: 'BL-1001', blocker: true, approvedRef: 'cmsg_abc123', markers: ['Save this connection'] }],
        deferrals: [],
      },
    },
  });
  try {
    const rScope = runNode(SCRIPTS.releaseScope, ['--target', '5', '--backlog', 'docs/BACKLOG.md', '--scope', 'docs/requirements/rc-scope.json'], dir);
    assert.equal(rScope.status, 1);
    assert.match(rScope.stderr, /BL-1001.*only nachi can move it/);

    const rStatus = runNode(SCRIPTS.scopeStatus, ['--target', '5', '--json'], dir);
    assert.equal(rStatus.status, 1);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('7. ONE RULE: a Must moved under the standing delegation passes the scope gate, and pre-flight repeats no second rule', () => {
  const dir = makeFixtureRepo({
    backlog: `- [ ] **BL-1001** [Must, rc.6] Not a blocker; Moved: rc.5 -> rc.6; not ready for this cycle; Owner-Delegation: ${OWNER_DELEGATION_ID} and a note written after it\n`,
    scope: { 'rc.5': { items: [], deferrals: [] } },
  });
  try {
    const r = runNode(SCRIPTS.releaseScope, ['--target', '5', '--backlog', 'docs/BACKLOG.md', '--scope', 'docs/requirements/rc-scope.json'], dir);
    assert.equal(r.status, 0, r.stderr);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
  const preflight = fs.readFileSync(path.join(ROOT, 'tools', 'release', 'Preflight-Release.ps1'), 'utf8');
  assert.doesNotMatch(preflight, /without Owner-ack|notmatch 'Owner-ack/, 'move authority belongs to check-release-scope.mjs only');
});
