const assert = require('node:assert/strict');
const test = require('node:test');
const { readFileSync } = require('node:fs');
const path = require('node:path');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BL-AUD-086: the doctor screen says what the approved prototype (docs/prototypes/blackbox-doctor-journey) says in two more places.
const api = { NO_SESSION_MESSAGE: 'Open Unravis again.', forgetSession: () => {}, readSessionToken: () => 'tok' };
const D = loadTypeScript('src/lib/blackboxDoctor.ts', { './api': api });
const W = loadTypeScript('src/lib/copy/blackboxDoctorCopy.ts');
const src = (f) => readFileSync(path.join(__dirname, '..', 'src', 'components', f), 'utf8');

test('the SQL port step says what it does in the prototype\'s words, not the generic setting sentence', () => {
  assert.equal(W.DOC.portDoes, 'It saves this one number in the recorder\u2019s settings. It does not touch SQL Server.');
  const port = D.parseStep('Run as administrator: unravis-blackbox config set probe.port <the port SQL Server listens on>', 'sql:port');
  assert.equal(port.kind, 'port');
  assert.equal(port.does, W.DOC.portDoes);
  // Another setting keeps the general sentence.
  const other = D.parseStep('Run as administrator: unravis-blackbox config set probe.interval 15s', 'x:0');
  assert.equal(other.does, W.STEP_WORDS.config.does);
});

test('a blocked clipboard is announced in the prototype\'s words; a copy that worked says Copied', () => {
  assert.equal(W.DOC.copyFailed, 'Could not copy. The text is selected. Copy it by hand.');
  assert.equal(W.DOC.copiedSay, 'Copied.');
  for (const f of ['BlackboxDoctorCmd.svelte', 'BlackboxDoctorGrant.svelte']) {
    const s = src(f);
    assert.match(s, /role="status"[^>]*>\{said\}</, f + ' has one status line for what the copy did');
    assert.match(s, /T\.copyFailed/, f + ' says when the copy failed');
    assert.match(s, /T\.copiedSay/, f + ' says when the copy worked');
  }
  // The visible line under a command is no longer a second status region (it would be read out twice).
  assert.doesNotMatch(src('BlackboxDoctorCmd.svelte'), /role="status">\{T\.copyByHand\}/);
});

test('the grant note is selected for copying by hand when the clipboard is blocked', () => {
  const s = src('BlackboxDoctorGrant.svelte');
  assert.match(s, /bind:this=\{noteBox\}/);
  assert.match(s, /noteBox\?\.select\(\)/);
});
