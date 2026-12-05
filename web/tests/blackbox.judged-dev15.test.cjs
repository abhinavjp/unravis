const test = require('node:test');
const assert = require('node:assert/strict');
const { loadTypeScript } = require('./helpers/loadTs.cjs');
const stub = { button: () => ({}), adminButton: {}, wholeButton: () => ({}) };
const { stillLead } = loadTypeScript('src/lib/blackboxStatusGuide.ts', { './blackboxDetail': stub, './blackboxAreas': {} });

test('FID-12 DEV-15 the same reason as before reads "Still not fixed."', () => {
  assert.equal(stillLead('login_refused', 'login_refused'), 'Still not fixed.');
});
test('FID-12 DEV-15 a different reason reads "New problem:"', () => {
  assert.equal(stillLead('permission_missing', 'login_refused'), 'New problem:');
  assert.equal(stillLead(undefined, 'timeout'), 'New problem:');
});
test('FID-12 DEV-15 no reason code, no lead', () => {
  assert.equal(stillLead('timeout', undefined), '');
});

test('FID-12 DEV-15 a failed check carries its reason code, and each guide starts from the code its card had', () => {
  const { outcomeOfAnswer } = loadTypeScript('src/lib/blackboxWhole.ts');
  const { startCode } = loadTypeScript('src/lib/blackboxStatusGuide.ts');
  assert.equal(outcomeOfAnswer({ ok: false, reasonCode: 'permission_missing', plain: 'x' }).code, 'permission_missing');
  assert.equal(outcomeOfAnswer({ ok: false, reasonCode: 'cannot_reach', plain: 'x' }).code, 'cannot_reach');
  assert.equal(startCode('perm'), 'permission_missing');
  assert.equal(startCode('stopped'), 'not_set_up');
});
