const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BL-AUD-078: the words the approved prototype web/prototype/blackbox-check.html shows and the built Blackbox drawer lacked.
// Each test names the prototype line it brings in, and checks it is wired to real data (the summary of real check states,
// the real "this PC" scan answer), not to example data.
const C = loadTypeScript('src/lib/blackboxCheck.ts');
const W = loadTypeScript('src/lib/copy/blackboxCheckCopy.ts');
const B = loadTypeScript('src/lib/copy/blackboxCopy.ts');
const root = path.join(__dirname, '..');
const read = (p) => fs.readFileSync(path.join(root, p), 'utf8');
const proto = read('prototype/blackbox-check.html');

test('BL-AUD-078 summary: all three set up and passed says the prototype sentence', () => {
  assert.ok(proto.includes("'All three work. Nothing to fix.'"), 'the prototype still has the sentence');
  assert.equal(C.summaryText(['ok', 'ok', 'ok']), 'All three work. Nothing to fix.');
  // Fewer than three set up keeps the counted sentence: "three" would be false.
  assert.equal(C.summaryText(['ok', 'ok', 'notset']), W.CHK_TEXT.summaryAll(2));
  assert.equal(C.summaryText(['ok', 'notset', 'notset']), W.CHK_TEXT.summaryAll(1));
  // One still running or not checked is not "all three work".
  assert.notEqual(C.summaryText(['ok', 'ok', 'run']), 'All three work. Nothing to fix.');
  assert.notEqual(C.summaryText(['ok', 'ok', 'idle']), 'All three work. Nothing to fix.');
});

test('BL-AUD-078 not set up: What was checked says nothing was tried', () => {
  assert.ok(proto.includes("not_set_up: ['No connection details are saved for this source.', 'Nothing was tried.']"));
  assert.deepEqual(W.CHK_DONE_BY_REASON.not_set_up, ['No connection details are saved for this source.', 'Nothing was tried.']);
  const src = read('src/components/blackboxCheck/CheckConnection.svelte');
  const notset = src.slice(src.indexOf("{:else if st === 'notset'}"), src.indexOf('{:else if entry?.stopped}'));
  assert.match(notset, /data-check-help="notset"[^>]*aria-expanded=\{help\}/, 'the not-set-up answer has its own What was checked toggle');
  assert.match(src, /chkNotSetDone/, 'and it lists the not-set-up lines');
  assert.match(notset, /data-set-it/, 'Set it up stays');
});

test('BL-AUD-078 drawer: the close button keeps the label two later prototypes show', () => {
  // blackbox-check.html says "Close Blackbox"; recorder-connect.html and scheduled-cadence.html (both approved) say
  // "Close the Blackbox panel" on the same button. One button cannot carry both, so the two-prototype label stays and the
  // difference is listed for the owner (BL-AUD-078 line in docs/BACKLOG.md).
  assert.ok(proto.includes('aria-label="Close Blackbox"'));
  for (const f of ['prototype/recorder-connect.html', 'prototype/scheduled-cadence.html']) assert.ok(read(f).includes('aria-label="Close the Blackbox panel"'), f);
  assert.equal(B.BB_TEXT.close, 'Close the Blackbox panel');
  assert.match(read('src/components/BlackboxPanel.svelte'), /closeLabel=\{T\.close\}/);
});

test('BL-AUD-078 drawer: the recorder line, and the no-recorder line from the real scan of this PC', () => {
  assert.ok(proto.includes("A recorder is the small program that watches a server's databases."));
  assert.ok(proto.includes("'No recorder is installed here. You can still check each database.'"));
  assert.equal(B.BB_TEXT.recorderIs, "A recorder is the small program that watches a server's databases.");
  assert.equal(B.BB_TEXT.noRecorderHere, 'No recorder is installed here. You can still check each database.');
  const panel = read('src/components/BlackboxPanel.svelte');
  const at = panel.indexOf('<ul class="bb-list"');
  const before = panel.slice(panel.lastIndexOf('{:else}', at), at);
  assert.match(before, /data-recorders-note>\{T\.recorderIs\}/, 'the recorder line sits over the list');
  // Only when this PC was really asked (scanned) and has no recorder: an unasked PC claims nothing.
  // And not while the scan note already says this PC has no Blackbox: one line, not two saying the same thing.
  assert.match(before, /\{#if thisPc\.scanned && !thisPc\.installed && scanNote !== T\.thisPcNote\}<p class="bb-note" data-no-recorder-here>\{T\.noRecorderHere\}/);
  assert.match(panel, /found\.scanned && !found\.installed\) scanNote = T\.thisPcNote/, 'the scan note that would repeat it');
});

test('BL-AUD-078 not set up: no false "no connection details are saved" claim on This PC or when the server answered', () => {
  // A This PC row is set up by the recorder, not by a saved connection: it must not say no connection details are saved.
  assert.deepEqual(W.chkNotSetDone('sql', { thisPcRow: true, sqlThisPc: true }), [W.CHK_NOT_SET_THIS_PC.sql, W.CHK_NOT_SET_NOTHING]);
  assert.deepEqual(W.chkNotSetDone('redis', { thisPcRow: true }), [W.CHK_NOT_SET_THIS_PC.redis, W.CHK_NOT_SET_NOTHING]);
  for (const k of ['sql', 'redis']) assert.ok(!W.chkNotSetDone(k, { thisPcRow: true }).includes('No connection details are saved for this source.'), k);
  // The server answered not_set_up with its own reason: show that reason, and do not claim nothing was tried.
  assert.deepEqual(W.chkNotSetDone('sql', { answer: 'The recorder has no SQL connection string.' }), ['The recorder has no SQL connection string.', W.CHK_NOT_SET_NO_CONNECTION]);
  // A source with no saved details and no answer keeps the prototype lines.
  assert.deepEqual(W.chkNotSetDone('mongo', {}), W.CHK_DONE_BY_REASON.not_set_up);
  assert.deepEqual(W.chkNotSetDone('mongo', { thisPcRow: true }), W.CHK_DONE_BY_REASON.not_set_up);
  const src = read('src/components/blackboxCheck/CheckConnection.svelte');
  const notset = src.slice(src.indexOf("{:else if st === 'notset'}"), src.indexOf('{:else if entry?.stopped}'));
  assert.match(notset, /\{#each notSetDone as line/, 'the not-set-up list uses the lines worked out for this row');
  assert.match(src, /answer: res && !res\.ok && res\.reasonCode === 'not_set_up'/, 'a server not_set_up answer feeds the list');
  // One What was checked block, not two: the bottom block stays hidden while the not-set-up answer shows its own.
  assert.match(src, /\{#if help && res && st !== 'notset'\}/);
  assert.match(read('src/components/blackboxCheck/ConnectionsSection.svelte'), /thisPcRow=\{!!item\.thisPc\}/);
});
