// Offline tests for tools/release/check-release-scope.mjs. Run: node --test --test-reporter=tap tools/release/test-check-release-scope.mjs
import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { scopeItems, checkReleaseScope, parseTarget, OWNER_DELEGATION_ID } from './check-release-scope.mjs';

const CLI = path.join(path.dirname(fileURLToPath(import.meta.url)), 'check-release-scope.mjs');

const open = [
  '- [ ] **BL-1055** [UI, rc.90] first thing',
  '- [ ] **BL-1056** [backend, rc.90] second thing',
  '- [ ] **BL-1088** [Must, UI, security, owner ask 2026-12-11, rc.90] owner ask thing',
  '- [ ] **BL-1089** [Must, UI, rc.90] must thing',
  '- [ ] **BL-1090** [Must, backend, rc.90] another must',
  '- [ ] **BL-1091** [UI, rc.89] older promise',
].join('\n');
const ids = (r) => r.errors.map((e) => /^(BL-\d+)/.exec(e)[1]);

test('scopeItems parses tags and fields', () => {
  const [it] = scopeItems('- [ ] **BL-1089** [Must, UI, security, owner ask 2026-12-11, rc.90] text ; Moved: rc.90 -> rc.91; no longer needed because x; Owner-ack: 2026-12-13');
  assert.equal(it.id, 'BL-1089');
  assert.equal(it.rc, 90);
  assert.equal(it.must, true);
  assert.equal(it.ownerAsk, true);
  assert.equal(it.merged, false);
  assert.equal(it.moved, 'rc.90 -> rc.91; no longer needed because x');
  assert.equal(it.ownerAck, '2026-12-13');
  const m = scopeItems('- [x] BL-1 [rc.1] a\n- [ ] BL-2 [rc.1] b ; Merged: PR 9\n- [~] BL-3 [rc.1] c ; Dropped: not needed anymore');
  assert.deepEqual(m.map((x) => [x.merged, x.dropped]), [[true, false], [true, false], [false, true]]);
  assert.equal(m[2].dropReason, 'not needed anymore');
});

test('rule A fails for the rc.90 situation at target 90', () => {
  const r = checkReleaseScope({ backlogText: open, target: 90 });
  assert.equal(r.ok, false);
  assert.deepEqual(ids(r), ['BL-1055', 'BL-1056', 'BL-1088', 'BL-1089', 'BL-1090', 'BL-1091']);
  assert.match(r.errors[0], /BL-1055 is promised to rc\.90 and is not merged\. Merge it \(tick it or add "Merged: <PR>"\), or move it: change its tag to a later rc\.K \(K > 90\) and add "Moved: rc\.90 -> rc\.K; <reason>"/);
});

test('rule A fails for the rc.90 situation at target 91', () => {
  const r = checkReleaseScope({ backlogText: open, target: 91 });
  assert.equal(r.ok, false);
  assert.equal(r.errors.length, 6);
});

test('rule A passes when merged via [x] or Merged:', () => {
  const text = open.split('\n').map((l, i) => (i % 2 ? l.replace('[ ]', '[x]') : `${l} ; Merged: PR ${900 + i}`)).join('\n');
  const r = checkReleaseScope({ backlogText: text, target: 91 });
  assert.deepEqual(r.errors, []);
  assert.equal(r.ok, true);
  assert.equal(r.notes[0], 'scope rc.91: 6 promised items merged, 0 moved with reasons');
});

test('a later-rc item is not an error', () => {
  const r = checkReleaseScope({ backlogText: '- [ ] **BL-5** [UI, rc.95] later\n- [ ] **BL-6** [UI] no rc', target: 91 });
  assert.equal(r.ok, true);
});

const base = [
  '- [ ] **BL-10** [UI, rc.91] plain',
  '- [ ] **BL-11** [Must, UI, owner ask 2026-12-11, rc.91] owner thing',
  '- [ ] **BL-12** [UI, rc.91] to be dropped',
  '- [ ] **BL-13** [UI, rc.91] to be removed',
  '- [x] **BL-14** [UI, rc.91] done already',
].join('\n');

test('rule B: retagged rc.91 -> rc.92 without Moved fails', () => {
  const cur = base.replace('[UI, rc.91] plain', '[UI, rc.92] plain');
  const r = checkReleaseScope({ backlogText: cur, baseText: base, target: 91 });
  assert.ok(r.errors.some((e) => e.startsWith('BL-10 ') && /moved silently/.test(e)));
});

test('rule B: retag with a reason passes', () => {
  const cur = base.replace('[UI, rc.91] plain', '[UI, rc.92] plain ; Moved: rc.91 -> rc.92; blocked on the signing vendor');
  const r = checkReleaseScope({ backlogText: cur, baseText: base, target: 91 });
  assert.ok(!ids(r).includes('BL-10'));
  assert.match(r.notes[0], /1 moved with reasons/);
});

test('rule B: reason too short or wrong rc fails', () => {
  const short = base.replace('[UI, rc.91] plain', '[UI, rc.92] plain ; Moved: rc.91 -> rc.92; later');
  assert.ok(ids(checkReleaseScope({ backlogText: short, baseText: base, target: 91 })).includes('BL-10'));
  const wrong = base.replace('[UI, rc.91] plain', '[UI, rc.92] plain ; Moved: rc.90 -> rc.92; blocked on the signing vendor');
  assert.ok(ids(checkReleaseScope({ backlogText: wrong, baseText: base, target: 91 })).includes('BL-10'));
});

test('rule B: Must / owner ask also needs Owner-ack', () => {
  const moved = '[Must, UI, owner ask 2026-12-11, rc.92] owner thing ; Moved: rc.91 -> rc.92; blocked on the signing vendor';
  const noAck = base.replace('[Must, UI, owner ask 2026-12-11, rc.91] owner thing', moved);
  const r1 = checkReleaseScope({ backlogText: noAck, baseText: base, target: 91 });
  assert.ok(r1.errors.some((e) => e.startsWith('BL-11 ') && /needs Owner-ack: <date>/.test(e)));
  const ack = base.replace('[Must, UI, owner ask 2026-12-11, rc.91] owner thing', `${moved}; Owner-ack: 2026-12-13`);
  const r2 = checkReleaseScope({ backlogText: ack, baseText: base, target: 91 });
  assert.ok(!ids(r2).includes('BL-11'));
});

test('rule B: an item removed from the text fails', () => {
  const cur = base.split('\n').filter((l) => !l.includes('BL-13')).join('\n');
  const r = checkReleaseScope({ backlogText: cur, baseText: base, target: 91 });
  assert.ok(r.errors.some((e) => e.startsWith('BL-13 ') && /removed/.test(e)));
});

test('rule B: dropped [~] needs Dropped: or Moved: with a reason', () => {
  const bare = base.replace('- [ ] **BL-12**', '- [~] **BL-12**');
  assert.ok(ids(checkReleaseScope({ backlogText: bare, baseText: base, target: 91 })).includes('BL-12'));
  const withDrop = bare.replace('to be dropped', 'to be dropped ; Dropped: the feature was replaced by BL-99');
  assert.ok(!ids(checkReleaseScope({ backlogText: withDrop, baseText: base, target: 91 })).includes('BL-12'));
  const withMoved = bare.replace('to be dropped', 'to be dropped ; Moved: rc.91 -> none; not needed any more');
  assert.ok(!ids(checkReleaseScope({ backlogText: withMoved, baseText: base, target: 91 })).includes('BL-12'));
});

test('rule B: merged in current never errors, merged in base is ignored', () => {
  const cur = base.replace('- [ ] **BL-10**', '- [x] **BL-10**').split('\n').filter((l) => !l.includes('BL-14')).join('\n');
  const r = checkReleaseScope({ backlogText: cur, baseText: base, target: 91 });
  assert.ok(!ids(r).includes('BL-10'));
  assert.ok(!ids(r).includes('BL-14'));
});

test('fenced code blocks are ignored', () => {
  const text = '```\n- [ ] **BL-1** [UI, rc.90] example in a fence\n```\n- [ ] **BL-2** [UI, rc.95] real';
  assert.equal(scopeItems(text).length, 1);
  assert.equal(checkReleaseScope({ backlogText: text, target: 91 }).ok, true);
});

test('indented continuation lines belong to the item', () => {
  const text = '- [ ] **BL-1** [UI, rc.90] first line\n    more text ; Merged: PR 5\n- [ ] **BL-2** [UI] other';
  assert.equal(scopeItems(text)[0].merged, true);
  assert.equal(checkReleaseScope({ backlogText: text, target: 90 }).ok, true);
});

test('version parsing', () => {
  assert.equal(parseTarget('0.1.0-rc.91'), 91);
  assert.equal(parseTarget('v0.1.0-rc.91'), 91);
  assert.equal(parseTarget('91'), 91);
  assert.equal(parseTarget('0.1.0'), null);
  assert.equal(parseTarget('v0.1.0'), null);
  assert.equal(parseTarget('0'), null);
  assert.equal(parseTarget('abc'), null);
});

test('CLI exit codes 0, 1, 2', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'scope-'));
  try {
    const good = path.join(dir, 'good.md');
    const bad = path.join(dir, 'bad.md');
    fs.writeFileSync(good, '- [x] **BL-1** [UI, rc.90] done\n');
    fs.writeFileSync(bad, open);
    const run = (...args) => spawnSync(process.execPath, [CLI, ...args], { encoding: 'utf8', cwd: dir, windowsHide: true });
    const ok = run('--target', 'v0.1.0-rc.91', '--backlog', good);
    assert.equal(ok.status, 0);
    assert.match(ok.stdout, /^note: scope rc\.91: 1 promised items merged/m);
    const fail = run('--target', '91', '--backlog', bad);
    assert.equal(fail.status, 1);
    assert.match(fail.stderr, /^ERROR: BL-1055 is promised/m);
    assert.equal(run('--target', '0.1.0', '--backlog', good).status, 2);
    assert.equal(run('--backlog', good).status, 2);
    assert.equal(run('--target', '91', '--backlog', path.join(dir, 'missing.md')).status, 2);
    assert.equal(run('--target', '91', '--backlog', good, '--base-backlog', path.join(dir, 'missing.md')).status, 2);
    assert.equal(run('--target', '91', '--backlog', good, '--base-backlog', bad).status, 1);
    // a ref that cannot be read is "cannot judge" (cwd is a temp dir, not the repository)
    assert.equal(run('--target', '91', '--backlog', good, '--base-ref', 'no-such-ref').status, 2);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

const singleBase = '- [ ] **BL-11** [Must, UI, owner ask 2026-12-11, rc.91] owner thing';

test('Owner-Delegation: non-blocker Must/owner ask passes, wrong id fails', () => {
  const moved = '[Must, UI, owner ask 2026-12-11, rc.92] owner thing ; Moved: rc.91 -> rc.92; blocked on the signing vendor';
  const okCur = singleBase.replace('[Must, UI, owner ask 2026-12-11, rc.91] owner thing', `${moved}; Owner-Delegation: ${OWNER_DELEGATION_ID}`);
  const rOk = checkReleaseScope({ backlogText: okCur, baseText: singleBase, target: 91 });
  assert.equal(rOk.ok, true);
  assert.equal(rOk.errors.length, 0);

  const badCur = singleBase.replace('[Must, UI, owner ask 2026-12-11, rc.91] owner thing', `${moved}; Owner-Delegation: cmsg_WRONGID123`);
  const rBad = checkReleaseScope({ backlogText: badCur, baseText: singleBase, target: 91 });
  assert.equal(rBad.ok, false);
  assert.ok(rBad.errors.some((e) => e.includes('BL-11') && /invalid Owner-Delegation/.test(e)));
});

test('Owner-Delegation: blocker fails without Owner-ack cmsg id, passes with Owner-ack', () => {
  const moved = '[Must, UI, owner ask 2026-12-11, rc.92] owner thing ; Moved: rc.91 -> rc.92; blocked on the signing vendor';
  const delOnly = singleBase.replace('[Must, UI, owner ask 2026-12-11, rc.91] owner thing', `${moved}; Owner-Delegation: ${OWNER_DELEGATION_ID}`);

  // Blocker via rc-scope.json items
  const rScopeItem = checkReleaseScope({
    backlogText: delOnly,
    baseText: singleBase,
    target: 91,
    scopeData: { 'rc.91': { items: [{ id: 'BL-11', blocker: true }], deferrals: [] } },
  });
  assert.equal(rScopeItem.ok, false);
  assert.ok(rScopeItem.errors.some((e) => e.includes('BL-11') && /only nachi can move it/.test(e)));

  // Blocker via rc-scope.json deferrals
  const rScopeDef = checkReleaseScope({
    backlogText: delOnly,
    baseText: singleBase,
    target: 91,
    scopeData: { 'rc.91': { items: [], deferrals: [{ id: 'BL-11', blocker: true }] } },
  });
  assert.equal(rScopeDef.ok, false);
  assert.ok(rScopeDef.errors.some((e) => e.includes('BL-11') && /only nachi can move it/.test(e)));

  // Blocker via BACKLOG Blocker: true
  const backlogBlocker = singleBase.replace('[Must, UI, owner ask 2026-12-11, rc.91] owner thing', `${moved}; Blocker: true; Owner-Delegation: ${OWNER_DELEGATION_ID}`);
  const rBacklogBlocker = checkReleaseScope({ backlogText: backlogBlocker, baseText: singleBase, target: 91 });
  assert.equal(rBacklogBlocker.ok, false);
  assert.ok(rBacklogBlocker.errors.some((e) => e.includes('BL-11') && /only nachi can move it/.test(e)));

  // Blocker with Owner-ack + cmsg id passes
  const ackedBlocker = singleBase.replace('[Must, UI, owner ask 2026-12-11, rc.91] owner thing', `${moved}; Blocker: true; Owner-ack: 2026-12-15 (cmsg_owner123)`);
  const rAck = checkReleaseScope({ backlogText: ackedBlocker, baseText: singleBase, target: 91 });
  assert.equal(rAck.ok, true);
});

test('Owner-Delegation: second and third moves warn REPEAT-DEFER and pass', () => {
  const twoMoves = [
    '- [ ] **BL-11** [Must, UI, owner ask 2026-12-11, rc.93] owner thing',
    '  Moved: rc.91 -> rc.92; waiting on vendor build;',
    '  Moved: rc.92 -> rc.93; still waiting on vendor;',
    `  Owner-Delegation: ${OWNER_DELEGATION_ID}`,
  ].join(' ');
  const r2 = checkReleaseScope({ backlogText: twoMoves, baseText: singleBase, target: 91 });
  assert.equal(r2.ok, true);
  assert.ok(r2.warnings.some((w) => /REPEAT-DEFER/.test(w) && w.includes('BL-11')));

  const threeMoves = [
    '- [ ] **BL-11** [Must, UI, owner ask 2026-12-11, rc.94] owner thing',
    '  Moved: rc.91 -> rc.92; waiting on vendor build;',
    '  Moved: rc.92 -> rc.93; still waiting on vendor;',
    '  Moved: rc.93 -> rc.94; third deferral attempt;',
    `  Owner-Delegation: ${OWNER_DELEGATION_ID}`,
  ].join(' ');
  const r3 = checkReleaseScope({ backlogText: threeMoves, baseText: singleBase, target: 91 });
  assert.equal(r3.ok, true);
  assert.equal(r3.errors.length, 0);
  assert.ok(r3.warnings.some((w) => /REPEAT-DEFER/.test(w) && w.includes('BL-11') && /moved 3 times/.test(w)));
});

test('Owner-Delegation: Must item moved a third time with valid Owner-Delegation passes', () => {
  const mustBase = '- [ ] **BL-15** [Must, UI, rc.91] must item';
  const threeMoves = [
    '- [ ] **BL-15** [Must, UI, rc.94] must item',
    '  Moved: rc.91 -> rc.92; waiting on vendor build;',
    '  Moved: rc.92 -> rc.93; still waiting on vendor;',
    '  Moved: rc.93 -> rc.94; third deferral with delegation;',
    `  Owner-Delegation: ${OWNER_DELEGATION_ID}`,
  ].join(' ');
  const r = checkReleaseScope({ backlogText: threeMoves, baseText: mustBase, target: 91 });
  assert.equal(r.ok, true);
  assert.equal(r.errors.length, 0);
  assert.ok(r.warnings.some((w) => w === `REPEAT-DEFER BL-15: moved 3 times under Owner-Delegation (goes first in the next cycle)`));
});

test('Owner-Delegation: Blocker: true item moved with Owner-Delegation only still fails', () => {
  const blockerBase = '- [ ] **BL-16** [Must, UI, rc.91] blocker item; Blocker: true';
  const movedBlocker = [
    '- [ ] **BL-16** [Must, UI, rc.92] blocker item',
    '  Moved: rc.91 -> rc.92; waiting on vendor build;',
    '  Blocker: true;',
    `  Owner-Delegation: ${OWNER_DELEGATION_ID}`,
  ].join(' ');
  const r = checkReleaseScope({ backlogText: movedBlocker, baseText: blockerBase, target: 91 });
  assert.equal(r.ok, false);
  assert.ok(r.errors.some((e) => e.includes('BL-16') && /only nachi can move it/.test(e)));
});

test('field parsing is case-sensitive for lowercase prose', () => {
  const [droppedProse, movedProse] = scopeItems([
    '- [ ] **BL-201** [rc.5] note about dropped: x in prose',
    '- [ ] **BL-202** [rc.5] note about moved: rc.5 -> rc.6; reason in prose',
  ].join('\n'));
  assert.equal(droppedProse.dropReason, '');
  assert.equal(movedProse.moved, '');
});

test('real docs/BACKLOG.md: no item has non-empty dropReason unless mark is ~ or text contains Dropped:', () => {
  const backlogPath = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../docs/BACKLOG.md');
  const items = scopeItems(fs.readFileSync(backlogPath, 'utf8'));
  assert.ok(items.length > 0);
  for (const it of items) {
    if (it.dropReason) {
      assert.ok(
        it.mark === '~' || it.body.includes('Dropped:'),
        `${it.id} has unexpected dropReason: ${it.dropReason}`,
      );
    }
  }
});
