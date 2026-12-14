const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// WO-30: "Check now" that cannot reach the update server must not lose the update settings the page shows. Before the fix the page stored
// a bare { status: 'unreachable' } reply, the switches fell back to their defaults (on, 30 minutes, apply by itself), and the next change
// on the page sent those defaults back to the server, switching automatic updates on again for someone who had switched them off.

const page = loadTypeScript('src/lib/updatesPage.ts');
const panel = fs.readFileSync(path.join(__dirname, '..', 'src/components/UpdatesPanel.svelte'), 'utf8');

const off = { status: 'latest', current: 'v0.1.0', latest: 'v0.1.0', url: '', auto: false, intervalMinutes: 240, applyAuto: false };

test('an unreachable check keeps the settings the page already had', () => {
  const r = page.unreachableReply(off, 'v0.1.0');
  assert.equal(r.status, 'unreachable');
  assert.equal(r.current, 'v0.1.0');
  assert.equal(r.latest, '');
  assert.equal(r.auto, false);
  assert.equal(r.intervalMinutes, 240);
  assert.equal(r.applyAuto, false);
});

test('with no earlier answer nothing is invented', () => {
  const r = page.unreachableReply(null, '');
  assert.deepEqual(r, { status: 'unreachable', current: '', latest: '', url: '' });
});

test('an answer that names a setting wins; one it leaves out is kept from before', () => {
  const r = page.keepSettings({ status: 'available', current: 'v0.1.0', latest: 'v0.2.0', url: 'x', auto: true }, off);
  assert.equal(r.auto, true);
  assert.equal(r.intervalMinutes, 240);
  assert.equal(r.applyAuto, false);
  assert.equal(r.latest, 'v0.2.0');
});

test('the Updates page uses them for every outcome of Check now', () => {
  const check = panel.slice(panel.indexOf('async function check()'), panel.indexOf('async function save('));
  assert.ok(check.length > 0, 'check() found');
  assert.doesNotMatch(check, /setUpdateReply\(\{ status: 'unreachable'/, 'a bare unreachable reply drops the settings');
  assert.equal((check.match(/unreachableReply\(/g) || []).length, 2, 'both failure paths keep the settings');
  assert.match(check, /keepSettings\(answer,/);
});
