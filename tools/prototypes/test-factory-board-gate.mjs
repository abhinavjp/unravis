import assert from 'node:assert/strict';
import { mkdtemp, mkdir, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { createBoardServer } from '../factory/board/server.mjs';
import { validateSnapshot } from '../factory/board/collect.mjs';
import * as gate from './gates/factory-board/index.mjs';
import { configureBuilt, fixtureSnapshot } from './gates/factory-board/built-fixtures.mjs';

// The shared runner's core-count default can compete with other CI commands.
// This test needs all the same captures, not a large number of browser lanes.
process.env.GATE_WORKERS ??= '3';
const { enumerate } = await import('./gate/enumerate.mjs');
const { captureBatch } = await import('./gate/capture.mjs');
const { chromium, digest, imageDependencies } = await import('./gate/runtime.mjs');
const { runPath } = await import('./gate/driver.mjs');
const { pairsEquivalent } = await import('./gate/incremental.mjs');

// These are the route and preview lists used by the prototype's own test,
// rather than a second copy of the gate's declarations.
function prototypeList(source, name) {
  const match = new RegExp(`const ${name} = \\[([^\\]]+)\\]`).exec(source);
  assert.ok(match, `prototype ${name} list`);
  return [...match[1].matchAll(/'([^']+)'/g)].map((entry) => entry[1]);
}

test('built fixture rejects non-loopback URLs', async () => {
  for (const url of ['http://localhost:1/', 'http://127.0.0.2:1/', 'https://127.0.0.1/', 'file:///tmp/board.html']) {
    await assert.rejects(configureBuilt({}, {}, url), /127\.0\.0\.1/);
  }
});

// Needs Playwright and a browser; without them this one test is skipped and the rest still runs (same pattern as test-fidelity-gate).
const browserMissing = await chromium().then((browser) => browser.close().then(() => false), () => 'Playwright or a browser is not installed');
// The picture comparison also needs an image library. A browser found through PRECHECK_PLAYWRIGHT does not bring one: set PRECHECK_NODE_MODULES too.
const picturesMissing = browserMissing || await imageDependencies().then(() => false, (error) => {
  if (/^Missing /.test(error.message)) return 'the image library is not installed (set PRECHECK_NODE_MODULES)';
  throw error;
});

test('desktop fixture comparisons', { skip: picturesMissing }, async () => {
  const source = await readFile(new URL('../../docs/prototypes/factory-board/test-prototype.mjs', import.meta.url), 'utf8');
  const previews = prototypeList(source, 'STATES');
  const routes = prototypeList(source, 'ROUTES');
  assert.deepEqual(gate.previews, previews);
  assert.deepEqual(gate.routes, routes);
  const fixtures = gate.fixtures();
  assert.equal(new Set(fixtures.map((fixture) => JSON.stringify(fixture))).size, fixtures.length);
  for (const preview of previews) for (const route of routes) {
    assert.ok(fixtures.some((f) => f.preview === preview && f.route === route && !f.panel && !f.group), `${preview} ${route}`);
  }
  assert.deepEqual(fixtures.filter((f) => f.group).map((f) => f.group), gate.groups);
  assert.equal(fixtures.filter((f) => f.panel).length, 15);

  const snapshot = await fixtureSnapshot();
  assert.deepEqual(validateSnapshot(snapshot), []);
  const original = JSON.parse(await readFile(new URL('../../docs/prototypes/factory-board/capture/snapshot.json', import.meta.url), 'utf8'));
  assert.deepEqual(snapshot.facts, original);
  assert.equal(snapshot.capturedAt, original.capturedAt);

  const directory = await mkdtemp(path.join(tmpdir(), 'factory-board-fidelity-'));
  const server = createBoardServer({ getSnapshot: () => snapshot });
  let browser;
  try {
    const address = await server.listen();
    assert.equal(address.address, '127.0.0.1');
    const builtUrl = `http://127.0.0.1:${address.port}/`;
    browser = await chromium();
    // Check every explicitly selected fixture in both themes. This is a
    // depth-zero fixture check, not a substitute for the full interactive crawl.
    const first = await enumerate(browser, gate, fixtures, { maxDepth: 0 });
    const second = await enumerate(browser, gate, fixtures, { maxDepth: 0 });
    assert.deepEqual(first.toolingErrors, []);
    assert.deepEqual(second.toolingErrors, []);
    assert.equal(first.states.length, fixtures.length);
    assert.equal(digest(second.states), digest(first.states), 'fixture enumeration changed');
    assert.equal(first.states.filter((state) => state.signature.screen === 'panel').length, 15);
    const workControls = first.states.filter((state) =>
      state.fixture.route === 'work/blackbox-wizard-popup' && !state.fixture.group)
      .flatMap((state) => state.signature.controls);
    for (const group of ['Needs you', 'Stuck', 'Marked merged, not verified', 'In progress', 'Absorbed', 'Verified']) {
      assert.ok(workControls.some((control) => control.startsWith('summary: ' + group + ' ')), `work group ${group}`);
    }
    await mkdir(path.join(directory, 'shots'));
    const jobs = first.states.flatMap((state) => ['dark', 'light'].map((theme) => ({ state, theme, viewport: '1440' })));
    const compared = await captureBatch(browser, gate, jobs, { directory, builtUrl });
    assert.equal(compared.length, fixtures.length * 2);
    const errors = compared.filter((state) => state.status === 'TOOLING-ERROR' || !state.shots.pair);
    assert.equal(errors.length, 0, JSON.stringify(errors.slice(0, 3).map((state) => ({
      fixture: state.fixture, theme: state.theme, diffs: state.diffs,
    }))));
    // Exactly the owner's three accepted deviations (nachi, 10-11 Dec 2026), each a
    // masked region applied to both sides; a third entry or a broadened mask
    // must fail here rather than pass silently.
    assert.deepEqual(gate.deviations.map(({ id, approved, mask, routes }) => ({ id, approved, mask, ...(routes ? { routes } : {}) })), [
      { id: 'DEV-1', approved: true, mask: ['#brand .tag', '#banner', '.foot-bar'] },
      { id: 'DEV-2', approved: true, mask: ['.pane .foot', '.pscroll .foot'] },
      { id: 'DEV-3', approved: true, routes: ['overview'], mask: ['[data-testid^="col-n-"]', '[data-testid="delivered-line"]', '[data-testid="three-verified"] .big', '[data-testid="three-hands"] .big', '[data-testid="state-sentence"]', '.drows [data-showall]'] },
      { id: 'DEV-4', approved: true, routes: ['decisions'], mask: ['.qa .ans'] },
    ]);
    for (const state of compared) {
      if (state.picture?.checked && state.picture.changed > 2) {
        assert.ok(state.diffs.some((diff) => diff.kind === 'picture' && diff.severity === 'FAIL'));
      }
    }
    console.log(`${fixtures.length} fixtures, ${compared.length} desktop comparisons; ` +
      `${compared.filter((state) => state.status === 'FAIL').length} fail, ` +
      `${compared.filter((state) => state.status === 'MISSING').length} missing`);
    const findings = new Map();
    const examples = {};
    for (const state of compared) for (const diff of state.diffs.filter((entry) => entry.severity === 'FAIL')) {
      const kind = diff.kind.replace(/ \(\d+\)$/, '');
      findings.set(kind, (findings.get(kind) ?? 0) + 1);
      examples[kind] ??= { fixture: state.fixture, theme: state.theme,
        proto: JSON.stringify(diff.proto ?? null).slice(0, 400),
        built: JSON.stringify(diff.built ?? null).slice(0, 400) };
    }
    console.log('Finding counts: ' + JSON.stringify(Object.fromEntries([...findings].sort())));
    console.log('Finding examples: ' + JSON.stringify(examples));
    const root = (route, theme = 'dark') => compared.find((state) =>
      state.fixture.preview === 'real' && state.fixture.route === route &&
      !state.fixture.panel && !state.fixture.group && state.theme === theme);
    const lines = (state, side) => state.diffs.find((diff) => diff.kind === 'visible text lines')?.[side]?.join('\n') ?? '';
    async function actual(fixture, side) {
      const context = await browser.newContext({ viewport: { width: 1440, height: 900 }, colorScheme: 'dark' });
      try {
        const page = await context.newPage();
        const settings = { ...fixture, theme: 'dark' };
        if (side === 'proto') await gate.hooks.preparePrototype(page, settings);
        const result = await runPath(page, side, settings, [], { gate, builtUrl });
        return { result, main: await page.locator('#main').innerText(),
          banner: await page.locator('#banner').innerText(),
          panel: await page.locator('#panel').innerText(),
          footButtons: await page.locator('.pane .foot button, .pscroll .foot button').count(),
          filters: await page.locator('[data-filter]').count() };
      } finally { await context.close(); }
    }
    // The wording the owner accepted (DEV-1) is masked out of the comparison on
    // both sides; none of its lines may reach a reported text diff.
    const accepted = [/^Frozen copy of real data from .* Nothing is sent\.$/, /^Live, read /,
      /^Saved in this browser only\. Reset prototype state$/, /^Factory observations are read-only\./,
      /^Factory control centre prototype$/, /^About this copy$/, /^Reset prototype state$/];
    for (const route of routes) {
      const fixture = { preview: 'real', route };
      const proto = await actual(fixture, 'proto');
      const built = await actual(fixture, 'built');
      assert.notEqual(proto.banner, built.banner, route + ': the live header (DEV-1) is a real DOM difference');
      if (proto.main !== built.main) {
        // A difference outside the accepted deviations must still fail, without
        // hiding a masked region's wording inside the report.
        for (const theme of ['dark', 'light']) {
          const state = root(route, theme);
          const diff = state.diffs.find((entry) => entry.kind === 'visible text lines' && entry.severity === 'FAIL');
          assert.ok(diff, route + ' ' + theme);
          for (const side of ['proto', 'built']) {
            assert.ok((diff[side] ?? []).every((line) => !accepted.some((pattern) => pattern.test(line))),
              route + ' ' + side + ' leaks a masked DEV-1 line: ' + (diff[side] ?? []).filter((line) => accepted.some((pattern) => pattern.test(line))).join(' / '));
          }
        }
      } else {
        // Only the accepted wording differs, so the route must be clean.
        for (const theme of ['dark', 'light']) assert.equal(root(route, theme).status, 'PASS', route + ' ' + theme);
      }
      for (const message of ['Job details are not available', 'Activity is not available', 'Approval is not available']) {
        if (built.main.includes(message)) assert.ok(lines(root(route), 'built').includes(message));
      }
      if (route.startsWith('work/') && !built.filters) {
        for (const state of compared.filter((state) => state.fixture.group)) {
          assert.ok(state.diffs.some((diff) => diff.kind === 'built entry' && /no .* filter/.test(diff.built)));
        }
      }
    }
    const panel = compared.find((state) => state.fixture.preview === 'real' && state.fixture.panel && state.theme === 'dark');
    const protoPanel = await actual(panel.fixture, 'proto');
    const builtPanel = await actual(panel.fixture, 'built');
    // DEV-2: the prototype's pane holds browser-local action buttons, the live
    // pane replaces them with plan-backed buttons (none in this fixture), and
    // the action row is masked on both sides so the rest of the pane compares.
    assert.ok(protoPanel.footButtons >= 1, 'the prototype pane holds browser-local action buttons');
    assert.equal(builtPanel.footButtons, 0, 'the live pane holds no browser-local action buttons');
    assert.equal(protoPanel.panel, builtPanel.panel, 'the pane action row is masked on both sides');
    assert.equal(panel.status, 'PASS', 'panel states differ only by accepted deviations');
    const repeatDirectory = path.join(directory, 'repeat');
    await mkdir(path.join(repeatDirectory, 'shots'), { recursive: true });
    const again = await captureBatch(browser, gate, jobs.filter(({ state }) =>
      state.fixture.preview === 'real' && (!state.fixture.group || state.fixture.group === 'needs')),
    { directory: repeatDirectory, builtUrl });
    const { PNG } = await imageDependencies();
    for (const repeat of again) {
      const previous = compared.find((state) => state.id === repeat.id && state.theme === repeat.theme);
      assert.equal(digest(repeat.structure), digest(previous.structure), `${repeat.id} ${repeat.theme} structure`);
      assert.equal(digest(repeat.diffs), digest(previous.diffs), `${repeat.id} ${repeat.theme} differences`);
      for (const side of ['proto', 'built', 'pair']) {
        // Chromium can change a few antialiased pixels by one channel level
        // across otherwise identical captures. Use the judge's noise limit.
        const firstImage = PNG.sync.read(await readFile(path.join(directory, previous.shots[side])));
        const secondImage = PNG.sync.read(await readFile(path.join(repeatDirectory, repeat.shots[side])));
        assert.ok(pairsEquivalent(firstImage, secondImage), `${repeat.id} ${repeat.theme} ${side} image`);
      }
    }
    // Also exercise real card clicks through the crawler and judge. The
    // depth limit is deliberate and remains reported as a cap, not coverage
    // of all interactive paths.
    const interactive = await enumerate(browser, gate, [{ preview: 'real', route: 'overview' }], { maxDepth: 1 });
    assert.deepEqual(interactive.toolingErrors, []);
    assert.ok(interactive.capsHit.some((cap) => cap.cap === 'depth'));
    const panels = interactive.states.filter((state) => state.path.length && state.signature.screen === 'panel');
    assert.ok(panels.length, 'card clicks enumerate panels');
    const panelResults = await captureBatch(browser, gate, panels.map((state) => ({
      state, theme: 'dark', viewport: '1440',
    })), { directory, builtUrl });
    assert.ok(panelResults.every((state) => state.status !== 'TOOLING-ERROR' && state.shots.pair));
    assert.ok(panelResults.filter((state) => state.status === 'MISSING')
      .every((state) => state.diffs.some((diff) => diff.kind === 'built path' && diff.severity === 'FAIL')));
  } finally {
    await browser?.close();
    await server.close();
    await rm(directory, { recursive: true, force: true });
  }
});

test('captured overview matches reported symptoms and keeps the live buttons on', { skip: browserMissing }, async () => {
  const server = createBoardServer({ getSnapshot: fixtureSnapshot });
  let browser;
  try {
    const address = await server.listen();
    const builtUrl = `http://127.0.0.1:${address.port}/`;
    browser = await chromium();
    const observations = [];
    for (const side of ['proto', 'built']) {
      const context = await browser.newContext({ viewport: { width: 1440, height: 900 },
        colorScheme: 'dark', locale: 'en-GB', timezoneId: 'UTC', reducedMotion: 'reduce' });
      try {
        const page = await context.newPage();
        const fixture = { preview: 'real', route: 'overview', theme: 'dark' };
        if (side === 'proto') await gate.hooks.preparePrototype(page, fixture);
        const result = await runPath(page, side, fixture, [], { gate, builtUrl });
        assert.equal(result.entryFailure, undefined);
        observations.push(await page.evaluate(() => ({
          state: document.querySelector('[data-testid="state-line"] .sw')?.textContent,
          folded: document.querySelector('.folded > summary')?.textContent,
          ask: !document.querySelector('#ask').disabled,
        })));
        if (side === 'built') {
          // Owner decision of 10 Dec 2026: buttons are connected to the action
          // backend, not disabled. The fixture plan has no Claude request, so
          // the composer says so truthfully and the Tell control stays on.
          await page.locator('#ask').click();
          const dialog = await page.locator('#dlg').innerText();
          assert.match(dialog, /Tell the factory or ask Claude/u);
          assert.match(dialog, /No Claude request is in the current plan\./u);
          assert.match(dialog, /Tell records this as a human touch; it does not start Claude\./u);
          assert.equal(await page.locator('#live-tell button[type=submit]').isDisabled(), false);
        }
      } finally { await context.close(); }
    }
    assert.deepEqual(observations[1], observations[0]);
    assert.equal(observations[0].state, 'Needs you');
    assert.match(observations[0].folded, /Show\s*1\s*folded/u);
    assert.equal(observations[0].ask, true);
  } finally {
    await browser?.close();
    await server.close();
  }
});
