// lib/reach-checks.js on fixture HTML (REACH-6). No browser: tests/fake-dom.mjs reads the fixtures, the checks themselves are pure functions.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { createRequire } from 'node:module';
import { parseHtml } from './fake-dom.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const reach = createRequire(import.meta.url)('../lib/reach-checks.js');
const fixture = (name) => readFileSync(join(here, '..', 'fixtures', name), 'utf8').replace(/\r\n/g, '\n');
const audit = (name) => {
  const { doc, elements, byId } = parseHtml(fixture(name));
  const findings = reach.pageFindings(elements, doc);
  return { findings, byId, has: (check, id) => findings.some((f) => f.check === check && (!id || f.el === byId(id))) };
};

test('contradictory status: the pair table finds opposite words in one item', () => {
  assert.deepEqual(reach.contradictions('Redis: Imported. Not imported (file unreadable).'), ['imported']);
  assert.deepEqual(reach.contradictions('Mongo Connected. Cannot connect to the host.'), ['connected']);
  assert.deepEqual(reach.contradictions('Recorder running, but stopped at 10:00'), ['running']);
  assert.deepEqual(reach.contradictions('Up to date. Update available: 0.9.1'), ['up to date']);
});

test('contradictory status: one word on its own, or a summary of parts, is not a contradiction', () => {
  assert.deepEqual(reach.contradictions('Imported'), []);
  assert.deepEqual(reach.contradictions('Not imported, fix the file'), []);
  assert.deepEqual(reach.contradictions('Imported 5 files, 2 failed.'), []);
  assert.deepEqual(reach.contradictions('Unlocked'), []);
  assert.deepEqual(reach.contradictions('Disconnected'), []);
  assert.deepEqual(reach.contradictions('The disabled box is not enabled yet'), ['enabled']);
});

test('every pair in the table has words on both sides and a name', () => {
  for (const [name, pos, neg] of reach.PAIRS) {
    assert.ok(name && pos.length && neg.length, name);
    for (const n of neg) assert.ok(!pos.includes(n), `${name}: "${n}" is on both sides`);
  }
});

test('time zones: two families on one screen are found, one family is not', () => {
  assert.deepEqual(reach.timeZoneFamilies('Times in UTC. Started 14:02 your local time.'), ['local', 'utc']);
  assert.deepEqual(reach.timeZoneFamilies('10:00 UTC and 14:00 GST'), ['named', 'utc']);
  assert.deepEqual(reach.timeZoneFamilies('10:00 UTC, 14:00 UTC+4'), ['named', 'utc']);
  assert.deepEqual(reach.timeZoneFamilies('Shown in Europe/London time'), ['named']);
  assert.deepEqual(reach.timeZoneFamilies('2026-10-17T14:02:00Z and 14:05 UTC'), ['utc']);
  assert.deepEqual(reach.timeZoneFamilies('Local time only'), ['local']);
  assert.deepEqual(reach.timeZoneFamilies('No times here, just 12 sources and a status'), []);
});

test('long durations: more than 120 minutes written in minutes is found, hours and short times are not', () => {
  assert.deepEqual(reach.longMinutes('waited 184 minutes').map((x) => x.value), [184]);
  assert.deepEqual(reach.longMinutes('1,500 mins in total').map((x) => x.value), [1500]);
  assert.deepEqual(reach.longMinutes('waited 120 minutes and 90 min'), []);
  assert.deepEqual(reach.longMinutes('2 h 4 min'), []);
  assert.deepEqual(reach.longMinutes('limit 300 minutes', 400), []);
});

test('count labels: a bare number is unexplained until something says what it counts', () => {
  assert.equal(reach.unexplainedCount({ text: '7' }), true);
  assert.equal(reach.unexplainedCount({ text: '(12)' }), true);
  assert.equal(reach.unexplainedCount({ text: '3 items' }), true);
  assert.equal(reach.unexplainedCount({ text: '+4 more' }), true);
  assert.equal(reach.unexplainedCount({ text: '12 sources' }), false);
  assert.equal(reach.unexplainedCount({ text: '7', title: 'Sources that were read' }), false);
  assert.equal(reach.unexplainedCount({ text: '7', aria: 'Errors in this case' }), false);
  assert.equal(reach.unexplainedCount({ text: '7', described: 'what this counts' }), false);
  assert.equal(reach.unexplainedCount({ text: '7', context: 'Cases' }), false);
  assert.equal(reach.unexplainedCount({ text: 'Open' }), false);
  assert.equal(reach.unexplainedCount({ text: '2026-10-17 14:02:00 and more' }), false);
});

test('mixed-time-zones: the words of a zone chooser (select) are not read, a real mix beside it still is', () => {
  const chooser = '<select aria-label="Show and type times in"><option>London</option><option>Dublin</option><option>UTC</option><option>India</option></select>';
  const run = (html) => { const { doc, elements } = parseHtml('<html><body>' + html + '</body></html>'); return reach.pageFindings(elements, doc).map((f) => f.check); };
  assert.ok(!run('<p>Times in Europe/London</p>' + chooser).includes('mixed-time-zones'), 'the chooser lists UTC and a named zone: not a mix');
  assert.ok(run('<p>Showing 09:45 to 10:00 GMT+1, started 14:02 UTC</p>' + chooser).includes('mixed-time-zones'), 'a named zone and UTC in the text still count');
});

test('reach-bad.html: every planted fault is found, on the right element', () => {
  const r = audit('reach-bad.html');
  assert.ok(r.has('contradictory-status', 'redis-row'), 'Imported and Not imported');
  assert.ok(r.has('contradictory-status', 'mongo-row'), 'Connected and Cannot connect');
  assert.ok(r.has('mixed-time-zones'), 'UTC and local time');
  assert.ok(r.has('unexplained-number', 'long'), '184 minutes');
  assert.ok(r.has('unexplained-number', 'bare-count'), 'bare count');
  assert.ok(r.has('unexplained-number', 'vague-chip'), '3 items');
  assert.ok(r.findings.every((f) => f.severity === 'warn'), 'conservative: warnings only');
});

test('reach-bad.html: the honest rows are left alone', () => {
  const r = audit('reach-bad.html');
  assert.ok(!r.has('contradictory-status', 'sql-row'), 'Not imported alone');
  assert.ok(!r.has('contradictory-status', 'iis-row'), 'Imported 5 files, 2 failed');
  assert.ok(!r.has('contradictory-status', 'sources'), 'the list is not reported again for its rows');
});

test('reach-good.html: nothing to complain about', () => {
  const r = audit('reach-good.html');
  assert.deepEqual(r.findings.map((f) => f.check + ' ' + f.message), []);
});

test('the findings carry the fields page-checks.js needs', () => {
  const r = audit('reach-bad.html');
  for (const f of r.findings) {
    assert.ok(f.check && f.severity && f.message && f.el, JSON.stringify(f.check));
  }
});

test('page-checks.js calls the reach checks and the report knows their names', async () => {
  const pc = readFileSync(join(here, '..', 'lib', 'page-checks.js'), 'utf8');
  assert.match(pc, /__uiauditReach\.pageFindings\(/);
  const spec = readFileSync(join(here, '..', 'specs', 'audit.spec.ts'), 'utf8');
  assert.match(spec, /page\.evaluate\(reachChecks\)/, 'audit.spec.ts must inject reach-checks.js before page-checks.js');
  assert.ok(spec.indexOf('page.evaluate(reachChecks)') < spec.indexOf('page.evaluate(pageChecks)'));
  const { CHECK_HELP } = await import('../lib/report.mjs');
  for (const c of ['contradictory-status', 'mixed-time-zones', 'unexplained-number']) assert.ok(CHECK_HELP[c], c);
});
