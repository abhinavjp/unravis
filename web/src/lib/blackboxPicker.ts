// The one controller behind every "What to record" picker (BBCK-1, BBCK-2, BBCK-6): the Place Blackbox wizard, Change on a card and the
// Open status panels all call pickReduce, so the same action gives the same selection everywhere. Pure: no DOM, no fetch.
// The pieces around it turn a selection into what the record route and the saved settings take, and back.

import {
  CUSTOM, DEFAULT_TEXT_SIZE, describeSelection, fromRecorderSettings, matchingSet, pinCustom, resetTo, selectionFor, startingPointItems, tickAll, toRecorderSettings,
  toggle, untickAll, withTextSize, queryTextRequest,
  type Area, type Catalog, type SavedSettings, type Selection
} from './blackboxChecks';
import type { RecordRequest, RecordView, Settings } from './blackbox';
import { DEFAULT_LEVEL, LV, levelOf, normalizeLevel } from './blackboxLevels';

export type PickAction =
  | { type: 'start'; id: string }
  | { type: 'toggle'; id: string; on?: boolean }
  | { type: 'tickAll' }
  | { type: 'untickAll' }
  | { type: 'reset' }
  | { type: 'textSize'; size: number }
  | { type: 'scope'; level: string };

/** A sentence shown next to what was just changed: under a row for a linked tick, under the starting point for a new set. */
export interface Tie { key: string; text: string }

export interface PickResult {
  selection: Selection;
  /** What the status line announces. Empty when nothing moved that the person did not ask for. */
  message: string;
  tie: Tie | null;
  /** True when the action threw away ticks the person had made: the screen offers Undo. */
  lost: boolean;
}

/** The tie key of a starting-point change. */
export const PRESET_TIE = 'preset';
export const REPLACED = 'Your own ticks were replaced. Undo is below.';
export const TICKS_BACK = 'Your ticks are back.';

const plural = (n: number, word: string): string => n + ' ' + word + (n === 1 ? '' : 's');

/** The one place a starting point is chosen, a box is ticked, or Tick all is pressed. */
export function pickReduce(catalog: Catalog, area: Area, selection: Selection, action: PickAction): PickResult {
  const a = catalog.areas[area];
  // The level is not a tick: it travels with the selection through every action, and goes back to Top 10 with Process list (see the contract).
  const said = (made: Selection, message = '', tie: Tie | null = null, lost = false): PickResult => {
    let next = area === 'recorder' && selection.processScope !== undefined && made.processScope === undefined ? { ...made, processScope: selection.processScope, scopeReset: selection.scopeReset } : made;
    if (area === 'recorder') {
      if (!next.ticks.processes && levelOf(next) !== DEFAULT_LEVEL) {
        next = { ...next, processScope: DEFAULT_LEVEL, scopeReset: true };
        return { selection: next, message: LV.cascade, tie: { key: 'processes', text: LV.cascade }, lost };
      }
      if (next.ticks.processes && !selection.ticks.processes && next.scopeReset) {
        next = { ...next, scopeReset: false };
        return { selection: next, message: message || LV.still, tie: tie ?? { key: 'processes', text: LV.still }, lost };
      }
    }
    return { selection: next, message, tie, lost };
  };
  const hadOwn = (): boolean => describeSelection(catalog, area, selection).changes > 0;
  switch (action.type) {
    case 'toggle': {
      const r = toggle(catalog, area, selection, action.id, action.on);
      return said(r.selection, r.message, r.message ? { key: action.id, text: r.message } : null);
    }
    case 'tickAll': return said(tickAll(catalog, area, selection));
    case 'untickAll': return said(untickAll(catalog, area, selection));
    case 'textSize': return said(withTextSize(selection, action.size));
    case 'scope': return said({ ...selection, processScope: normalizeLevel(action.level), scopeReset: false });
    case 'reset': {
      const lost = hadOwn();
      return said(resetTo(catalog, area, selection), lost ? REPLACED : '', null, lost);
    }
    case 'start': {
      if (action.id === CUSTOM) return said(pinCustom(selection));
      const point = a.startingPoints.find((s) => s.id === action.id);
      if (!point) return said(selection);
      const lost = hadOwn();
      const next = selectionFor(catalog, area, point.id, selection.textSize);
      const extras = a.items.filter((i) => i.kind !== 'always' && i.kind !== 'counter' && next.ticks[i.id]).length;
      const text = area === 'sql' ? point.label + ': ' + plural(extras, 'extra check') + ' now ticked below.' : 'The ticks below now match ' + point.label + '.';
      return said(next, lost ? REPLACED : '', { key: PRESET_TIE, text }, lost);
    }
  }
}

/* ------------------------------------------------------------------------------------------- the record route (Open status) */

/**
 * The ticks the Open status screen cannot change through the record route: the counters you name for the Recorder (a list of names, not a tick).
 * Query text is no longer held: it is a tick, sent with the person's consent and a size (see queryTextRequest). The Place a Blackbox pop-up changes the counters.
 */
export const heldIds = (area: Area): readonly string[] => (area === 'recorder' ? ['counters'] : []);

const choosableIds = (catalog: Catalog, area: Area): string[] => catalog.areas[area].items.filter((i) => i.kind !== 'always').map((i) => i.id);

/**
 * The selection the record route says is saved now. The route lists what is on; the starting point it is measured against is read from
 * what is on, so the screen and the route agree on what "Custom" means.
 */
export function selectionFromRecord(catalog: Catalog, area: Area, view: RecordView): Selection {
  const start = selectionFor(catalog, area, view.basedOn, view.textSize ?? DEFAULT_TEXT_SIZE);
  const on = new Set(view.selected);
  const ticks = Object.fromEntries(choosableIds(catalog, area).map((id) => [id, on.has(id)]));
  return { ...start, ticks, basedOn: matchingSet(catalog, area, ticks) ?? start.basedOn, ...(area === 'recorder' ? { processScope: normalizeLevel(view.processScope) } : {}) };
}

/** True when two selections tick different boxes. The label and the text size do not count: they are not what the recorder reads. */
export const sameTicks = (catalog: Catalog, area: Area, a: Selection, b: Selection): boolean =>
  choosableIds(catalog, area).every((id) => !!a.ticks[id] === !!b.ticks[id]);

/**
 * What to send to save `selection`: reset to the set it is measured against, then the boxes that differ from that set. The held ticks
 * are never sent. Query text goes in `tick` like any box; the screen adds `confirmQueryText` and `textSize` (queryTextRequest). The route drops it when its parent check is unticked.
 */
export function recordRequestOf(catalog: Catalog, area: Area, selection: Selection): RecordRequest {
  const base = new Set(startingPointItems(catalog, area, selection.basedOn));
  const ids = choosableIds(catalog, area).filter((id) => !heldIds(area).includes(id));
  return {
    area,
    startingPoint: selection.basedOn,
    tick: ids.filter((id) => selection.ticks[id] && !base.has(id)),
    untick: ids.filter((id) => !selection.ticks[id] && base.has(id)),
    ...queryTextRequest(area, selection)
  };
}

/* --------------------------------------------------------------------------------------------- the Place and Change wizards */

/** The saved-settings keys each area's picker owns. A save rewrites these and leaves the rest of the block (the Redis port) as it is. */
const PICK_KEYS: Record<'sql' | 'redis' | 'mongo', string[]> = {
  sql: ['profile', 'extras', 'checks', 'hostCounters', 'queryText', 'queryTextMaxChars'],
  redis: ['profile', 'slowlog', 'latency', 'clients', 'slowArgs'],
  mongo: ['profile', 'ops', 'slow']
};

export type BlockArea = keyof typeof PICK_KEYS;

/** The selection a wizard's settings add up to. */
export const settingsSelection = (catalog: Catalog, area: BlockArea, settings: Settings): Selection => fromRecorderSettings(catalog, area, settings as SavedSettings);

/** Only the keys of an area's saved block that its picker owns: what a new install or a Change writes, and nothing else (no port). */
export function pickKeysOf(area: BlockArea, block: object | undefined): Record<string, unknown> {
  return Object.fromEntries(Object.entries(block ?? {}).filter(([key]) => PICK_KEYS[area].includes(key)));
}

/**
 * The settings with one area's picks written in, everything else left alone. A plain Standard writes no block, so a plain install stays
 * plain. The result shares nothing with the settings that came in.
 */
export function settingsWithPicks(settings: Settings, area: BlockArea, picks: Record<string, unknown>): Settings {
  const out = JSON.parse(JSON.stringify(settings)) as Settings & Record<BlockArea, Record<string, unknown> | undefined>;
  const kept = Object.fromEntries(Object.entries(out[area] ?? {}).filter(([key]) => !PICK_KEYS[area].includes(key)));
  const own = Object.keys(picks).length === 1 && picks.profile === 'standard' ? {} : picks;
  const block = { ...kept, ...own };
  if (Object.keys(block).length > 0) out[area] = block;
  else delete out[area];
  return out;
}

export const settingsWithSelection = (catalog: Catalog, area: BlockArea, settings: Settings, selection: Selection): Settings =>
  settingsWithPicks(settings, area, toRecorderSettings(catalog, area, selection));

/**
 * Which "What to record" panel a status card carries (BBCK-6). Only a Blackbox on this PC with the recorder placed has one. Redis and MongoDB
 * show it once the recorder reads them or the choice is saved; the recorder card always shows it. SQL has its own section.
 */
export function statusPickArea(card: { id: string; tone: string; word: string }, here: boolean, savedWords: { redis: string; mongo: string }): 'redis' | 'mongo' | 'recorder' | null {
  if (!here) return null;
  if (card.id === 'recorder') return 'recorder';
  if (card.id === 'redis' || card.id === 'mongo') return card.tone === 'good' || card.word === savedWords[card.id] ? card.id : null;
  return null;
}
