import { writeFile } from 'node:fs/promises';
import path from 'node:path';
import { readScreen, runPath, watchBuilt } from './driver.mjs';
import { structuralDiff } from './diff.mjs';
import { contextOptions, sha256, viewports } from './runtime.mjs';

const failure = (kind, built, proto = null) => ({ kind, proto, built, severity: 'FAIL' });

export async function pairHeaders(browser, PNG, widths) {
  const context = await browser.newContext();
  try {
    const page = await context.newPage();
    await page.setContent('<style>body{margin:0;background:#253348;color:white;font:600 14px system-ui;display:flex}' +
      'div{box-sizing:border-box;padding:5px 10px;width:50%}</style><div>Prototype</div><div>Built</div>');
    const headers = new Map();
    for (const width of widths) {
      await page.setViewportSize({ width: 2 * viewports[width].width, height: 30 });
      headers.set(width, PNG.sync.read(await page.screenshot()));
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
  return { pair: PNG.sync.write(pair), pixel: { different: matched, total: a.width * a.height, percent: 100 * matched / (a.width * a.height) } };
}

async function captureSide(browser, side, gate, state, viewport, builtUrl) {
  const context = await browser.newContext({
    ...contextOptions(viewports[viewport], state.fixture.theme),
    ...gate.hooks.captureContext?.(side, state.fixture)
  });
  try {
    const page = await context.newPage();
    const diagnostics = side === 'built' ? watchBuilt(page) : null;
    if (side === 'proto') await gate.hooks.preparePrototype?.(page, state.fixture);
    const result = await runPath(page, side, state.fixture, state.path, { gate, builtUrl });
    const snapshot = await readScreen(page, gate, side);
    await page.evaluate(() => document.fonts.ready);
    const image = await page.screenshot({ animations: 'disabled' });
    return { result, snapshot, image, diagnostics: structuredClone(diagnostics) };
  } finally {
    await context.close();
  }
}

export async function captureState(browser, gate, state, viewport, directory, builtUrl, images, header) {
  const sides = await Promise.allSettled(['proto', 'built'].map((side) =>
    captureSide(browser, side, gate, state, viewport, builtUrl)));
  const failureResult = sides.find(({ status }) => status === 'rejected');
  if (failureResult) throw failureResult.reason;
  const [proto, built] = sides.map(({ value }) => value);
  const diffs = structuralDiff(proto.snapshot, built.snapshot);
  if (proto.result.missing) diffs.push(failure('prototype path', null, proto.result.message + ' · ' + proto.result.reason));
  if (built.result.entryFailure) diffs.push(failure('built entry', built.result.entryFailure));
  if (built.result.missing) diffs.push(failure('built path', built.result.message + ' · ' + built.result.reason));
  if (built.result.unreproducible) diffs.push(failure('fixture', 'UNREPRODUCIBLE: ' + built.result.unreproducible));
  if (built.diagnostics.errors.length) diffs.push(failure('console and page errors', built.diagnostics.errors));
  if (built.diagnostics.requests.length) diffs.push(failure('failed requests', built.diagnostics.requests));

  const { pair, pixel } = makePair(proto.image, built.image, header, images);
  const theme = state.fixture.theme;
  const prefix = 'shots/' + state.id + '-' + theme + '-' + viewport;
  const shots = { proto: prefix + '-proto.png', built: prefix + '-built.png', pair: prefix + '-pair.png' };
  await Promise.all(Object.entries({ proto: proto.image, built: built.image, pair }).map(([side, buffer]) =>
    writeFile(path.join(directory, shots[side]), buffer)));
  const status = built.result.unreproducible ? 'UNREPRODUCIBLE' : built.result.missing ? 'MISSING' :
    diffs.some(({ severity }) => severity === 'FAIL') ? 'FAIL' : 'PASS';
  return { id: state.id, title: state.signature.title, fixture: state.fixture, path: state.path, viewport, theme, status,
    diffs, pixel, shots, diagnostics: built.diagnostics, protoHash: sha256(proto.image),
    builtHash: sha256(built.image), pairHash: sha256(pair) };
}
