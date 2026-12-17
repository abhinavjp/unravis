import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { expect, type Locator, type Page } from '@playwright/test';

// Shared by the blackbox-status-picker-*.spec.ts flow specs (BBCK-1, BBCK-2, BBCK-6). The What to record catalog comes from the real
// GET /api/blackbox/items of the demo app. The record route (what is recorded now, and a save) is stubbed with a small model of the
// same rules, so no spec writes a real recorder setting. No password, query text or connection detail is ever sent or asserted here.

export type Area = 'sql' | 'redis' | 'mongo' | 'recorder';
export const PICK_AREAS: readonly Area[] = ['sql', 'redis', 'mongo', 'recorder'];
interface Item { id: string; kind: string }
interface Catalog { areas: Record<Area, { startingPoints: { id: string; itemIds: string[] }[]; items: Item[] }> }

const catalog = JSON.parse(readFileSync(join(__dirname, '..', '..', '..', 'internal', 'blackbox', 'items', 'catalog.json'), 'utf8')) as Catalog;
const FIRST: Record<Area, string> = { sql: 'standard', redis: 'standard', mongo: 'standard', recorder: 'recommended' };
export const OTHER_POINT: Record<Area, string> = { sql: 'everything', redis: 'everything', mongo: 'everything', recorder: 'light' };

export interface RecordWorld {
  /** Every save the page sent: the body as sent. */
  saves: Record<string, unknown>[];
  /** What is saved now, per area. */
  saved: Record<Area, string[]>;
  /** The Recorder level that is saved now (top5 ... all); absent reads as top10, as on the real route. */
  scope?: string;
  /** When set, the next save is refused with this reason (409) until cleared. */
  refuse: string;
  /** Refuse the initial read until the test makes the recorder reachable again. */
  unreadable: boolean;
}

const setOf = (area: Area, id: string): string[] => catalog.areas[area].startingPoints.find((s) => s.id === id)?.itemIds ?? [];

export async function stubRecord(page: Page): Promise<RecordWorld> {
  const world: RecordWorld = {
    saves: [], refuse: '', unreadable: false,
    saved: { sql: setOf('sql', 'standard'), redis: setOf('redis', 'standard'), mongo: setOf('mongo', 'standard'), recorder: setOf('recorder', 'recommended') }
  };
  await page.route(/\/api\/blackbox\/this-pc\/record(\?.*)?$/, async (route) => {
    const req = route.request();
    if (req.method() === 'GET') {
      if (world.unreadable) return route.fulfill({ status: 503, json: { error: 'The recorder is unavailable.' } });
      const area = new URL(req.url()).searchParams.get('area') as Area;
      const selected = world.saved[area];
      const base = setOf(area, FIRST[area]);
      const changes = new Set([...selected.filter((i) => !base.includes(i)), ...base.filter((i) => !selected.includes(i))]).size;
      await route.fulfill({ json: { area, startingPoint: FIRST[area], basedOn: FIRST[area], custom: changes > 0, changes, selected, ...(area === 'recorder' && world.scope ? { processScope: world.scope } : {}) } });
      return;
    }
    const body = req.postDataJSON() as { area: Area; startingPoint: string; tick: string[]; untick: string[]; processScope?: string };
    world.saves.push(body);
    if (world.refuse && !('saveAnyway' in body)) {
      await route.fulfill({ status: 409, json: { reason: world.refuse, error: 'The recorder could not check this.' } });
      return;
    }
    const next = new Set(setOf(body.area, body.startingPoint));
    for (const id of body.tick) next.add(id);
    for (const id of body.untick) next.delete(id);
    world.saved[body.area] = [...next];
    if (body.area === 'recorder' && body.processScope) world.scope = body.processScope;
    await route.fulfill({ json: { ok: true, changed: true, wrote: true, savedUntested: 'saveAnyway' in body, added: body.tick, removed: body.untick, customTicks: body.tick.length + body.untick.length > 0 } });
  });
  return world;
}

/** The checks an area offers that the named starting point does not tick, by id: stand-ins for a box the person ticks. */
export const extraIds = (area: Area, startingPoint: string): string[] => {
  const on = new Set(setOf(area, startingPoint));
  return catalog.areas[area].items.filter((i) => i.kind === 'check' && !on.has(i.id)).map((i) => i.id);
};

/** How many ticks a starting point has beyond another one (the "N extra checks" an owner is told about). */
export const countBeyond = (area: Area, point: string, other: string): number => setOf(area, point).filter((i) => !setOf(area, other).includes(i)).length;

/** The sentence the recorder panel's status bar and the request body must never carry. */
export const SECRET_WORDS = /password|secret|token|qtext|queryText/i;

/** Keeps the three retention fields in sync across the list and this-PC routes after Apply. */
export async function stubKeepSettings(page: Page) {
  let patch = { keepDays: 7, maxGB: 2, minFreePercent: 10 };
  const saves: typeof patch[] = [];
  await page.route(/\/api\/blackbox(\/this-pc)?$/, async (route) => {
    const response = await route.fetch();
    const data = await response.json();
    const pc = data.thisPc ?? data;
    if (pc.settings) Object.assign(pc.settings, patch);
    for (const row of data.items ?? []) if (row.thisPc && row.facts) Object.assign(row.facts, patch);
    await route.fulfill({ response, json: data });
  });
  await page.route('**/api/blackbox/this-pc/apply', async (route) => {
    const { keepDays, maxGB, minFreePercent } = route.request().postDataJSON();
    patch = { keepDays, maxGB, minFreePercent };
    saves.push(patch);
    await route.fulfill({ json: { ok: true, restarted: true } });
  });
  return saves;
}

/**
 * BL-1089 (prototype recBody, line 1070): the list of items sits behind the disclosure "Pick items one by one", open on its own only for Custom.
 * Open it by its exact name when it is closed, then check it is open. Safe to call twice (it only presses a closed one).
 */
export async function openList(scope: Locator): Promise<void> {
  const list = scope.locator('details.cap-list');
  await expect(list).toBeVisible();
  if ((await list.getAttribute('open')) === null) await list.locator(':scope > summary').click();
  await expect(list).toHaveJSProperty('open', true);
}

/**
 * Open the list ("Pick items one by one") and then the SQL theme group (details.cap-grp) that holds the element, when there is one and it is closed.
 * The prototype keeps every group closed until the person opens it, so a tick or the query text question inside one is not reachable before this.
 * Redis, MongoDB and the Recorder have no groups: only the list opens. Safe to call twice.
 */
export async function openGroupHolding(scope: Locator, selector: string): Promise<void> {
  await openList(scope);
  const group = scope.locator('details.cap-grp').filter({ has: scope.page().locator(selector) });
  if ((await group.count()) === 0) return;
  if ((await group.first().getAttribute('open')) === null) await group.first().locator(':scope > summary').click();
  await expect(group.first()).toHaveJSProperty('open', true);
}

/** Open the list and the group that holds one tick, by its id: `[data-tick="locks"]`. */
export const openTick = (scope: Locator, tick: string): Promise<void> => openGroupHolding(scope, `[data-tick="${tick}"]`);
