const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// The optional "Connect Redis or MongoDB" step and the text for a server that is not this PC.
const t = loadTypeScript('src/lib/blackboxTour.ts');
const { TOUR_STEP_COPY, REMOTE_SERVER_TEXT, blackboxTourCopyEntries } = loadTypeScript('src/lib/copy/blackboxTourCopy.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const words = (s) => s.trim().split(/\s+/).length;

test('the connect step is optional, sits after the recording status and is added only when a section needs action', () => {
  const base = t.fullStepsFor(true);
  assert.equal(t.withConnectStep(base, false), base, 'nothing needs action: unchanged');
  const ids = t.withConnectStep(base, true).map((s) => s.id);
  assert.deepEqual(ids.slice(0, 5), ['blackbox-button', 'server-card', 'recording-status', 'connect-access', 'charts']);
  assert.equal(ids.length, base.length + 1);
  assert.equal(t.CONNECT_STEP.optional, true);
  assert.match(t.CONNECT_STEP.target, t.TOUR_TARGET);
  assert.ok(words(t.CONNECT_STEP.title) <= 5 && words(t.CONNECT_STEP.body) <= 25);
  const withStep = t.withConnectStep(base, true);
  assert.ok(!t.filterSteps(withStep, () => false).some((s) => s.id === 'connect-access'), 'no target on screen: left out');
});

test('the remote-server text gives one command, no secret typed on the command line and no Salt', () => {
  assert.match(REMOTE_SERVER_TEXT.command, /set-mongo-credentials$/);
  assert.match(REMOTE_SERVER_TEXT.typed, /--credential-stdin/);
  assert.match(REMOTE_SERVER_TEXT.typed, /hides it as you type/);
  assert.ok(!/Type it there/.test(REMOTE_SERVER_TEXT.typed));
  const screen = Object.entries(REMOTE_SERVER_TEXT).filter(([k]) => !k.startsWith('command')).map(([, v]) => v).join(' ');
  assert.ok(!/salt/i.test(screen));
});

test('the new strings pass the copy lint', () => {
  const entries = blackboxTourCopyEntries();
  assert.ok(entries.some((e) => e.id === 'tour.remote.lead'));
  assert.ok(!entries.some((e) => e.id.startsWith('tour.remote.command')));
  assert.ok(TOUR_STEP_COPY['connect-access']);
  assert.deepEqual(lintScreenStrings(entries, []), []);
});
