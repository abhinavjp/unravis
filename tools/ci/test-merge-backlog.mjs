import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { FILE, main, mergeBacklog, settleRow, nextSteps } from './merge-backlog.mjs';

const row = (id, text, tag = 'rc.105', box = ' ') => `- [${box}] **${id}** [Should, bug${tag ? `, ${tag}` : ''}] ${text}`;
const roll = (r, from, to) => `${r.replace(`rc.${from}`, `rc.${to}`)}; Moved: rc.${from} -> rc.${to}; rolled at the rc.${from} freeze on 2026-12-25, not merged then`;
const file = (...rows) => ['# Backlog', '', 'Intro.', '', ...rows, ''].join('\n');
const A = row('BL-1', 'First.'); const B = row('BL-2', 'Second.');

test('both sides add a row at the end: develop first, then the branch', () => {
  const r = mergeBacklog({ base: file(A), branch: file(A, row('BL-3', 'Mine.')), develop: file(A, B) });
  assert.equal(r.text, file(A, B, row('BL-3', 'Mine.'))); assert.equal(r.settled, 1);
});

test('the branch writes in a row that the release moved on: the text of the branch, the tag and the note of the release', () => {
  const mine = A.replace('First.', 'First. Built in PR #9.');
  const r = mergeBacklog({ base: file(A), branch: file(mine), develop: file(roll(A, 105, 106)) });
  assert.equal(r.text, file(roll(mine, 105, 106)));
  const twice = roll(roll(A, 105, 106), 106, 107);
  assert.equal(settleRow(A, mine, twice).row, roll(roll(mine, 105, 106), 106, 107), 'two releases in between');
  assert.match(settleRow(A, A.replace('[ ]', '[x]'), roll(A, 105, 106)).row, /^- \[x\].*rc\.106\]/u, 'a tick stays');
});

test('a real disagreement is refused, with the row named', () => {
  const why = (base, branch, develop) => { const r = mergeBacklog({ base, branch, develop }); assert.equal(r.text, undefined); return r.why.join('\n'); };
  assert.match(why(file(A), file(`${A} One.`), file(`${A} Two.`)), /BL-1 was changed on both sides/u);
  assert.match(why(file(A), file(A, row('BL-3', 'Mine.')), file(A, row('BL-3', 'Theirs.'))), /BL-3 is a new item on both sides.*needs a new number/u);
  assert.match(why(file(A, B), file(A, row('BL-3', 'Mine.')), file(A, `${B} More.`)), /BL-2 was removed on one side and changed on the other/u);
  const more = '  - evidence';
  assert.match(why(file(A, more), file(row('BL-3', 'Mine.'), A, more), file(`${A} Two.`, more)), /would move to another row: "- evidence"/u, 'the lines under a row stay with it');
  assert.match(why(file(A, '', more), file(row('BL-3', 'Mine.'), A, '', more), file(`${A} Two.`, '', more)), /would move to another row/u, 'also after an empty line');
  assert.match(why(file(A), file(A, `  ${row('BL-3', 'Under one.')}`), file(A, B)), /not a backlog row of its own.*BL-3/u, 'a row under another row');
  assert.match(why(file(A), file(A, row('BL-3', 'Mine.')), file(A, row('BL-4', '\uFFFD'))), /not readable text/u);
  assert.match(why(file(A), file(A, '## Mine'), file(A, '## Theirs')), /not a backlog row.*## Mine/u);
  assert.match(why(file(A), file(`${A} One.`), file(`${roll(A, 105, 106)} and a person wrote more`)), /BL-1 was changed on both sides/u, 'more than the release note');
  assert.match(why(file(A), file(A.replace('rc.105', 'rc.110')), file(roll(A, 105, 106))), /BL-1 was changed on both sides/u, 'the branch chose another release');
  assert.match(why(file(A), file(A.replace(', rc.105', '')), file(roll(A, 105, 106))), /BL-1 was changed on both sides/u, 'the branch took the release away');
});

test('lines under the last row stay when that row stays last; a row already on develop keeps the release of develop', () => {
  const mine = A.replace('First.', 'First. Built.'); const more = '  - evidence';
  assert.equal(mergeBacklog({ base: file(A, more), branch: file(mine, more), develop: file(roll(A, 105, 106), more) }).text, file(roll(mine, 105, 106), more));
  assert.equal(settleRow(undefined, row('BL-3', 'x', 'rc.105'), row('BL-3', 'x', 'rc.106')).row, row('BL-3', 'x', 'rc.106'));
});

test('a very long conflict and a line of forty equal signs are read correctly', () => {
  const many = Array.from({ length: 130_000 }, (_, i) => row(`BL-${1000 + i}`, 'x')).join('\n');
  assert.ok(mergeBacklog({ base: file(A), branch: file(A, many), develop: file(A, B) }).text === file(A, B, many));
  const line = '='.repeat(40);
  assert.match(mergeBacklog({ base: file(A), branch: file(A, line, row('BL-3', 'Mine.')), develop: file(A, B) }).why.join(), /not a backlog row/u);
});

test('one conflict that can be settled does not hide another that cannot', () => {
  const far = Array.from({ length: 12 }, (_, i) => row(`BL-${50 + i}`, 'Quiet.'));
  const r = mergeBacklog({ base: file(A, ...far), branch: file(`${A} One.`, ...far, row('BL-3', 'Mine.')), develop: file(`${A} Two.`, ...far, B) });
  assert.equal(r.text, undefined); assert.deepEqual(r.why, ['BL-1 was changed on both sides']);
});

test('the same number taken twice in different places is refused although git sees no conflict there', () => {
  const far = Array.from({ length: 12 }, (_, i) => row(`BL-${50 + i}`, 'Quiet.'));
  const r = mergeBacklog({ base: file(A, ...far), branch: file(A, row('BL-3', 'Mine.'), ...far, row('BL-4', 'x')), develop: file(A, ...far, row('BL-3', 'Theirs.')) });
  assert.match(r.why.join('\n'), /BL-3 is defined twice/u);
});

test('a dollar sign, Windows line ends and marker-like text do not break it', () => {
  const mine = A.replace('First.', "First. $& $1 $' costs");
  assert.equal(mergeBacklog({ base: file(A), branch: file(mine).replaceAll('\n', '\r\n'), develop: file(roll(A, 105, 106)) }).text, file(roll(mine, 105, 106)));
  const odd = row('BL-3', '<<<<<<< HEAD ======= >>>>>>>');
  assert.equal(mergeBacklog({ base: file(A), branch: file(A, odd), develop: file(A, B) }).text, file(A, B, odd));
});

test('in a real merge: settles and stages the file, leaves everything alone when it refuses, and only for a merge of develop', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'merge-backlog-repo-'));
  try {
    const env = { ...process.env }; for (const k of Object.keys(env)) if (k.startsWith('GIT_')) delete env[k];
    const git = (...args) => { const r = spawnSync('git', ['-c', 'user.name=t', '-c', 'user.email=t@t', '-c', 'core.autocrlf=false', ...args], { cwd: dir, encoding: 'utf8', env, windowsHide: true }); return r; };
    const write = (text) => { fs.mkdirSync(path.join(dir, 'docs'), { recursive: true }); fs.writeFileSync(path.join(dir, FILE), text); };
    const commit = (text) => { write(text); git('add', '-A'); git('commit', '-qm', 'x'); };
    const run = () => { const said = []; const code = main({ cwd: dir, out: (s) => said.push(s), err: (s) => said.push(s) }); return { code, said: said.join('\n') }; };
    git('init', '-q', '-b', 'work'); commit(file(A));
    git('checkout', '-qb', 'dev'); commit(file(A, B)); git('update-ref', 'refs/remotes/origin/develop', 'dev');
    git('checkout', '-q', 'work'); commit(file(A, row('BL-3', 'Mine.')));
    assert.equal(run().code, 0, 'nothing to do');
    assert.notEqual(git('merge', 'origin/develop').status, 0);
    const conflict = fs.readFileSync(path.join(dir, FILE), 'utf8'); write(file(A, B, row('BL-3', 'By hand.')));
    const kept = run(); assert.equal(kept.code, 1); assert.match(kept.said, /already edited/u); assert.equal(fs.readFileSync(path.join(dir, FILE), 'utf8'), file(A, B, row('BL-3', 'By hand.')));
    write(conflict.replace(/^<{7} .*$/mu, '$& MY NOTE')); assert.match(run().said, /already edited/u, 'a note on a marker line is work too');
    git('checkout', '--merge', '--', FILE); assert.notEqual(fs.readFileSync(path.join(dir, FILE), 'utf8'), conflict, 'this way back writes other names behind the markers');
    const good = run(); assert.equal(good.code, 0, good.said); assert.match(good.said, /settled and staged/u);
    assert.equal(git('ls-files', '-u').stdout, ''); assert.equal(fs.readFileSync(path.join(dir, FILE), 'utf8'), file(A, B, row('BL-3', 'Mine.')));
    assert.equal(git('commit', '--no-edit', '-q').status, 0);

    commit(file(A, `${B} One.`, row('BL-3', 'Mine.')));
    git('checkout', '-q', 'dev'); commit(file(A, `${B} Two.`)); git('update-ref', 'refs/remotes/origin/develop', 'dev'); git('checkout', '-q', 'work');
    git('merge', 'origin/develop'); const before = fs.readFileSync(path.join(dir, FILE), 'utf8');
    const bad = run(); assert.equal(bad.code, 1); assert.match(bad.said, /BL-2 was changed on both sides/u);
    assert.equal(fs.readFileSync(path.join(dir, FILE), 'utf8'), before); assert.notEqual(git('ls-files', '-u').stdout, '');
    git('merge', '--abort');

    git('checkout', '-qb', 'other', 'dev'); commit(file(A, `${B} Three.`)); git('checkout', '-q', 'work'); git('merge', 'other');
    const wrong = run(); assert.equal(wrong.code, 1); assert.match(wrong.said, /only a merge of origin\/develop/u);
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test('the steps name a command for each kind of file, and the refused rows', () => {
  const text = nextSteps([FILE, 'internal/mcp/testdata/catalog.sha256', 'web/src/App.tsx'], { settled: 1, text: '' }).join('\n');
  assert.match(text, /merge-backlog\.mjs/u); assert.match(text, /catalog\.sha256.*go test .*-update/u); assert.match(text, /web\/src\/App\.tsx.*by hand/u);
  assert.match(nextSteps(['constructor'])[0], /^constructor: solve by hand$/u);
  assert.match(nextSteps([FILE], { why: ['BL-3 was changed on both sides'] }).join('\n'), /BL-3 was changed on both sides/u);
});
