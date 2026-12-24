const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// Shared BL-1107 fixture check: parseStep(line, key)?.action must match Go's FixActionForStep for every case.
const api = { NO_SESSION_MESSAGE: 'Open Unravis again.', forgetSession: () => {}, readSessionToken: () => 'tok' };
const C = loadTypeScript('src/lib/blackboxDoctorCollections.ts', { './copy/blackboxDoctorCopy': loadTypeScript('src/lib/copy/blackboxDoctorCopy.ts') });
const D = loadTypeScript('src/lib/blackboxDoctor.ts', { './api': api, './blackboxDoctorCollections': C });

const fixturePath = path.join(__dirname, '..', '..', 'internal', 'blackbox', 'testdata', 'fix_action_cases.json');
const cases = JSON.parse(fs.readFileSync(fixturePath, 'utf8'));

test('parseStep maps every shared fix_action_cases.json entry the same as Go', () => {
  assert.ok(Array.isArray(cases) && cases.length > 0, 'fixture must be a non-empty array');
  cases.forEach((tc, i) => {
    const got = D.parseStep(tc.step, 'k:' + i)?.action ?? '';
    assert.equal(got, tc.action, `case ${i} (${JSON.stringify(tc.step)}): got ${JSON.stringify(got)}, want ${JSON.stringify(tc.action)}`);
  });
});
