// Test for awaiting-owner-live-check allowances in tools/release/check-feature-groups.mjs. Run: node tools/release/test-check-feature-groups-owner-live.mjs
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { checkFeatureGroups, parseAllowances } from './check-feature-groups.mjs';

// Helper: a partly merged group with one shipped merged part and one open part.
const PARTLY_MERGED = [
  '- [x] **PM-1** [backend] shipped backend. Group: pm',
  '- [ ] **PM-2** [UI] open UI. Group: pm',
].join('\n') + '\n';

test('awaiting-owner-live-check allowance never expires', () => {
  const allowances = parseAllowances('pm | rc shipped backend, UI awaits live check | awaiting-owner-live-check');
  const result = checkFeatureGroups({
    backlogText: PARTLY_MERGED,
    allowances,
    today: '2030-01-01', // far in the future
  });
  assert.equal(result.ok, true, 'should not error');
  assert.equal(result.errors.length, 0, 'should have no errors');
  assert.match(result.notes[0], /partly merged on purpose, awaiting the owner's live check/, 'note should mention awaiting live check');
  assert.match(result.notes[0], /rc shipped backend, UI awaits live check/, 'note should include the reason');
});

test('non-date non-awaiting string errors', () => {
  const allowances = parseAllowances('pm | some reason | awaiting-soon');
  const result = checkFeatureGroups({
    backlogText: PARTLY_MERGED,
    allowances,
    today: '2026-12-10',
  });
  assert.equal(result.ok, false, 'should error');
  assert.match(result.errors[0], /no expiry date \(YYYY-MM-DD\)/, 'error should mention missing date');
});

test('dated allowance still expires and allows before expiry', () => {
  const allowances = parseAllowances('pm | half merged | 2026-12-09');
  // Before expiry: allowed
  let result = checkFeatureGroups({
    backlogText: PARTLY_MERGED,
    allowances,
    today: '2026-12-08',
  });
  assert.equal(result.ok, true, 'should be allowed before expiry');
  assert.match(result.notes[0], /until 2026-12-09/, 'note should mention expiry date');
  // On expiry date: still allowed (expires ON the day after)
  result = checkFeatureGroups({
    backlogText: PARTLY_MERGED,
    allowances,
    today: '2026-12-09',
  });
  assert.equal(result.ok, true, 'should be allowed on expiry date');
  // After expiry: errors
  result = checkFeatureGroups({
    backlogText: PARTLY_MERGED,
    allowances,
    today: '2026-12-10',
  });
  assert.equal(result.ok, false, 'should error after expiry');
  assert.match(result.errors[0], /expired on 2026-12-09/, 'error should mention expired date');
});

test('group with no allowance still errors', () => {
  const result = checkFeatureGroups({
    backlogText: PARTLY_MERGED,
    allowances: [],
    today: '2026-12-10',
  });
  assert.equal(result.ok, false, 'should error with no allowance');
  assert.match(result.errors[0], /"pm"/, 'error should mention the group');
  assert.match(result.errors[0], /finish the UI/, 'error should mention finishing the UI');
});
