import { writeFile } from 'node:fs/promises';
import path from 'node:path';
import { isMainThread, parentPort, Worker, workerData } from 'node:worker_threads';
import { readScreen, runPath, takeScreenshot, watchBuilt, withPageRetry } from './driver.mjs';
import { structuralDiff, structuralSignature } from './diff.mjs';
import { coverDeviations } from './deviations.mjs';
import { consistencyDiffs } from './consistency.mjs';
import { pictureDifference, pictureFailure, pictureLimit } from './region.mjs';
import { loadProto, saveProto } from './cache.mjs';
import { chromium, contextOptions, digest, forEachConcurrent, imageDependencies, parallelism, prototypePageLimit, sha256, viewports } from './runtime.mjs';

const failure = (kind, built, proto = null) => ({ kind, proto, built, severity: 'FAIL' });

// The picture check judges only a clean pair: a missing step, a failed entry, a documented limit or an approved deviation already explains any difference.
export function shouldComparePictures({ protoResult, builtResult, limit, deviations, protoSnapshot, builtSnapshot }) {
  return Boolean(protoSnapshot && builtSnapshot) && !protoResult.missing && !builtResult.missing && !builtResult.entryFailure &&
    !builtResult.unreproducible && !limit && deviations.length === 0;
}

// A deviation that covers one whole named area (`everything`) and lists 'picture' covers that area's picture too. The structural snapshot can show
// no difference there (a window stacked over the screen), so without this the picture check would still compare what the deviation says differs.
export const wholeAreaPictures = (gate, state) => (gate.deviations ?? []).filter((deviation) => !deviation.limit && deviation.kinds?.includes('picture') &&
  (!deviation.scope || deviation.scope(state)) && deviation.everything?.(state)).map(({ id }) => id);

// A missing snapshot must never pass silently: each side's snapshot is excused only by its own explanation (the prototype by a missing step; the built page by a limit, a missing step, a failed entry or an unreproducible fixture).
export function missingSnapshotFailure({ protoResult, builtResult, limit, protoSnapshot, builtSnapshot }) {
  const protoGone = !protoSnapshot && !protoResult.missing;
  const builtGone = !builtSnapshot && !(limit || builtResult.missing || builtResult.entryFailure || builtResult.unreproducible);
  if (!protoGone && !builtGone) return null;
  return 'no page snapshot was taken for the ' + (protoGone && builtGone ? 'prototype and built' : protoGone ? 'prototype' : 'built') + ' page';
}

export async function captureStateNamed(capture, state, theme, viewport) {
  try {
    return await capture();
  } catch (error) {
    throw new Error(`state ${state.id} ${theme} ${viewport} (screen ${state.signature?.screenId}): ${error?.message ?? error}`, { cause: error });
  }
}

export async function pairHeaders(browser, PNG, widths) {
  const context = await browser.newContext();
  try {
    const page = await context.newPage();
    await page.setContent('<style>body{margin:0;background:#253348;color:white;font:600 14px system-ui;display:flex}' +
      'div{box-sizing:border-box;padding:5px 10px;width:50%}</style><div>Prototype</div><div>Built</div>');
    const headers = new Map();
    for (const width of widths) {
      await page.setViewportSize({ width: 2 * viewports[width].width, height: 30 });
      headers.set(width, PNG.sync.read(await takeScreenshot(page)));
    }
    return headers;
  } finally {
    await context.close();
  }
}

function makePair(proto, built, header, { PNG, countPixels }) {
  const a = PNG.sync.read(proto);
  const b = PNG.sync.read(built);
  if (a.width !== b.width || a.height !== b.height) throw new Error('Screenshots have different viewport sizes');
  const matched = countPixels(proto, built, a, b);
  const pair = new PNG({ width: a.width + b.width, height: a.height + header.height });
  PNG.bitblt(header, pair, 0, 0, header.width, header.height, 0, 0);
  PNG.bitblt(a, pair, 0, 0, a.width, a.height, 0, header.height);
  PNG.bitblt(b, pair, 0, 0, b.width, b.height, a.width, header.height);
  return { pair: PNG.sync.write(pair, { deflateLevel: 1, filterType: 1 }), pixel: { different: matched, total: a.width * a.height, percent: 100 * matched / (a.width * a.height) } };
}

export function capturePage(browser, gate, side) {
  let context;
  let page;
  let settings;
  let uses = 0;
  const close = () => context?.close().catch(() => {});
  const open = async (fixture, viewport) => {
    await close();
    page = undefined;
    context = await browser.newContext({
      ...contextOptions(viewports[viewport], fixture.theme),
      ...gate.hooks.captureContext?.(side, fixture)
    });
    const active = await context.newPage();
    if (side === 'proto') await gate.hooks.preparePrototype?.(active, fixture);
    settings = digest([fixture, viewport]);
    uses = 0;
    page = active;
    return page;
  };
  const current = (fixture, viewport) =>
    page && settings === digest([fixture, viewport]) && uses++ < prototypePageLimit ? page : open(fixture, viewport);
  return { current, open, close };
}

async function captureSide(browser, side, gate, state, viewport, builtUrl, shared) {
  const session = shared ?? capturePage(browser, gate, side);
  const open = () => session.open(state.fixture, viewport);
  try {
    return await withPageRetry(() => session.current(state.fixture, viewport), open, async (active) => {
      const diagnostics = side === 'built' ? watchBuilt(active) : null;
      const result = await runPath(active, side, state.fixture, state.path, { gate, builtUrl });
      await active.evaluate(() => document.fonts.ready);
      await active.mouse.move(0, 0); // no hover state in either screenshot
      const snapshot = await readScreen(active, gate, side);
      const image = await takeScreenshot(active, { animations: 'disabled' });
      return { result, snapshot, image, diagnostics: structuredClone(diagnostics) };
    });
  } finally {
    if (!shared) await session.close();
  }
}

async function captureBuilt(browser, gate, state, viewport, builtUrl, cache) {
  if (!cache) return captureSide(browser, 'built', gate, state, viewport, builtUrl);
  for (let length = 1; length <= state.path.length; length++) {
    const key = digest([state.fixture, viewport, state.path.slice(0, length)]);
    if (cache.has(key)) return cache.get(key);
  }
  const built = await captureSide(browser, 'built', gate, state, viewport, builtUrl);
  // A failed prefix always ends at this same screenshot for these deterministic fixture stubs.
  if (built.value?.result.missing) {
    const key = digest([state.fixture, viewport, state.path.slice(0, built.value.result.missing)]);
    cache.set(key, { ...built, replayFrom: state.id });
  }
  return built;
}

export async function captureState(browser, gate, state, { theme, viewport }, directory, builtUrl, images, header,
  { missingBuilt, pairs, prototypePage, protoCache } = {}) {
  const clock = performance.now();
  const themed = { ...state, fixture: { ...state.fixture, theme } };
  // Each capture lane drives one page at a time. A cached built prefix then
  // leaves the whole lane available for the next prototype replay.
  // A cached prototype side is a pure function of the prototype bytes and the prototype-side code (see cache.mjs), so a hit replays no page at all.
  let prototype = protoCache ? await loadProto(protoCache, state, { theme, viewport }).then((value) => value && { value }) : null;
  const cache = !protoCache ? 'off' : prototype ? 'hit' : 'miss';
  prototype ??= await captureSide(browser, 'proto', gate, themed, viewport, builtUrl, prototypePage);
  // Only a clean capture is worth keeping: a tooling error or missing step may be the test PC, not the prototype.
  if (cache === 'miss' && !prototype.toolingError && !prototype.value.result.missing) {
    prototype = { value: await saveProto(protoCache, state, { theme, viewport }, prototype.value) };
  }
  const protoMs = performance.now() - clock;
  let implementation = await captureBuilt(browser, gate, themed, viewport, builtUrl, missingBuilt);
  // Windows can run out of socket buffers while many pages load at once (net::ERR_NO_BUFFER_SPACE): that is the test PC, not the app, so such a capture is taken again.
  for (let again = 0; again < 2 && implementation.value?.diagnostics?.requests?.some((request) => /ERR_NO_BUFFER_SPACE|ERR_INSUFFICIENT_RESOURCES|ERR_ADDRESS_IN_USE|ERR_CONNECTION_FAILED/.test(request.error ?? '')); again += 1)
    implementation = await captureBuilt(browser, gate, themed, viewport, builtUrl, missingBuilt);
  const builtMs = performance.now() - clock - protoMs;
  // Lane time in milliseconds; captureBatch sums it into the report and strips it from the state.
  const timing = () => ({ protoMs, builtMs, diffMs: performance.now() - clock - protoMs - builtMs, cache });
  const common = { id: state.id, title: state.signature.title, screenId: state.signature.screenId, kind: state.kind,
    fixture: state.fixture, path: state.path, viewport, theme };
  const diffs = [];
  if (prototype.toolingError) diffs.push(failure('prototype tooling error', null, prototype.toolingError));
  if (implementation.toolingError) diffs.push(failure('built tooling error', implementation.toolingError));
  if (diffs.length) return { ...common, status: 'TOOLING-ERROR', diffs, shots: {}, timing: timing() };
  const proto = prototype.value;
  const built = implementation.value;
  diffs.push(...structuralDiff(proto.snapshot, built.snapshot));
  // The build must not contradict itself, whatever the prototype says (D-2026-12-05-1).
  diffs.push(...consistencyDiffs(built.snapshot?.rawLines));
  const deviations = coverDeviations(gate, common, diffs);
  for (const id of [...(built.result.aliases ?? []), ...wholeAreaPictures(gate, common)]) if (!deviations.includes(id)) deviations.push(id);
  const limit = built.result.unreproducible && (gate.deviations ?? []).find(({ id, limit: isLimit }) => isLimit && id === built.result.unreproducible);
  if (limit) {
    // The built screen could not be driven to the same place, so its differences say nothing: they stay listed as information.
    // A screen that contradicts itself is wrong wherever it was reached, so consistency failures are never downgraded.
    for (const diff of diffs) if (diff.severity === 'FAIL' && diff.kind !== 'consistency') diff.severity = 'INFO';
    if (!deviations.includes(limit.id)) deviations.push(limit.id);
    diffs.push({ kind: 'not exercised', proto: null, built: null, detail: limit.note, severity: 'DEVIATION', deviation: limit.id });
  }
  if (deviations.length) common.deviations = deviations;
  if (proto.result.missing) diffs.push(failure('prototype path', null, proto.result.message + ' · ' + proto.result.reason));
  if (built.result.entryFailure) diffs.push(failure('built entry', built.result.entryFailure));
  if (built.result.missing && !limit) diffs.push(failure('built path', built.result.message + ' · ' + built.result.reason));
  if (built.result.unreproducible && !limit) diffs.push(failure('fixture', 'UNREPRODUCIBLE: ' + built.result.unreproducible));
  if (built.diagnostics.errors.length) diffs.push(failure('console and page errors', built.diagnostics.errors));
  if (built.diagnostics.requests.length) diffs.push(failure('failed requests', built.diagnostics.requests));
  const noSnapshot = missingSnapshotFailure({ protoResult: proto.result, builtResult: built.result, limit, protoSnapshot: proto.snapshot, builtSnapshot: built.snapshot });
  if (noSnapshot) diffs.push(failure('page snapshot', noSnapshot));

  const judge = shouldComparePictures({ protoResult: proto.result, builtResult: built.result, limit, deviations,
    protoSnapshot: proto.snapshot, builtSnapshot: built.snapshot });
  let picture = { checked: false, reason: built.result.entryFailure ? 'built entry failed' : deviations.length ? 'deviation' : 'not compared' };
  if (judge) {
    const { PNG } = images;
    const base = gate.pictureLimit ?? pictureLimit;
    const limits = gate.pictureLimitFor ? gate.pictureLimitFor(state.signature.screenId, base) : base;
    picture = pictureDifference({ PNG, protoImage: PNG.sync.read(proto.image), builtImage: PNG.sync.read(built.image),
      protoRegions: proto.snapshot.regions, builtRegions: built.snapshot.regions,
      protoText: proto.snapshot.textBoxes ?? [], builtText: built.snapshot.textBoxes ?? [],
      protoCovers: proto.snapshot.covers ?? [], builtCovers: built.snapshot.covers ?? [], limit: limits });
    const failed = pictureFailure(picture, limits);
    if (failed) diffs.push(failed);
  }

  const protoHash = sha256(proto.image);
  const builtHash = sha256(built.image);
  const imageKey = protoHash + builtHash;
  let comparison = pairs?.get(imageKey);
  if (!comparison) {
    comparison = makePair(proto.image, built.image, header, images);
    comparison.pairHash = sha256(comparison.pair);
    if (pairs?.size >= 64) pairs.delete(pairs.keys().next().value);
    pairs?.set(imageKey, comparison);
  }
  const { pair, pixel, pairHash } = comparison;
  const prefix = 'shots/' + state.id + '-' + theme + '-' + viewport;
  const shots = { proto: prefix + '-proto.png', built: prefix + '-built.png', pair: prefix + '-pair.png' };
  await Promise.all(Object.entries({ proto: proto.image, built: built.image, pair }).map(([side, buffer]) =>
    writeFile(path.join(directory, shots[side]), buffer)));
  const status = proto.result.missing || built.result.missing && !limit ? 'MISSING' : built.result.unreproducible && !limit ? 'UNREPRODUCIBLE' :
    diffs.some(({ severity }) => severity === 'FAIL') ? 'FAIL' : 'PASS';
  return { ...common, status, structure: { proto: structuralSignature(proto.snapshot), built: structuralSignature(built.snapshot) },
    diffs, pixel, picture, shots, diagnostics: built.diagnostics, builtReplayFrom: implementation.replayFrom, protoHash, builtHash, pairHash, timing: timing() };
}

export const brokenLimit = 20;

// A capture that never returns used to freeze the whole run (27 Dec 2026: 110 idle minutes). Each attempt has a time limit, and a
// worker that reports nothing for longer than two attempts is ended, so the run fails loudly and resumes from its journal.
export const captureLimitMs = 5 * 60_000;
export const resetLimitMs = 60_000;
export const closeGraceMs = 60_000;
// Longer than the slowest state that is still being handled: two attempts and their resets, plus a margin.
export const stallLimitMs = 2 * (captureLimitMs + resetLimitMs) + captureLimitMs;

export function withDeadline(promise, limitMs, what) {
  let timer;
  const late = new Promise((_, reject) => {
    timer = setTimeout(() => reject(new Error(what + ' did not finish within ' + Math.round(limitMs / 1000) + ' s')), limitMs);
  });
  return Promise.race([promise, late]).finally(() => clearTimeout(timer));
}

// Rejects when `worker` sends no message for `limitMs`, or exits with results missing. A worker that delivered every result gets
// `graceMs` to close its browser, and one that hangs there still counts as done.
export function watchWorker(worker, expected, onMessage, limitMs = stallLimitMs, graceMs = closeGraceMs) {
  return new Promise((resolve, reject) => {
    let received = 0;
    let timer;
    let settled = false;
    const listen = (message) => { received += 1; onMessage(message); arm(); };
    const done = (error) => {
      if (settled) return;
      settled = true;
      clearTimeout(timer);
      worker.off('message', listen);
      error ? reject(error) : resolve();
    };
    const missing = (what) => new Error(what + ' with ' + (expected - received) + ' captures left; run the gate again to resume from the journal');
    const arm = () => {
      clearTimeout(timer);
      const all = received >= expected;
      timer = setTimeout(() => done(all ? undefined : missing('Capture worker reported nothing for ' + Math.round(limitMs / 1000) + ' s')),
        all ? graceMs : limitMs);
    };
    arm();
    worker.on('message', listen);
    worker.once('error', done);
    worker.once('exit', (code) => done(received < expected ? missing('Capture worker exited ' + code) :
      code === 0 ? undefined : new Error('Capture worker exited ' + code)));
  });
}

// One state that cannot be captured must not throw away the thousands around it: it gets one more try on a fresh page and is then recorded as a
// TOOLING-ERROR, which blocks readiness like any other. Many such states in a row mean the PC is broken, and then the run does stop.
export async function captureIsolated(capture, state, theme, viewport, { streak, reset, alive = () => true, limitMs = captureLimitMs, closeLimitMs = resetLimitMs }) {
  for (let attempt = 1; ; attempt++) {
    try {
      const result = await withDeadline(captureStateNamed(capture, state, theme, viewport), limitMs,
        `state ${state.id} ${theme} ${viewport}: capture`);
      streak.count = 0;
      return result;
    } catch (error) {
      if (!alive()) throw error; // The browser itself is gone: nothing after this could be captured either.
      // A page that will not close may still be in use by the abandoned capture, so there is no second try on it.
      const closed = await withDeadline((async () => reset())(), closeLimitMs, 'closing the page').then(() => true, () => false);
      if (attempt < 2 && closed) continue;
      if (++streak.count >= brokenLimit) throw error;
      return { id: state.id, title: state.signature?.title, screenId: state.signature?.screenId, kind: state.kind, fixture: state.fixture,
        path: state.path, viewport, theme, status: 'TOOLING-ERROR', diffs: [failure('capture tooling error', error.message)], shots: {} };
    }
  }
}

async function captureJobs(browser, gate, jobs, { lanes, directory, builtUrl, protoCache }, accept) {
  const images = await imageDependencies();
  const headers = await pairHeaders(browser, images.PNG, [...new Set(jobs.map(({ viewport }) => viewport))]);
  const missingBuilt = gate.hooks.cacheMissingBuilt ? new Map() : undefined;
  const pairs = new Map();
  const prototypePages = gate.hooks.reusePrototypePage ?
    Array.from({ length: lanes }, () => capturePage(browser, gate, 'proto')) : [];
  const streak = { count: 0 };
  try {
    await forEachConcurrent(jobs, lanes, async ({ index, state, theme, viewport }, _, lane) => {
      const result = await captureIsolated(() => captureState(browser, gate, state, { theme, viewport }, directory, builtUrl, images,
        headers.get(viewport), { missingBuilt, pairs, prototypePage: prototypePages[lane], protoCache }), state, theme, viewport,
        { streak, reset: () => prototypePages[lane]?.close(), alive: () => browser.isConnected() });
      accept(index, result);
    });
  } finally {
    await Promise.allSettled(prototypePages.map((session) => session.close()));
  }
}

export async function captureBatch(browser, gate, jobs, { moduleUrl, directory, builtUrl, protoCache, stats, progress = () => {}, onResult = () => {} }) {
  if (!jobs.length) return [];
  const indexed = jobs.map((job, index) => ({ ...job, index }));
  const groups = Map.groupBy(indexed, ({ state, theme, viewport }) => digest([state.fixture, theme, viewport]));
  const lanes = parallelism;
  const count = moduleUrl ? Math.min(4, lanes, groups.size) : 1;
  const results = [];
  let completed = 0;
  const accept = (index, { timing, ...result }) => {
    if (stats && timing) {
      stats.protoMs += timing.protoMs;
      stats.builtMs += timing.builtMs;
      stats.diffMs += timing.diffMs;
      stats.cache[timing.cache]++;
    }
    results[index] = result;
    onResult(result, jobs[index]);
    if (++completed % 250 === 0) progress(completed, jobs.length);
  };
  if (count === 1) {
    await captureJobs(browser, gate, indexed, { directory, builtUrl, lanes, protoCache }, accept);
    return results;
  }
  // Keep a fixture and capture dimension together so a worker can reuse its
  // prototype pages and the built evidence for any missing path prefixes.
  const assignments = Array.from({ length: count }, () => []);
  for (const group of [...groups.values()].sort((a, b) => b.length - a.length)) {
    const lightest = assignments.reduce((a, b) => a.length <= b.length ? a : b);
    lightest.push(...group);
  }
  const active = [];
  try {
    await Promise.all(assignments.map((batch, index) => {
      const workerLanes = Math.floor(lanes / count) + Number(index < lanes % count);
      const worker = new Worker(new URL(import.meta.url), {
        workerData: { captureAssignment: batch, moduleUrl, directory, builtUrl, protoCache, lanes: workerLanes }
      });
      active.push(worker);
      return watchWorker(worker, batch.length, ({ index, result }) => accept(index, result));
    }));
  } finally {
    await Promise.allSettled(active.map((worker) => worker.terminate()));
  }
  return results;
}

if (!isMainThread && workerData?.captureAssignment) {
  const { captureAssignment, moduleUrl, ...options } = workerData;
  const gate = await import(moduleUrl);
  const browser = await chromium();
  try {
    await captureJobs(browser, gate, captureAssignment, options, (index, result) => parentPort.postMessage({ index, result }));
  } finally {
    await browser.close();
  }
}
