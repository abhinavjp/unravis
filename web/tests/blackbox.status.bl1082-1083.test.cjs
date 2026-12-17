const assert = require('node:assert/strict');
const fs = require('node:fs');
const moduleApi = require('node:module');
const path = require('node:path');
const test = require('node:test');
const { pathToFileURL } = require('node:url');

const webRoot = path.resolve(__dirname, '..');

async function loadTs(relativePath) {
  try {
    const { loadTypeScript } = require('./helpers/loadTs.cjs');
    return loadTypeScript(relativePath);
  } catch (err) {
    if (err.code !== 'MODULE_NOT_FOUND') throw err;
  }
  if (!loadTs.registered) {
    moduleApi.registerHooks({
      resolve(specifier, context, nextResolve) {
        if (/^\.\.?\//.test(specifier) && !/\.[a-z]+$/i.test(specifier) && context.parentURL?.startsWith('file:')) {
          const parentDir = path.dirname(new URL(context.parentURL).pathname);
          for (const ext of ['.ts', '.svelte.ts']) {
            const candidate = path.join(parentDir, specifier + ext);
            if (fs.existsSync(candidate)) {
              return { shortCircuit: true, url: pathToFileURL(candidate).href };
            }
          }
        }
        return nextResolve(specifier, context);
      }
    });
    loadTs.registered = true;
  }
  return import(pathToFileURL(path.join(webRoot, relativePath)).href);
}

const NOW = Date.parse('2026-12-06T10:04:00Z');
const GB = 1e9;
const when = (iso) => 'at ' + iso;
const item = (over = {}, facts = {}, state = {}) => ({
  id: 'a',
  name: 'web-a',
  kind: 'folder',
  location: 'D:\\UnravisBlackbox',
  thisPc: true,
  state: { state: 'running', tone: 'good', label: 'Running', detail: '', readiness: 'Ready', ...state },
  facts: { name: 'web-a', host: 'h', intervalSeconds: 15, state: 'running', files: 12, samples: 5, gaps: 0, freePercent: 63.5, keepDays: 14, minFreePercent: 10, ...facts },
  ...over
});
const pc = (extra = {}) => ({
  available: true,
  scanned: true,
  installed: true,
  running: true,
  listed: true,
  sqlInstalled: true,
  sqlRunning: true,
  settings: { name: 'web-a', targets: [], minFreePercent: 10, folder: 'D:\\UnravisBlackbox' },
  ...extra
});
const drive = (letter, free, total, over = {}) => ({
  letter,
  label: letter === 'C' ? 'Windows' : 'NonWindows',
  type: 'fixed',
  state: 'ok',
  freePercent: Math.round((free / total) * 1000) / 10,
  freeBytes: free * GB,
  totalBytes: total * GB,
  lastGoodAt: '2026-12-06T10:00:15Z',
  ...over
});
const D = (over = {}) => drive('D', 349.6, 550.5, { recording: true, ...over });
const share = (over = {}) => ({
  path: '\\\\fileserver\\backups',
  type: 'share',
  state: 'ok',
  freePercent: 43.9,
  freeBytes: 1580 * GB,
  totalBytes: 3600 * GB,
  lastGoodAt: '2026-12-06T10:00:15Z',
  ...over
});

test('BL-1082: chartsCaption matches prototype capFor across all recorder states', async () => {
  const { areaCards, chartsCaption } = await loadTs('src/lib/blackboxAreas.ts');

  // Running with intervalSeconds and without intervalSeconds (with and without lastSample).
  const runWithInterval = item({}, { lastSample: undefined, intervalSeconds: 15 });
  assert.equal(chartsCaption(runWithInterval, areaCards(runWithInterval, pc(), when, 'UTC')[0]), 'Charts appear after the first reading, within about 15 s.');

  const runWithSample = item({}, { lastSample: '2026-12-06T10:00:00Z', intervalSeconds: 15 });
  assert.equal(chartsCaption(runWithSample, areaCards(runWithSample, pc(), when, 'UTC')[0]), 'Charts appear after the first reading, within about 15 s.');

  const runNoInterval = item({}, { lastSample: undefined, intervalSeconds: undefined });
  assert.equal(chartsCaption(runNoInterval, areaCards(runNoInterval, pc(), when, 'UTC')[0]), 'Charts appear after the first reading.');

  // Stopped: service stopped, disk full, room, and generic stopped.
  const stoppedService = item({}, { lastSample: undefined }, { state: 'stopped', tone: 'bad' });
  const stoppedServicePc = pc({ running: false });
  assert.equal(
    chartsCaption(stoppedService, areaCards(stoppedService, stoppedServicePc, when, 'UTC')[0], undefined, stoppedServicePc),
    'Recording is stopped, so there are no new readings. Start recording to see charts.'
  );

  const stoppedDisk = item({}, { lastSample: undefined, freePercent: 4 }, { state: 'disk-low', tone: 'bad' });
  assert.equal(
    chartsCaption(stoppedDisk, areaCards(stoppedDisk, pc(), when, 'UTC')[0]),
    'Recording is stopped, so there are no new readings. Start recording to see charts.'
  );

  const stoppedRoom = item({}, { lastSample: undefined }, { state: 'running', tone: 'good' });
  const roomSession = { room: true };
  assert.equal(
    chartsCaption(stoppedRoom, areaCards(stoppedRoom, pc(), when, 'UTC', roomSession)[0], roomSession, pc()),
    'Recording is stopped, so there are no new readings. Start recording to see charts.'
  );

  const stoppedGeneric = item({ thisPc: false }, { lastSample: undefined }, { state: 'stopped', tone: 'bad' });
  assert.equal(
    chartsCaption(stoppedGeneric, areaCards(stoppedGeneric, pc(), when, 'UTC')[0]),
    'Recording is stopped, so there are no new readings. Start recording to see charts.'
  );

  // Paused by user.
  const pausedItem = item({}, { lastSample: undefined }, { state: 'stopped', tone: 'bad' });
  const pausedSession = { paused: true };
  assert.equal(
    chartsCaption(pausedItem, areaCards(pausedItem, pc(), when, 'UTC', pausedSession)[0], pausedSession, pc()),
    'Recording is paused, so there are no new readings. Press Start recording to see charts.'
  );

  // Not set up / unknown.
  const notSetUp = item({ facts: undefined }, undefined, { state: 'not-placed', tone: 'idle', label: 'Not set up' });
  assert.equal(
    chartsCaption(notSetUp, areaCards(notSetUp, pc({ installed: false }), when, 'UTC')[0], undefined, pc({ installed: false })),
    'Charts appear after recording is set up and takes its first reading.'
  );

  // Restarting keeps the first-reading caption even while state is stopped.
  const restarting = item({ restarting: { reason: 'start', elapsedSeconds: 3, graceSeconds: 90 } }, { lastSample: undefined, intervalSeconds: 15 }, { state: 'stopped', tone: 'bad' });
  assert.equal(
    chartsCaption(restarting, areaCards(restarting, pc(), when, 'UTC')[0]),
    'Charts appear after the first reading, within about 15 s.'
  );
});

test('BL-1082: status components wire chartsCaption and preserve restarting why precedence', () => {
  const rowSrc = fs.readFileSync(path.join(webRoot, 'src/components/BlackboxStatusRow.svelte'), 'utf8');
  const dialogSrc = fs.readFileSync(path.join(webRoot, 'src/components/BlackboxStatusDialog.svelte'), 'utf8');
  const overviewSrc = fs.readFileSync(path.join(webRoot, 'src/components/BlackboxStatusOverview.svelte'), 'utf8');

  assert.match(rowSrc, /const wait = \$derived\(chartsCaption\(item, cards\[0\]\)\);/);
  assert.match(rowSrc, /title=\{noReading \? wait : why \|\| undefined\}/);
  assert.match(rowSrc, /\{noReading \? wait : why\}/);
  assert.match(dialogSrc, /chartsCaption=\{chartsCaption\(item, cards\[0\], session, pc\)\}/);
  assert.match(overviewSrc, /title=\{chartsReady \? undefined : chartsCaption\}/);
  assert.match(overviewSrc, /id="cc-banner">\{chartsReady \? '' : chartsCaption\}/);
});

test('BL-1083: diskSummary and Disk space card never say All fine when any watched drive is low or unreadable', async () => {
  const { diskSummary } = await loadTs('src/lib/blackboxDisks.ts');
  const { areaCards } = await loadTs('src/lib/blackboxAreas.ts');

  const ctx = { floor: 10, letter: 'D', stopped: false, free: 63, now: NOW };

  // Recording ok + other drive low -> Low on space, amber, drive named.
  const lowOne = diskSummary({ mode: 'selected', rows: [D(), drive('E', 38.2, 931.5)] }, ctx);
  assert.equal(lowOne.tone, 'warn');
  assert.equal(lowOne.word, 'Low on space');
  assert.equal(lowOne.attn, true);
  assert.equal(lowOne.line, '2 drives and paths watched. D: 63% free. Drive E: is low on space.');
  assert.doesNotMatch(lowOne.say, /getting full/);
  assert.doesNotMatch(lowOne.admin, /getting full/);

  // Recording ok + two other drives low -> both named.
  const lowTwo = diskSummary({ mode: 'selected', rows: [D(), drive('E', 38.2, 931.5), drive('F', 10, 100)] }, ctx);
  assert.equal(lowTwo.tone, 'warn');
  assert.equal(lowTwo.word, 'Low on space');
  assert.equal(lowTwo.line, '3 drives and paths watched. D: 63% free. Drive E: and Drive F: are low on space.');

  // Recording ok + unreadable drive -> Could not read, amber, drive named.
  const unDrive = diskSummary({ mode: 'selected', rows: [D(), drive('E', 0, 100, { state: 'unreachable', reason: 'notReady', freePercent: undefined, freeBytes: undefined, totalBytes: undefined })] }, ctx);
  assert.equal(unDrive.tone, 'warn');
  assert.equal(unDrive.word, 'Could not read');
  assert.equal(unDrive.line, '2 drives and paths watched. D: 63% free. Could not read E:.');

  // Recording ok + unreadable share -> Could not read, amber, share named.
  const unShare = diskSummary({ mode: 'selected', rows: [D(), share({ state: 'unreachable', reason: 'notFound', freePercent: undefined, freeBytes: undefined, totalBytes: undefined })] }, ctx);
  assert.equal(unShare.tone, 'warn');
  assert.equal(unShare.word, 'Could not read');
  assert.equal(unShare.line, '2 drives and paths watched. D: 63% free. Could not read \\\\fileserver\\backups.');

  // Both low and unreadable -> low leads for word, both in line.
  const both = diskSummary({ mode: 'selected', rows: [D(), drive('E', 38.2, 931.5), share({ state: 'unreachable', reason: 'notFound', freePercent: undefined, freeBytes: undefined, totalBytes: undefined })] }, ctx);
  assert.equal(both.tone, 'warn');
  assert.equal(both.word, 'Low on space');
  assert.equal(both.line, '3 drives and paths watched. D: 63% free. Drive E: is low on space. Could not read \\\\fileserver\\backups.');

  // None low or unreadable -> All fine.
  const ok = diskSummary({ mode: 'selected', rows: [D(), drive('C', 319.2, 448.6)] }, ctx);
  assert.equal(ok.tone, 'good');
  assert.equal(ok.word, 'All fine');
  assert.equal(ok.attn, false);

  // Recording drive low/stopped -> recording drive tone and word win.
  const recWarn = diskSummary({ mode: 'selected', rows: [D({ freePercent: 15, freeBytes: 82 * GB }), drive('E', 38.2, 931.5)] }, { ...ctx, free: 15 });
  assert.equal(recWarn.tone, 'warn');
  assert.equal(recWarn.word, 'Getting full');

  const recBad = diskSummary({ mode: 'selected', rows: [D({ freePercent: 8, freeBytes: 44.5 * GB }), drive('E', 38.2, 931.5)] }, { ...ctx, stopped: true, free: 8 });
  assert.equal(recBad.tone, 'bad');
  assert.equal(recBad.word, 'Too full');

  // Card chip agrees with diskSummary, and single-drive missing freePercent still returns Not read.
  const cards = areaCards(item(), pc(), when, 'UTC', undefined, { disks: { mode: 'selected', rows: [D(), drive('E', 38.2, 931.5)] } }, NOW);
  const card = cards.find((c) => c.id === 'disk');
  assert.equal(card.tone, 'warn');
  assert.equal(card.word, 'Low on space');
  assert.equal(card.note, card.disks.line);

  const singleMissing = areaCards(item({}, { freePercent: undefined }), pc(), when, 'UTC', undefined, undefined, NOW).find((c) => c.id === 'disk');
  assert.equal(singleMissing.word, 'Not read');
});
