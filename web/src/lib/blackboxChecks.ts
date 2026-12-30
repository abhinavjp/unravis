// The "What to record" model (BBCK-1, BBCK-2): one pure model for the SQL, Redis, MongoDB and Recorder pickers, in the Place Blackbox
// wizard and in Open status. No DOM, no fetch: the catalog comes in as an argument (the server serves it, see blackboxItemsApi.ts).
//
// The rule it keeps: the tick is the unit the recorder can really switch. A query that gives several figures is one item. A tie between
// two different queries is a `needs` link (Query text needs Heaviest queries, Redis first argument needs Slow commands): ticking the
// dependent ticks the parent, unticking the parent unticks the dependent, and a plain sentence says so. Wording follows the approved
// prototype (web/prototype/blackbox-status-PROTOTYPE.html) and docs/research/blackbox-sql-check-picker-design.md.

export type Area = 'sql' | 'redis' | 'mongo' | 'recorder';
export const AREAS: readonly Area[] = ['sql', 'redis', 'mongo', 'recorder'];

/** always: recorded on its own, no tick. counter: one Windows counter. check: one query or read. flag: a switch that is not a query (query text, the three record switches). */
export type ItemKind = 'always' | 'check' | 'counter' | 'flag';
export type Cost = 'Light' | 'Medium' | 'Heavier';

export interface CatalogItem {
  /** The id the recorder knows (a check kind, a `sqlHost.<field>` field name, a settings key) or the Record step's row id. */
  id: string;
  kind: ItemKind;
  /** A group id from the area's `groups`. Empty for an always-on item. */
  group: string;
  label: string;
  plain: string;
  cost: Cost;
  cadence: string;
  figures: string[];
  /** Plain words for each figure, in the order of `figures` (one entry when there are none). */
  details?: { what: string; why: string; watch: string; stored: string }[];
  /** Ids of the items this one cannot be recorded without. */
  needs: string[];
  /** The right the login must have, for example "View server state". Empty when none. */
  needsRight: string;
  /** The sentence shown when several figures come from one query. */
  mergedNote: string;
  /** A short tag such as "always on" or "off unless ticked". */
  tag?: string;
  /** The recorder ids one tick stands for, when it is more than its own id (Server facts is three queries read together). */
  recorderIds?: string[];
  /** Recorder rows only: the collector this row switches (an absent collector setting is on, unless `defaultOff`). */
  collector?: string;
  defaultOff?: boolean;
  /** Recorder rows only: the automatic-snapshot trigger this row switches. */
  autoTrigger?: string;
}

export interface StartingPoint {
  id: string;
  label: string;
  plain: string;
  /** The choosable items that are on in this set. Always-on items are never listed: they are not a choice. */
  itemIds: string[];
}

export interface AreaCatalog { startingPoints: StartingPoint[]; groups: { id: string; label: string }[]; items: CatalogItem[] }
export interface Catalog { areas: Record<Area, AreaCatalog> }

/** What is ticked. `ticks` has one entry for every choosable item. `basedOn` is the starting point it is measured against. */
export interface Selection {
  basedOn: string;
  /** True once the person chose Custom on purpose: the label stays Custom even when the ticks equal a set. */
  pinned: boolean;
  ticks: Record<string, boolean>;
  /** The longest query text kept, used only while Text of the heaviest queries is ticked. */
  textSize: number;
  /** True once the person read the query text note and pressed "Keep query text". It is never read back from the recorder: every new session asks again. */
  textConsent?: boolean;
  /** Recorder area only: how many programs the process list keeps (top5 ... all). Absent reads as top10. */
  processScope?: string;
  /** True once unticking Process list sent a non-default level back to Top 10: ticking it again says so. */
  scopeReset?: boolean;
}

export const CUSTOM = 'custom';
export const QUERY_TEXT_SIZES = [500, 1000, 2000, 4000] as const;
export const DEFAULT_TEXT_SIZE = 1000;

const QUERY_TEXT_ID = 'qtext';

/**
 * The request shape shared with the server work order (W7) for the record route and its twins:
 *   confirmQueryText: true  sent only when Text of the heaviest queries is ticked and the person pressed "Keep query text";
 *   textSize: 500 | 1000 | 2000 | 4000  sent with it (the server checks it against its own limits).
 * Neither key is sent when the row is not ticked, so an older server sees today's request.
 */
export interface QueryTextRequest { confirmQueryText?: true; textSize?: number }
const COST_RANK: Record<Cost, number> = { Light: 0, Medium: 1, Heavier: 2 };

const choosable = (a: AreaCatalog): CatalogItem[] => a.items.filter((i) => i.kind !== 'always');
const find = (a: AreaCatalog, id: string): CatalogItem | undefined => a.items.find((i) => i.id === id);
const plural = (n: number, word: string): string => n + ' ' + word + (n === 1 ? '' : 's');

/** The choosable items a starting point turns on. An unknown starting point turns on nothing. */
export function startingPointItems(catalog: Catalog, area: Area, startingPoint: string): string[] {
  return catalog.areas[area].startingPoints.find((s) => s.id === startingPoint)?.itemIds.slice() ?? [];
}

/** A selection that is exactly a starting point. An unknown or empty starting point reads as the area's first one. */
export function selectionFor(catalog: Catalog, area: Area, startingPoint: string, textSize: number = DEFAULT_TEXT_SIZE): Selection {
  const a = catalog.areas[area];
  const known = a.startingPoints.some((s) => s.id === startingPoint);
  const basedOn = known ? startingPoint : a.startingPoints[0].id;
  const on = new Set(startingPointItems(catalog, area, basedOn));
  return { basedOn, pinned: false, ticks: Object.fromEntries(choosable(a).map((i) => [i.id, on.has(i.id)])), textSize };
}

/** The person picked the Custom starting point: the ticks stay, the label stays Custom. */
export const pinCustom = (selection: Selection): Selection => ({ ...selection, pinned: true });

/** The starting point the ticks add up to, or null when they match none. */
export function matchingSet(catalog: Catalog, area: Area, ticks: Record<string, boolean>): string | null {
  const a = catalog.areas[area];
  const ids = choosable(a).map((i) => i.id);
  const hit = a.startingPoints.find((s) => ids.every((id) => !!ticks[id] === s.itemIds.includes(id)));
  return hit ? hit.id : null;
}

/** The starting point shown: Custom when pinned, or when the ticks match none. */
export function currentPick(catalog: Catalog, area: Area, selection: Selection): string {
  return selection.pinned ? CUSTOM : matchingSet(catalog, area, selection.ticks) ?? CUSTOM;
}

/** New ticks: a set they equal becomes the starting point they are measured against. */
export function withTicks(catalog: Catalog, area: Area, selection: Selection, ticks: Record<string, boolean>): Selection {
  const hit = matchingSet(catalog, area, ticks);
  return { ...selection, ticks, basedOn: hit ?? selection.basedOn };
}

export interface ToggleResult { selection: Selection; message: string }

/** Ticks or unticks one item, with its linked ticks. The message says what else moved, in the sentence the status line announces. An unknown or always-on id changes nothing. */
export function toggle(catalog: Catalog, area: Area, selection: Selection, id: string, on?: boolean): ToggleResult {
  const a = catalog.areas[area];
  const item = find(a, id);
  if (!item || item.kind === 'always') return { selection, message: '' };
  const value = on ?? !selection.ticks[id];
  const ticks = { ...selection.ticks, [id]: value };
  const moved: CatalogItem[] = [];
  const queue = [item];
  while (queue.length > 0) {
    const cur = queue.shift() as CatalogItem;
    const next = value
      ? cur.needs.map((n) => find(a, n)).filter((n): n is CatalogItem => !!n && n.kind !== 'always' && !ticks[n.id])
      : choosable(a).filter((c) => c.needs.includes(cur.id) && ticks[c.id]);
    for (const n of next) { ticks[n.id] = value; moved.push(n); queue.push(n); }
  }
  const names = moved.map((m) => m.label).join(' and ');
  const message = moved.length === 0 ? '' : value ? 'Also ticked ' + names + ', which it needs.' : 'Also unticked ' + names + ', which needs it.';
  // Ticking or unticking Text of the heaviest queries starts the consent over: the note is read again each time it is switched on.
  const next = withTicks(catalog, area, selection, ticks);
  return { selection: id === QUERY_TEXT_ID && area === 'sql' && selection.textConsent ? { ...next, textConsent: false } : next, message };
}

/** The query text size: one of the offered sizes, else the default. */
export const withTextSize = (selection: Selection, size: number): Selection =>
  ({ ...selection, textSize: (QUERY_TEXT_SIZES as readonly number[]).includes(size) ? size : DEFAULT_TEXT_SIZE });

/** The person read the query text note and pressed "Keep query text" (or took it back). */
export const withTextConsent = (selection: Selection, given: boolean): Selection => ({ ...selection, textConsent: given });

/** Text of the heaviest queries is ticked in the SQL picker. */
export const queryTextTicked = (area: Area, selection: Selection): boolean => area === 'sql' && !!selection.ticks[QUERY_TEXT_ID];

/** True while the row is ticked and the person has not yet pressed "Keep query text": Save must wait. */
export const queryTextNeedsConsent = (area: Area, selection: Selection): boolean => queryTextTicked(area, selection) && !selection.textConsent;

/** The two request keys to add to the record request: empty unless the row is ticked and consent was given. */
export function queryTextRequest(area: Area, selection: Selection): QueryTextRequest {
  return queryTextTicked(area, selection) && selection.textConsent ? { confirmQueryText: true, textSize: selection.textSize } : {};
}

/** The ids that stay shown-but-locked: Text of the heaviest queries is no longer one of them, whatever the screen passes in. */
export const lockedIds = (held: readonly string[]): string[] => held.filter((id) => id !== QUERY_TEXT_ID);

export interface CounterState { state: 'none' | 'some' | 'all'; on: number; total: number; /** "n of 13" */ label: string }

const counterIds = (a: AreaCatalog): string[] => a.items.filter((i) => i.kind === 'counter').map((i) => i.id);

/** The parent tick of the Windows counters: none, some (shown as mixed) or all, and "n of 13". */
export function counterState(catalog: Catalog, area: Area, selection: Selection): CounterState {
  const ids = counterIds(catalog.areas[area]);
  const on = ids.filter((id) => selection.ticks[id]).length;
  return { state: on === 0 ? 'none' : on === ids.length ? 'all' : 'some', on, total: ids.length, label: on + ' of ' + ids.length };
}

function setCounters(catalog: Catalog, area: Area, selection: Selection, value: boolean): Selection {
  const ticks = { ...selection.ticks };
  for (const id of counterIds(catalog.areas[area])) ticks[id] = value;
  return withTicks(catalog, area, selection, ticks);
}
export const tickAll = (catalog: Catalog, area: Area, selection: Selection): Selection => setCounters(catalog, area, selection, true);
export const untickAll = (catalog: Catalog, area: Area, selection: Selection): Selection => setCounters(catalog, area, selection, false);

/** Back to a starting point (by default the one the selection is based on): "Start over from Everything". The text size stays. */
export const resetTo = (catalog: Catalog, area: Area, selection: Selection, startingPoint: string = selection.basedOn): Selection =>
  selectionFor(catalog, area, startingPoint, selection.textSize);

export interface SelectionLabel {
  /** A starting point id, or "custom". */
  pick: string;
  label: string;
  /** How many items differ from the starting point it is measured against. */
  changes: number;
  /** The status sentence, with the live line (see liveLine) in the place the prototype puts it: "Everything set. 13 of 13 Windows counters. ... Change any setting and this becomes Custom." or "Custom, based on Everything: 1 change. 13 of 13 Windows counters. ..." */
  line: string;
  /** "Start over from Everything" */
  resetLabel: string;
}

export function describeSelection(catalog: Catalog, area: Area, selection: Selection): SelectionLabel {
  const a = catalog.areas[area];
  const baseLabel = a.startingPoints.find((s) => s.id === selection.basedOn)?.label ?? selection.basedOn;
  const base = new Set(startingPointItems(catalog, area, selection.basedOn));
  const changes = choosable(a).filter((i) => !!selection.ticks[i.id] !== base.has(i.id)).length;
  const pick = currentPick(catalog, area, selection);
  const resetLabel = 'Start over from ' + baseLabel;
  const live = liveLine(catalog, area, selection);
  const withLive = (head: string, tail = ''): string => [head, live, tail].filter(Boolean).join(' ');
  if (pick !== CUSTOM) {
    const label = a.startingPoints.find((s) => s.id === pick)?.label ?? pick;
    return { pick, label, changes, line: withLive(label + ' set.', 'Change any setting and this becomes Custom.'), resetLabel };
  }
  return { pick, label: 'Custom', changes, line: withLive('Custom, based on ' + baseLabel + ': ' + plural(changes, 'change') + '.'), resetLabel };
}

/**
 * The arithmetic line under the starting point (a count, never a measurement).
 * SQL: "13 of 13 Windows counters. 7 always-on checks. 14 extra checks. Load: Medium." Load is the heaviest ticked extra.
 * Recorder: "12 of 21 figures." counts the figures of every row that is on. Redis and MongoDB have no line.
 */
export function liveLine(catalog: Catalog, area: Area, selection: Selection): string {
  const a = catalog.areas[area];
  if (area === 'recorder') {
    const figures = (items: CatalogItem[]): number => items.reduce((n, i) => n + i.figures.length, 0);
    return figures(a.items.filter((i) => i.kind === 'always' || selection.ticks[i.id])) + ' of ' + figures(a.items) + ' figures.';
  }
  if (area !== 'sql') return '';
  const counters = counterState(catalog, area, selection);
  const extras = choosable(a).filter((i) => i.kind !== 'counter' && selection.ticks[i.id]);
  const always = a.items.filter((i) => i.kind === 'always').length;
  const load = extras.reduce<Cost>((m, i) => (COST_RANK[i.cost] > COST_RANK[m] ? i.cost : m), 'Light');
  return counters.on + ' of ' + counters.total + ' Windows counters. ' + always + ' always-on checks. ' + plural(extras.length, 'extra check') + '. Load: ' + load + '.';
}

/* ----------------------------------------------------------------------------------------------------- what the recorder saves */

/** The part of the saved settings these pickers read and write. Every key is optional: an absent key is the recorder's own default. */
export interface SavedSettings {
  sql?: { profile?: string; extras?: string[]; checks?: string[]; hostCounters?: string[]; queryText?: boolean; queryTextMaxChars?: number };
  redis?: { profile?: string; slowlog?: boolean; latency?: boolean; clients?: boolean; slowArgs?: boolean };
  mongo?: { profile?: string; ops?: boolean; slow?: boolean };
  record?: { processes?: boolean; logsCatalogue?: boolean; copyLogsOnSnapshot?: boolean };
  collectors?: Record<string, { on?: boolean }>;
  autoSnapshot?: Partial<Record<'crashDump' | 'serviceRestart' | 'lowDisk' | 'sqlBlocking', boolean>> & { sqlBlockingMinutes?: number };
  counters?: { extra?: string[] };
}

/** The Recorder rows that are collectors, row id to the collector id the recorder uses (an absent id is the row's default). Read from the catalog, which every door shares. */
export function recorderCollectorsOf(catalog: Catalog): Record<string, string> {
  return Object.fromEntries(catalog.areas.recorder.items.filter((i) => !!i.collector).map((i) => [i.id, i.collector as string]));
}
/** Trigger word to its key in the saved `autoSnapshot` block. */
export const AUTO_KEYS = { 'crash-dump': 'crashDump', 'service-restart': 'serviceRestart', 'low-disk': 'lowDisk', 'sql-blocking': 'sqlBlocking' } as const;
export const autoRowsOf = (catalog: Catalog) =>
  catalog.areas.recorder.items.filter((i) => !!i.autoTrigger).map((i) => [i.id, AUTO_KEYS[i.autoTrigger as keyof typeof AUTO_KEYS]] as const);
const RECORD_SWITCHES = ['processes', 'logsCatalogue', 'copyLogsOnSnapshot'] as const;
const SQL_HOST_COLLECTOR = 'sql.host';

/** The recorder ids a tick stands for. */
const recorderIdsOf = (item: CatalogItem): string[] => item.recorderIds ?? [item.id];

/**
 * What to save for this selection, as the area's own settings block (`sql`, `redis`, `mongo`) or, for the Recorder, `{ record, collectors }`.
 *
 * SQL: a selection equal to Standard, Everything or Deep is `{ profile }` only, so an older recorder keeps working. Deep with just Text of
 * the heaviest queries added keeps today's shape `{ profile: 'deep', queryText, queryTextMaxChars }`. Text ticked on any other base keeps the
 * person's own base (never relabelled as Deep): a set that adds only Text is `{ profile: <that set>, queryText, queryTextMaxChars }`. Anything else is Custom:
 * `{ profile, checks, hostCounters?, queryText?, queryTextMaxChars? }`, with `hostCounters` left out when all 13 are on and
 * query text kept out of `checks` (it is a flag, not a check). Redis and MongoDB write the profile and only the rows that differ from it,
 * the way the recorder reads them.
 */
export function toRecorderSettings(catalog: Catalog, area: Area, selection: Selection, options: { textWasOn?: boolean } = {}): Record<string, unknown> {
  const out = settingsFor(catalog, area, selection);
  // Unticking text that was on writes `queryText: false`, so the recorder stops keeping it (and removes what it kept). Left out otherwise: an older recorder sees today's shape.
  if (area === 'sql' && options.textWasOn && !selection.ticks[QUERY_TEXT_ID]) out.queryText = false;
  return out;
}

function settingsFor(catalog: Catalog, area: Area, selection: Selection): Record<string, unknown> {
  const a = catalog.areas[area];
  const items = choosable(a);
  const on = (i: CatalogItem): boolean => !!selection.ticks[i.id];
  if (area === 'recorder') {
    const record = Object.fromEntries(RECORD_SWITCHES.map((k) => [k, !!selection.ticks[k]]));
    const collectors = Object.fromEntries(a.items.filter((i) => !!i.collector && !!selection.ticks[i.id] === !!i.defaultOff).map((i) => [i.collector as string, { on: !!i.defaultOff }]));
    const auto = Object.fromEntries(autoRowsOf(catalog).filter(([row]) => selection.ticks[row]).map(([, key]) => [key, true]));
    return { record, ...(Object.keys(collectors).length > 0 ? { collectors } : {}), ...(Object.keys(auto).length > 0 ? { autoSnapshot: auto } : {}) };
  }
  const exact = matchingSet(catalog, area, selection.ticks);
  if (exact) return { profile: exact };
  if (area === 'sql') {
    const text = !!selection.ticks[QUERY_TEXT_ID];
    const textPart = text ? { queryText: true, queryTextMaxChars: selection.textSize } : {};
    const withoutText = matchingSet(catalog, area, { ...selection.ticks, [QUERY_TEXT_ID]: false });
    if (text && withoutText) return { profile: withoutText, ...textPart };
    const counters = items.filter((i) => i.kind === 'counter');
    const out: Record<string, unknown> = {
      profile: selection.basedOn,
      checks: items.filter((i) => i.kind === 'check' && on(i)).flatMap(recorderIdsOf)
    };
    if (!counters.every(on)) out.hostCounters = counters.filter(on).map((i) => i.id);
    return { ...out, ...textPart };
  }
  const base = new Set(startingPointItems(catalog, area, selection.basedOn));
  const out: Record<string, unknown> = { profile: selection.basedOn };
  for (const i of items) {
    if (i.id === 'slowArgs' ? on(i) : on(i) !== base.has(i.id)) out[i.id] = on(i);
  }
  return out;
}

const known = (strings: unknown): string[] => (Array.isArray(strings) ? strings.filter((s): s is string => typeof s === 'string') : []);

/** The reverse: the selection a recorder's saved settings add up to. Unknown ids (a typo, a check this build does not list) are ignored. */
export function fromRecorderSettings(catalog: Catalog, area: Area, saved: SavedSettings | undefined): Selection {
  const a = catalog.areas[area];
  const items = choosable(a);
  const s = saved ?? {};
  if (area === 'recorder') {
    const ticks: Record<string, boolean> = {};
    for (const i of items) ticks[i.id] = false;
    for (const k of RECORD_SWITCHES) ticks[k] = s.record?.[k] ?? k !== 'copyLogsOnSnapshot';
    for (const i of items) if (i.collector) ticks[i.id] = s.collectors?.[i.collector]?.on ?? !i.defaultOff;
    for (const [row, key] of autoRowsOf(catalog)) ticks[row] = s.autoSnapshot?.[key] === true;
    ticks.counters = known(s.counters?.extra).length > 0;
    return withTicks(catalog, area, selectionFor(catalog, area, a.startingPoints[0].id), ticks);
  }
  const block = (area === 'sql' ? s.sql : area === 'redis' ? s.redis : s.mongo) ?? {};
  const start = selectionFor(catalog, area, block.profile ?? '');
  const ticks = { ...start.ticks };
  let textSize = DEFAULT_TEXT_SIZE;
  if (area === 'sql') {
    const sql = s.sql ?? {};
    const byRecorderId = new Map(items.filter((i) => i.kind === 'check').flatMap((i) => recorderIdsOf(i).map((r): [string, string] => [r, i.id])));
    if (sql.checks !== undefined) for (const i of items) if (i.kind === 'check') ticks[i.id] = false;
    for (const r of [...known(sql.checks), ...known(sql.extras)]) { const id = byRecorderId.get(r); if (id) ticks[id] = true; }
    if (sql.hostCounters !== undefined) {
      const chosen = new Set(known(sql.hostCounters));
      for (const i of items) if (i.kind === 'counter') ticks[i.id] = chosen.has(i.id);
    }
    if (s.collectors?.[SQL_HOST_COLLECTOR]?.on === false) for (const i of items) if (i.kind === 'counter') ticks[i.id] = false;
    ticks[QUERY_TEXT_ID] = sql.queryText === true && !!ticks.qhash;
    if ((QUERY_TEXT_SIZES as readonly number[]).includes(sql.queryTextMaxChars ?? 0)) textSize = sql.queryTextMaxChars as number;
  } else {
    for (const i of items) {
      const v = (block as Record<string, unknown>)[i.id];
      if (typeof v === 'boolean') ticks[i.id] = v;
    }
  }
  return withTicks(catalog, area, selectionFor(catalog, area, block.profile ?? '', textSize), ticks);
}
