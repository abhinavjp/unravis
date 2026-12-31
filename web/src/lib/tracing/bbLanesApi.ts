import { casePath, fetchSeries, json, listImports, send } from '../cases';
import type { SeriesItem } from '../resource';
import { BB_SOURCE, EVENT_KINDS, IIS_SITE_KIND, IIS_SITE_RE, PROBE_SEL, POOL_KIND, POOL_LANES, POOL_RE, busiestPool, laneById, laneSel, pickSite, poolList, siteList } from './bbLanes';

/**
 * What the Blackbox lanes read for one window: the series of the chosen lanes (GET /series) and the recorder's events
 * (GET /events), both from the case's own files. Nothing is sent to the server except the selectors and the window.
 */

export interface BbEvent { kind: string; start: number; end: number; evidenceId?: string; attrs?: Record<string, string> }

/** The service and state words of an attribute map, and a site mark's folder; anything else is dropped. */
function stringAttrs(v: unknown, kind: string): Record<string, string> | undefined {
  if (!v || typeof v !== 'object' || Array.isArray(v)) return undefined;
  const out: Record<string, string> = {};
  // Only the words the lanes read: namespace and command text in an event never reach page state.
  for (const [k, x] of Object.entries(v)) {
    if (typeof x !== 'string') continue;
    if (k === 'service' || k === 'state' || (k === 'instance' && ((kind === IIS_SITE_KIND && IIS_SITE_RE.test(x)) || (kind === POOL_KIND && POOL_RE.test(x))))) out[k] = x;
  }
  return Object.keys(out).length ? out : undefined;
}

export interface BbData {
  fromMs: number;
  toMs: number;
  bucketMs: number;
  /** The answer per lane id. A lane with no figure in the window has no entry. */
  series: Map<string, SeriesItem>;
  events: BbEvent[];
  /** Starts of the buckets the recorder was running in (the host CPU figure is read on every sample). */
  present: Set<number>;
  /** The server stopped a read at its limit, so a lane or the event list may be incomplete. */
  partial: boolean;
  /** The website folders with request log numbers in this window, and the one the IIS log lanes read. */
  sites: string[];
  site: string;
  /** The label of the busiest app pool, per queue lane. A lane with no labelled queue has no entry. */
  pools: Map<string, string>;
}

/** Whether the case holds any Blackbox recording file. */
export async function caseHasBlackbox(caseId: string, signal?: AbortSignal): Promise<boolean> {
  const files = await listImports(caseId, signal);
  return files.some((f) => f.importer === BB_SOURCE);
}

const ms = (v: unknown): number => {
  const t = typeof v === 'string' ? Date.parse(v) : NaN;
  return Number.isFinite(t) ? t : NaN;
};

export function eventsPath(caseId: string, fromMs: number, toMs: number): string {
  const q = new URLSearchParams({ from: new Date(fromMs).toISOString(), to: new Date(toMs).toISOString(), source: BB_SOURCE, kind: [...EVENT_KINDS, IIS_SITE_KIND, POOL_KIND].join(','), limit: '5000' });
  return casePath(caseId, '/events') + '?' + q.toString();
}

/** The recorder's events in the window; a row that cannot be read is dropped, never guessed. */
export async function fetchBbEvents(caseId: string, fromMs: number, toMs: number, signal?: AbortSignal): Promise<{ events: BbEvent[]; truncated: boolean }> {
  const body = await json<{ events?: unknown; truncated?: unknown }>(await send(eventsPath(caseId, fromMs, toMs), { method: 'GET' }, signal));
  const rows = body && Array.isArray(body.events) ? body.events : [];
  const events: BbEvent[] = [];
  for (const row of rows) {
    if (!row || typeof row !== 'object') continue;
    const r = row as Record<string, unknown>;
    const start = ms(r.start);
    if (typeof r.kind !== 'string' || Number.isNaN(start)) continue;
    const end = ms(r.end);
    const ev: BbEvent = { kind: r.kind, start, end: Number.isNaN(end) ? start : end };
    if (typeof r.evidenceId === 'string' && r.evidenceId) ev.evidenceId = r.evidenceId;
    const attrs = stringAttrs(r.attrs, r.kind);
    if (attrs) ev.attrs = attrs;
    events.push(ev);
  }
  events.sort((a, b) => a.start - b.start);
  return { events, truncated: !!body && body.truncated === true };
}

/** Reads the chosen lanes and the events for a window. `width` is the chart width in pixels (the server cuts to it). */
export async function fetchBbData(caseId: string, laneIds: readonly string[], fromMs: number, toMs: number, width: number, signal?: AbortSignal, wantedSite = ''): Promise<BbData> {
  const defs = laneIds.map(laneById).filter((d) => d !== undefined && d.sel !== '') as NonNullable<ReturnType<typeof laneById>>[];
  const evRead = fetchBbEvents(caseId, fromMs, toMs, signal);
  // An IIS log lane reads one site, so the sites (marked in the events) are read before its series.
  let sites: string[] = [];
  let site = '';
  const findSite = (events: readonly BbEvent[]): void => {
    sites = siteList(events.filter((e) => e.kind === IIS_SITE_KIND).map((e) => e.attrs?.instance ?? ''));
    site = pickSite(sites, wantedSite);
  };
  if (defs.some((d) => d.group === 'iislog')) findSite((await evRead).events);
  // The first selector is the probe that tells where the recorder was running; the lanes follow in order.
  // A case with no site has nothing for an IIS log lane, so none is asked (a selector with no site would mix them all).
  const read = defs.filter((d) => d.group !== 'iislog' || site !== '');
  const sels = [PROBE_SEL, ...read.map((d) => laneSel(d, site))];
  const ids = ['', ...read.map((d) => d.id)];
  const [view, ev] = await Promise.all([fetchSeries(caseId, { fromMs, toMs, bucketMs: 0, sels, width }, signal), evRead]);
  findSite(ev.events);
  const series = new Map<string, SeriesItem>();
  const present = new Set<number>();
  view.series.forEach((item, i) => {
    if (i === 0) item.points.forEach((p) => { if (p.count > 0) present.add(p.t); });
    else if (ids[i]) series.set(ids[i], item);
  });
  // A queue lane shows its busiest pool (D-4 A): one more read with one selector per labelled pool, and that pool's line
  // replaces the mixed one. A recording with no labelled queue keeps the mixed line and names no pool.
  const pools = new Map<string, string>();
  const labels = poolList(ev.events.filter((e) => e.kind === POOL_KIND).map((e) => e.attrs?.instance ?? ''));
  let partial = view.partial || ev.truncated;
  for (const def of read.filter((d) => POOL_LANES.includes(d.id))) {
    if (labels.length === 0) break;
    const per = await fetchSeries(caseId, { fromMs, toMs, bucketMs: 0, sels: labels.map((l) => def.sel + ';attr.pool=' + l), width }, signal);
    partial ||= per.partial;
    const top = busiestPool(per.series);
    if (top < 0) continue;
    pools.set(def.id, labels[top]);
    series.set(def.id, per.series[top]);
  }
  return { fromMs, toMs, bucketMs: view.bucketMs, series, events: ev.events.filter((e) => e.kind !== IIS_SITE_KIND && e.kind !== POOL_KIND), present, partial, sites, site, pools };
}
