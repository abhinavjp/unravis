const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BBUI audit of the Blackbox screens: each test pins one finding so it cannot come back.

const root = path.resolve(__dirname, '..');
const read = (relative) => fs.readFileSync(path.join(root, relative), 'utf8').replace(/\r\n/g, '\n');

const { BB_TEXT: T, gapLength } = loadTypeScript('src/lib/copy/blackboxCopy.ts');
const { zoneLabel, zoneAbbreviation } = loadTypeScript('src/lib/time.ts');

test('BBUI-2: a gap length reads as a person says it', () => {
  assert.equal(gapLength(1), '1 second');
  assert.equal(gapLength(45), '45 seconds');
  assert.equal(gapLength(120), '120 seconds');
  assert.equal(gapLength(600), '10 minutes');
  assert.equal(gapLength(3600), '1 hour');
  assert.equal(gapLength(77760), '21 hours 36 minutes');
  assert.equal(gapLength(270000), '3 days 3 hours');
  assert.equal(gapLength(86400), '1 day');
  assert.equal(gapLength(60, true), '1 minute');
});

test('BBUI-2: the Gaps row has no raw minute count and the help explains a gap', () => {
  const line = T.gapsText(38, 0, 77760);
  assert.match(line, /21 hours 36 minutes/);
  assert.doesNotMatch(line, /1296/);
  assert.match(T.gapsHelp, /no readings/);
  assert.match(T.gapsHelp, /Cannot test yet/);
  assert.match(T.gapsHelp, /needs no fix/);
  assert.match(T.unreadHelp, /Check again/);
  const facts = read('src/components/BlackboxRecorderFacts.svelte');
  assert.match(facts, /data-gaps-help>\{T\.gapsHelp\}/);
  assert.match(facts, /data-unread-help>\{T\.unreadHelp\}/);
});

test('BBUI-5: the Step 9 gap copy uses human durations, not raw minutes', () => {
  assert.equal(T.hostGapMinutes(1), '1 minute');
  assert.equal(T.hostGapMinutes(1296), '21 hours 36 minutes');
  assert.match(T.hostGapShort(1296), /^No sample was recorded for 21 hours 36 minutes, in gaps of 2 minutes or less\./);
  assert.match(T.hostGapLong(1), /^No sample was recorded for 1 minute, in gaps longer than 2 minutes\./);
  assert.equal(T.hostMinutes(1), '1 minute was read.');
  assert.equal(T.hostMinutes(90), '1 hour 30 minutes were read.');
  assert.doesNotMatch(T.hostGapShort(1296) + T.hostGapLong(1296), /1296 minutes/);
});

test('BBUI-4: the another-server note no longer points at steps next to Nothing to do', () => {
  assert.doesNotMatch(T.anotherServer, /Use the steps below/);
  assert.match(T.anotherServer, /only reads it/);
});

test('BBUI-3: one zone label, the same offset word the timestamps use', () => {
  const winter = '2026-01-15T12:00:00Z';
  const summer = '2026-07-15T12:00:00Z';
  assert.equal(zoneLabel('London time', 'Europe/London', winter), 'London time (' + zoneAbbreviation('Europe/London', winter) + ')');
  assert.equal(zoneAbbreviation('Europe/London', winter), 'GMT+0');
  assert.equal(zoneLabel('London time', 'Europe/London', summer), 'London time (GMT+1)');
  assert.equal(zoneLabel('UTC', 'UTC', winter), 'UTC');
  assert.equal(zoneLabel('anything', 'UTC', winter), 'UTC');
  assert.match(zoneLabel('Sydney time', 'Australia/Sydney', summer), /^Sydney time \(GMT\+1[01]\)$/);
});

test('BBUI-3: every picker and chart caption names the zone through timeZone.named', () => {
  for (const file of ['src/components/BlackboxHostCard.svelte', 'src/components/BlackboxCharts.svelte', 'src/components/TracingPaper.svelte']) {
    const source = read(file);
    assert.match(source, /timeZone\.named\(/, file);
    assert.doesNotMatch(source, /timeZone\.short/, file);
  }
  assert.match(read('src/lib/timeZone.svelte.ts'), /named\(at\?/);
});

test('BBUI-5: "were read" agrees with a single unit (1 hour was read)', () => {
  assert.equal(T.hostMinutes(60), '1 hour was read.');
  assert.equal(T.hostMinutes(1440), '1 day was read.');
  assert.equal(T.hostMinutes(1), '1 minute was read.');
  assert.equal(T.hostMinutes(61), '1 hour 1 minute were read.');
  assert.equal(T.hostMinutes(120), '2 hours were read.');
});

test('BBUI-2: the help names the 2-minute rule so it does not contradict a warn-only row', () => {
  assert.match(T.gapsHelp, /2 minutes or less only warns/);
  assert.match(T.gapsHelp, /longer gap, the case says "Cannot test yet"/);
  assert.doesNotMatch(T.gapsHelp, /never counts the missing minutes as zero: it says/);
});

test('BBUI-3: a picker value is read as UTC, whatever the browser zone is, and a bad value is not guessed from now', () => {
  const was = process.env.TZ;
  try {
    for (const tz of ['Pacific/Auckland', 'America/Los_Angeles', 'Europe/London']) {
      process.env.TZ = tz;
      // 00:30 UTC on 29 Mar 2026 is before London's clocks go forward (01:00 UTC); 01:30 UTC is after.
      assert.equal(zoneLabel('London time', 'Europe/London', '2026-03-29T00:30'), 'London time (GMT+0)', tz);
      assert.equal(zoneLabel('London time', 'Europe/London', '2026-03-29T01:30'), 'London time (GMT+1)', tz);
      assert.equal(zoneLabel('London time', 'Europe/London', '2026-03-29T01:30:15.250'), 'London time (GMT+1)', tz);
      assert.equal(zoneLabel('London time', 'Europe/London', '2026-03-29T00:30:00Z'), 'London time (GMT+0)', tz);
    }
  } finally {
    if (was === undefined) delete process.env.TZ; else process.env.TZ = was;
  }
  assert.equal(zoneLabel('London time', 'Europe/London', ''), 'London time');
  assert.equal(zoneLabel('London time', 'Europe/London', 'not a time'), 'London time');
  assert.equal(zoneLabel('London time', 'Europe/London', NaN), 'London time');
});
