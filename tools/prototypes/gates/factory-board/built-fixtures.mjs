import { readFile } from 'node:fs/promises';
import { collect } from '../../../factory/board/collect.mjs';
import { registerActions } from '../../../factory/board/actions.mjs';
import { captureInputs } from './capture-inputs.mjs';

const capture = new URL('../../../../docs/prototypes/factory-board/capture/snapshot.json', import.meta.url);
const prototype = new URL('../../../../docs/prototypes/factory-board/factory-board-prototype.html', import.meta.url);

// The standalone prototype also embeds its build-time repo and evidence
// observations. Read those exact inputs, rather than reconstructing them.
let cached;
export async function fixtureSnapshot() {
  if (cached) return cached;
  const source = JSON.parse(await readFile(capture, 'utf8'));
  const html = await readFile(prototype, 'utf8');
  const embedded = /<script>window\.__SNAPSHOT__=(.*?);window\.__EVIDENCE__=(.*?);window\.__REPO__=(.*?);<\/script>/su.exec(html);
  const build = /<script id="build-meta">window\.__BUILD__=(.*?);<\/script>/su.exec(html);
  if (!embedded || !build) throw new Error('Prototype inputs unavailable');
  const embeddedSnapshot = JSON.parse(embedded[1]);
  if (JSON.stringify(embeddedSnapshot) !== JSON.stringify(source)) throw new Error('Prototype capture differs from embedded snapshot');
  // closedPath '' reads no overlay: the fixture must not depend on this PC's %LOCALAPPDATA% closed.json.
  cached = {
    // The capture's facts (its decision rounds with questions and answers,
    // the To-do desk, the health finding, the hub load) go through the
    // production collector's own inputs, so the live views read the same
    // facts the prototype derives from the same capture.
    ...collect({ ...captureInputs({ source, context: {
      evidence: JSON.parse(embedded[2]), repo: JSON.parse(embedded[3]), build: JSON.parse(build[1]),
    } }), closedPath: '' }),
    facts: source,
    context: { evidence: JSON.parse(embedded[2]), repo: JSON.parse(embedded[3]), build: JSON.parse(build[1]) },
  };
  return cached;
}

// Exercise the conservative projection separately from the complete raw
// capture. The daily source retains the captured items but is not a complete
// GitHub observation and must not make their proof or the desk known.
export async function partialFixtureSnapshot() {
  const source = JSON.parse(await readFile(capture, 'utf8'));
  const complete = await fixtureSnapshot();
  return collect({ now: () => Date.parse(source.capturedAt), closedPath: '',
    daily: { generatedAt: source.capturedAt, items: [...source.items, complete.context.repo.factoryComplete] } });
}

// The built board's bootstrap refuses a snapshot that is not signed with the
// revision header the production server sends. Ask the production action
// library for that revision (the same function the server calls) rather than
// re-implementing the rule, so the stubbed answer is shaped like the real one.
let revisionOf;
async function fixtureRevision() {
  const snapshot = await fixtureSnapshot();
  if (!revisionOf) {
    const actions = registerActions({ register() {}, snapshot: async () => snapshot, refresh: async () => snapshot });
    revisionOf = actions.revision;
    actions.close();
  }
  return revisionOf(snapshot);
}

export async function configureBuilt(page, fixture, url, clock) {
  const target = new URL(url);
  if (target.protocol !== 'http:' || target.hostname !== '127.0.0.1' || target.username || target.password) {
    throw new Error('Factory board gate requires an HTTP 127.0.0.1 URL');
  }
  await page.clock.setFixedTime(new Date(clock));
  const snapshot = await fixtureSnapshot();
  const revision = await fixtureRevision();
  await page.route('**/*', async (route) => {
    const request = new URL(route.request().url());
    if (request.origin !== target.origin) return route.abort('blockedbyclient');
    if (request.pathname === '/api/snapshot') return route.fulfill({ json: snapshot, headers: { 'x-board-revision': revision } });
    return route.continue();
  });
}

export async function openBuilt(page, fixture) {
  await page.locator('#proto-cur').waitFor({ state: 'attached', timeout: 10000 });
  const hash = `#/${fixture.route}${fixture.preview === 'real' ? '' : '?pv=' + fixture.preview}`;
  await page.evaluate((value) => new Promise((resolve) => {
    if (location.hash === value) return resolve();
    window.addEventListener('hashchange', resolve, { once: true });
    location.hash = value;
  }), hash);
}
