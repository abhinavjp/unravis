// node --test tools/ci/test-develop-health.mjs
import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import { judge, redStreak, waiver } from './develop-health.mjs';

const now = Date.parse('2026-12-20T20:00:00Z');
const run = (conclusion, hoursAgo, status = 'completed') => ({ status, conclusion, created_at: new Date(now - hoursAgo * 3600000).toISOString(), html_url: `https://x/${hoursAgo}`, head_sha: 'abcdef1234567' });
const read = (f) => fs.readFileSync(new URL(`../../${f}`, import.meta.url), 'utf8').replace(/\r/g, '');

test('the 20 Dec case blocks: many red runs over hours', () => {
  const v = judge({ runs: [run('failure', 1), run('failure', 4), run('failure', 9), run('success', 10)], body: '## What', now });
  assert.equal(v.ok, false);
  assert.match(v.text, /3 full run\(s\) in a row failed, for 9\.0 h/);
});

test('a short break, or two old failures, only warns', () => {
  assert.equal(judge({ runs: [run('failure', 0.1), run('failure', 0.5), run('failure', 1.5), run('success', 3)], now }).ok, true);
  assert.equal(judge({ runs: [run('failure', 1), run('failure', 9), run('success', 10)], now }).ok, true);
});

test('green again means no block, whatever came before', () => {
  assert.equal(judge({ runs: [run('success', 0.2), run('failure', 1), run('failure', 5), run('failure', 9)], now }).warn, undefined);
});

test('cancelled and unfinished runs neither break nor extend the streak; a workflow GitHub rejects counts as red', () => {
  const runs = [run(null, 0, 'in_progress'), run('cancelled', 1), run('failure', 2), run('cancelled', 3), run('startup_failure', 4), run('failure', 5), run('success', 6)];
  assert.equal(redStreak(runs).length, 3);
  assert.equal(judge({ runs, now }).ok, false);
});

test('the repair goes in with a reason, and only with a real one', () => {
  const runs = [run('failure', 1), run('failure', 4), run('failure', 9)];
  assert.equal(judge({ runs, now, body: 'Develop-red: repairs the release self-test fixture' }).ok, true);
  assert.equal(judge({ runs, now, body: 'Develop-red: yes' }).ok, false);
  assert.equal(waiver('<!-- Develop-red: a line inside a comment -->'), '');
});

test('the gate runs it with the right to read runs, and the release self-test before the merge', () => {
  const yml = read('.github/workflows/fast-gate.yml');
  const tools = yml.slice(yml.indexOf('\n  ci-tools:'), yml.indexOf('\n  web', yml.indexOf('\n  ci-tools:')));
  assert.match(tools, /actions: read/);
  assert.match(tools, /node tools\/ci\/develop-health\.mjs --pr-body-file/);
  const release = yml.slice(yml.indexOf('\n  release-scripts:'));
  assert.match(release, /tools\/release\/Test-Release\.ps1/);
  // The 20 Dec break came from tools/requirements/lib/sources.mjs, which the self-test copies.
  const pattern = new RegExp(/grep -E '([^']+)'/.exec(release)[1]);
  for (const f of ['tools/requirements/lib/sources.mjs', 'tools/release/backlog-parser.mjs', 'tools/completeness/check.mjs', '.github/release-notes-template.md']) assert.match(f, pattern);
  assert.doesNotMatch('web/src/app.ts', pattern);
});
