const assert = require('node:assert/strict');
const test = require('node:test');
const fs = require('node:fs');
const path = require('node:path');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const { restartOf, restartReason, restartHead, restartCards, restartHeadline, restartedLine, RESTART_POLL_MS } = loadTypeScript('src/lib/blackboxRestart.ts');
const { RESTART, restartCopyEntries } = loadTypeScript('src/lib/copy/blackboxRestartCopy.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const { deck } = loadTypeScript('src/lib/copy/deck.ts');
const { recorderMode, detailButtons } = loadTypeScript('src/lib/blackboxDetail.ts');

const src = (...p) => fs.readFileSync(path.join(__dirname, '..', ...p), 'utf8');
const restarting = (over = {}, state = 'restarting') => ({
  id: 'a', name: 'web', thisPc: true, state: { state, label: 'Applying your change', tone: 'idle', detail: '' },
  restarting: { since: '2026-12-10T10:00:00Z', reason: 'apply', waitingForWindows: false, elapsedSeconds: 5, graceSeconds: 90, ...over }
});
const card = (id, over = {}) => ({ id, title: id, tone: 'good', word: 'Recording', sub: '', note: 'n', ...over });

test('no restart marker, no restart view; another server never shows one', () => {
  assert.equal(restartOf({ thisPc: true, state: { state: 'running' } }), null);
  assert.equal(restartOf({ ...restarting(), thisPc: false }), null);
  assert.equal(restartOf(undefined), null);
});

test('the text follows the timer: under 60 s, 60 to 90 s, Windows wait, red after the grace', () => {
  assert.equal(restartOf(restarting({ elapsedSeconds: 59 })).kind, 'restart');
  assert.equal(restartOf(restarting({ elapsedSeconds: 60 })).kind, 'slow');
  assert.equal(restartOf(restarting({ elapsedSeconds: 89 })).kind, 'slow');
  assert.equal(restartOf(restarting({ waitingForWindows: true, elapsedSeconds: 20 })).kind, 'windows');
  assert.equal(restartHead(restartOf(restarting({ elapsedSeconds: 5 }))).sub, RESTART.restart);
  assert.equal(restartHead(restartOf(restarting({ elapsedSeconds: 70 }))).sub, RESTART.slow);
  assert.equal(restartHead(restartOf(restarting({ waitingForWindows: true }))).sub, RESTART.windows);
  assert.equal(restartHead(restartOf(restarting({ elapsedSeconds: 12 }))).counter, 'Started 12 s ago');
  assert.equal(restartHead(restartOf(restarting({ waitingForWindows: true }))).counter, '', 'no timer while Windows is asked');
});

test('red only when the server says unreachable after the grace; the page never turns a silent recorder red by itself', () => {
  assert.equal(restartOf(restarting({ elapsedSeconds: 95 }, 'unreachable')).kind, 'late');
  assert.equal(restartOf(restarting({ elapsedSeconds: 30 }, 'unreachable')).kind, 'restart', 'unreachable inside the grace stays calm');
  assert.equal(restartOf(restarting({ elapsedSeconds: 95 }, 'stopped')).kind, 'slow', 'only the server turns a restart red');
  const late = restartHead(restartOf(restarting({ elapsedSeconds: 95 }, 'unreachable')));
  assert.equal(late.tone, 'bad');
  assert.equal(late.text, 'Recorder unreachable');
  assert.match(late.sub, /has not answered for 90 seconds/);
  assert.match(restartHead(restartOf(restarting({ elapsedSeconds: 95 }, 'unreachable')), true).sub, /^Checked again\. Still no answer\./);
  assert.equal(restartHead(restartOf(restarting())).tone, 'idle');
  assert.equal(restartHeadline(restartOf(restarting({ elapsedSeconds: 3 }))).text, 'Applying your change');
});

test('the three reasons for the buttons that are off', () => {
  assert.equal(restartReason(null), '');
  assert.equal(restartReason(restartOf(restarting())), 'Wait until the restart finishes');
  assert.equal(restartReason(restartOf(restarting({ waitingForWindows: true }))), 'Waiting for your answer in the Windows window');
  assert.equal(restartReason(restartOf(restarting({ elapsedSeconds: 95 }, 'unreachable'))), 'The recorder is not answering. Fix that first (see the red box)');
});

test('cards: Recorder is neutral, the others keep their last reading, nothing is invented', () => {
  const cards = [card('recorder'), card('sql', { tone: 'bad', word: 'No access' }), card('redis', { off: 'setup', word: 'Not set up' })];
  const out = restartCards(cards, restartOf(restarting()), '18:55');
  assert.deepEqual([out[0].tone, out[0].word, out[0].note], ['idle', 'Restarting', 'Last read 18:55.']);
  assert.equal(out[0].stale, undefined);
  assert.equal(out[1].stale, true);
  assert.equal(out[1].word, 'No access', 'the word is kept; the card puts "Last known: " in front');
  assert.equal(RESTART.lastKnown(out[1].word), 'Last known: No access');
  assert.equal(out[2].unknown, undefined, 'a not-set-up card keeps its words inside the grace');
  assert.equal(restartCards(cards, restartOf(restarting({ waitingForWindows: true })), '')[0].word, 'Waiting for you');
  assert.equal(restartCards(cards, null, '18:55'), cards);
});

test('cards after the grace: Recorder red, not-set-up cards say they cannot be checked', () => {
  const cards = [card('recorder'), card('sql'), card('redis', { off: 'setup', word: 'Not set up' }), card('mongo', { off: 'off', word: 'Off' })];
  const out = restartCards(cards, restartOf(restarting({ elapsedSeconds: 91 }, 'unreachable')), '18:55');
  assert.deepEqual([out[0].tone, out[0].word, out[0].note], ['bad', 'Unreachable', 'No answer for 90 s.']);
  assert.equal(out[1].unknown, undefined);
  for (const c of out.slice(2)) assert.deepEqual([c.unknown, c.word, c.note], [true, 'Not checked', 'Cannot check right now: the recorder is not answering.']);
});

test('after recovery one line says Restarted. Recording again.', () => {
  assert.equal(restartedLine({ thisPc: true, restartNote: 'Restarted. Recording again.' }), 'Restarted. Recording again.');
  assert.equal(restartedLine({ thisPc: true }), '');
  assert.equal(restartedLine({ thisPc: false, restartNote: 'x' }), '');
});

test('the recorder screen keeps Stop or Start in place, to be switched off', () => {
  const pc = { installed: true, scanned: true, running: false };
  assert.equal(recorderMode(restarting(), pc), 'on', 'a stopped service during a restart is not "stopped"');
  assert.equal(recorderMode(restarting({ reason: 'start' }), pc), 'stopped');
  const keys = (item) => detailButtons(card('recorder'), item, pc, 'unknown', recorderMode(item, pc), false).map((b) => b.key);
  assert.deepEqual(keys(restarting()), ['snap', 'stop']);
  assert.deepEqual(keys(restarting({ reason: 'start' })), ['snap', 'start-rec']);
});

test('a recorder that still reports a disk pause during a restart keeps the disk actions', () => {
  const pc = { installed: true, scanned: true, running: true };
  const item = restarting({ reason: 'level' }, 'disk-low');
  item.state.tone = 'bad';
  const mode = recorderMode(item, pc);
  assert.equal(mode, 'disk');
  assert.deepEqual(detailButtons(card('recorder'), item, pc, 'unknown', mode, false).map((b) => b.key), ['snap', 'start-rec']);
  assert.equal(recorderMode({ ...item, state: { ...item.state, tone: 'warn' } }, pc), 'on');
});

test('the words are the prototype words and pass the copy lint', () => {
  const proto = src('prototype', 'blackbox-status-charts-PROTOTYPE.html');
  for (const key of ['title', 'restart', 'slow', 'note', 'lateHead', 'late1', 'late2', 'cannot', 'whyWait', 'whyWindows', 'whyLate']) {
    const text = RESTART[key];
    assert.ok(proto.includes(text.replace(/"/g, '"')), key + ': ' + text);
  }
  assert.ok(proto.includes(RESTART.windows));
  assert.ok(proto.includes("'Last known: '"));
  const entries = restartCopyEntries();
  for (const e of entries) assert.equal(e.text.includes('—'), false, e.id);
  // The prototype's Windows words begin "Waiting for" (the approved wording, also the server's): that one rule is not applied to them.
  const windows = new Set(['restart.windows', 'restart.cardWindows', 'restart.whyWindows']);
  assert.deepEqual(lintScreenStrings(entries.filter((e) => !windows.has(e.id)), deck.terms), []);
  assert.equal(RESTART.restarted, 'Restarted. Recording again.');
});

test('there is no Try again: the recorder has no way to ask Windows again', () => {
  for (const f of ['src/lib/copy/blackboxRestartCopy.ts', 'src/components/BlackboxRestartStrip.svelte', 'src/components/BlackboxStatusOverview.svelte']) assert.doesNotMatch(src(f), /Try again/, f);
});

test('the panel polls every 2 s while restarting and keeps the last answer when a read fails', () => {
  assert.equal(RESTART_POLL_MS, 2000);
  const panel = src('src/components/BlackboxPanel.svelte');
  assert.match(panel, /\$effect\(\(\) => \(restarting \? visiblePoll\(readRestart, RESTART_POLL_MS\) : undefined\)\)/);
  assert.match(panel, /async function readRestart[\s\S]*?catch \{ \/\* keep the last answer \*\/ \}/);
  assert.match(panel, /const restarting = \$derived\(items\.some\(\(i\) => i\.thisPc && !!i\.restarting\)\)/);
});

test('the buttons that restart or stop the recorder are switched off with the reason', () => {
  const dialog = src('src/components/BlackboxStatusDialog.svelte');
  assert.match(dialog, /new Set\(\['start-rec', 'stop', 'stop-yes', 'save', 'ask-save'\]\)/);
  assert.match(dialog, /rst-why-f/);
  for (const f of ['BlackboxStatusKeep', 'BlackboxStatusDisks', 'BlackboxRecordPick']) assert.match(src('src/components/' + f + '.svelte'), /restartGate\.reason/, f);
  assert.match(src('src/components/BlackboxStatusRow.svelte'), /disabled=\{noReading \|\| !!why\}/);
  assert.match(src('src/components/BlackboxPanel.svelte'), /restartGate\.reason \? 'busy' : applyWait/);
  assert.match(src('src/lib/blackboxRestartGate.svelte.ts'), /export const restartGate = \$state\(\{ reason: '' \}\)/);
});

test('W4: a stop keeps Stop recorder in place and a paused session does not show while the recorder restarts', () => {
  const pc = { installed: true, scanned: true, running: true };
  assert.equal(recorderMode(restarting({ reason: 'stop' }), pc, { paused: true }), 'on');
  const keys = (item) => detailButtons(card('recorder'), item, pc, 'unknown', recorderMode(item, pc), false).map((b) => b.key);
  assert.deepEqual(keys(restarting({ reason: 'stop' })), ['snap', 'stop']);
  const { areaCards } = loadTypeScript('src/lib/blackboxAreas.ts');
  const { DETAIL } = loadTypeScript('src/lib/copy/blackboxDetailCopy.ts');
  const cards = areaCards(restarting({ reason: 'stop' }), { installed: true, scanned: true, running: true }, () => '', 'UTC', { paused: true });
  assert.notEqual(cards[0].word, DETAIL.pausedWord);
});

test('W4: the buttons whose save restarts the recorder say Save and restart; the time zone stays Save', () => {
  const { DETAIL } = loadTypeScript('src/lib/copy/blackboxDetailCopy.ts');
  assert.equal(DETAIL.saveRestart, 'Save and restart');
  assert.equal(DETAIL.save, 'Save');
  for (const f of ['BlackboxRecordPick', 'BlackboxStatusKeep', 'BlackboxStatusDisks']) assert.match(src('src/components', f + '.svelte'), /DETAIL\.saveRestart/);
  assert.match(src('src/components', 'BlackboxStatusDialog.svelte'), /\{T\.saveRestart\}/);
  const { APPROVAL } = loadTypeScript('src/lib/copy/blackboxApprovalCopy.ts');
  assert.equal(APPROVAL.backToStatus, 'Back to status');
  assert.equal(APPROVAL.doneCharts, 'Charts and slow operations appear after the first reading, within about 15 s.');
});

test('W4: the Encryption block matches the prototype CSS', () => {
  const css = src('src/components', 'BlackboxStatusEncryption.svelte');
  assert.match(css, /\.encw \{ display: block; \}/);
  assert.match(css, /\.enc-opt input \{[^}]*background: transparent/);
  assert.match(css, /\.encw \.hint \{ display: inline;/);
});
