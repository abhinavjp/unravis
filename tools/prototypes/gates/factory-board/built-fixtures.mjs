import { readFile } from 'node:fs/promises';
import { collect } from '../../../factory/board/collect.mjs';

const capture = new URL('../../../../docs/prototypes/factory-board/capture/snapshot.json', import.meta.url);

// The prototype predates the board API schema. Feed its captured items and
// recorded PR states through the production collector, leaving absent facts
// unknown rather than manufacturing a complete observation.
export async function fixtureSnapshot() {
  const source = JSON.parse(await readFile(capture, 'utf8'));
  const items = source.items.map((item) => ({
    ...item,
    stages: Object.fromEntries(Object.entries(item.stages).map(([stage, status]) => [
      stage, { status, gates: item.gates.filter((gate) => gate.stage === stage) }
    ])),
  }));
  const pulls = Object.entries(source.prState ?? {}).map(([number, pr]) => ({
    number: Number(number), state: pr.state === 'OPEN' ? 'open' : 'closed',
    merged_at: pr.mergedAt,
  }));
  return collect({
    daily: { generatedAt: source.capturedAt, items },
    facts: { repo: source.repo, host: source.host, github: { pulls } },
    now: () => Date.parse(source.capturedAt),
  });
}

export async function configureBuilt(page, fixture, url, clock) {
  const target = new URL(url);
  if (target.protocol !== 'http:' || target.hostname !== '127.0.0.1' || target.username || target.password) {
    throw new Error('Factory board gate requires an HTTP 127.0.0.1 URL');
  }
  await page.clock.setFixedTime(new Date(clock));
  const snapshot = await fixtureSnapshot();
  await page.route('**/*', async (route) => {
    const request = new URL(route.request().url());
    if (request.origin !== target.origin) return route.abort('blockedbyclient');
    if (request.pathname === '/api/snapshot') return route.fulfill({ json: snapshot });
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
