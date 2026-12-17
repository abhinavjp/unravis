// The "Waiting requests per pool" cards of Open charts (BL-1003, BL-AUD-077): a pure model of the http group of one series
// answer, as the approved prototype web/prototype/blackbox-charts-iisqueue-PROTOTYPE.html shows it. Per-pool HTTP.sys queue
// lines (http.<pool>.currentQueueSize, maxQueueItemAge, rejectedRequests, arrivalRate) go on the first card, the three
// machine-wide lines (http.applicationQueueRequests, blockedAsyncIORequests, blockedAsyncIORequestsPerSec) on the second
// (BL-1003 D-1 A, the answer built when the owner gives none). No DOM, no fetch: the same answer the rest of the charts read.
// A bucket with no reading has no point: a line breaks, it never drops to 0.
import type { SeriesAnswer, SeriesPoint } from './blackboxSeries';
import { HTTP_POOL_TEXT as T } from './copy/blackboxHttpPoolsCopy';

export interface PoolField { f: string; title: string; counter: string; sub: string; zeroMsg: string }
export const HTTP_FIELDS: PoolField[] = [
  { f: 'currentQueueSize', title: 'Requests waiting', counter: 'CurrentQueueSize', sub: '0 means nothing was waiting. Queue limit: 1000.', zeroMsg: 'Nothing waited' },
  { f: 'maxQueueItemAge', title: 'Oldest waiting request', counter: 'MaxQueueItemAge', sub: 'Has no value while nothing is waiting.', zeroMsg: 'Nothing oldest' },
  { f: 'rejectedRequests', title: 'Requests turned away', counter: 'RejectedRequests', sub: 'Turned away is counted separately from the queue limit (1000 waiting).', zeroMsg: 'Nothing turned away' },
  { f: 'arrivalRate', title: 'Requests arriving', counter: 'ArrivalRate', sub: '', zeroMsg: 'Nothing arrived' }
];
export const HTTP_MACHINE: PoolField[] = [
  { f: 'applicationQueueRequests', title: 'Waiting inside ASP.NET', counter: 'Requests In Application Queue', sub: '', zeroMsg: 'Nothing waited' },
  { f: 'blockedAsyncIORequests', title: 'Held by bandwidth limits', counter: 'Current Blocked Async I/O Requests', sub: '', zeroMsg: 'Nothing held' },
  { f: 'blockedAsyncIORequestsPerSec', title: 'New requests held by limits', counter: 'Total Blocked Async I/O Requests', sub: '', zeroMsg: 'Nothing held' }
];
const POOL_FIELDS = new Set(HTTP_FIELDS.map((x) => x.f));
/** ArrivalRate is a per-second rate (the recorder reads it as a PDH rate, the counter is "rate at which requests arrive"), but the
 * series answer gives it "count" because the key does not say so (the server's unit waits on BL-1003 P-03's live read). The card
 * says "requests/sec" for it; a unit the server sends other than "count" is kept as it is. */
export const poolFieldUnit = (f: string, unit: string): string => (f === 'arrivalRate' && unit === 'count' ? 'perSec' : unit);
const MACHINE_FIELDS = new Set(HTTP_MACHINE.map((x) => x.f));
/** The prototype draws the busiest 5 at first and up to 6 at a time. */
export const FIRST_POOLS = 5;
export const MAX_POOLS = 6;
/** The prototype's six line colours and shapes, as theme tokens (one colour and one dash per drawn pool). */
export const POOL_COLORS = ['var(--series-1)', 'var(--series-2)', 'var(--series-3)', 'var(--series-4)', 'var(--series-5)', 'var(--series-6)'];
export const POOL_DASHES = ['', '7 4', '2 4', '9 3 2 3', '14 4', '4 3'];

export interface HttpPool {
  name: string;
  sites: string[];
  sitesMore: number;
  series: Record<string, SeriesPoint[]>;
  units: Record<string, string>;
  /** Highest queue size, oldest age and turned-away value in the window (the bucket highs). */
  peak: number;
  age: number;
  rej: number;
}
export interface HttpModel {
  present: boolean;
  pools: HttpPool[];
  machine: Record<string, SeriesPoint[]>;
  machineUnits: Record<string, string>;
  times: number[];
  bucketMs: number;
  /** The http group was asked for but no sample of the window had it (the recorder could not read the counters). */
  unreadable: boolean;
}

/** The sites of a pool from the queue line's label (the server writes "..., used by site X)" or "..., used by sites A, B and C)"). */
export function poolSites(label: string): { sites: string[]; more: number } {
  const many = /, used by sites (.+) and (\d+) more\)$/.exec(label);
  if (many) return { sites: many[1].split(', '), more: Number(many[2]) };
  const list = /, used by sites (.+) and ([^,]+)\)$/.exec(label);
  if (list) return { sites: [...list[1].split(', '), list[2]], more: 0 };
  const one = /, used by site (.+)\)$/.exec(label);
  if (one) return { sites: [one[1]], more: 0 };
  return { sites: [], more: 0 };
}
export const sitesWords = (p: Pick<HttpPool, 'sites' | 'sitesMore'>): string => T.sites(p.sites, p.sitesMore);
export const poolWithSites = (p: HttpPool): string => { const s = sitesWords(p); return s ? p.name + ' ' + s : p.name; };
export const sharesQueue = (p: HttpPool): boolean => p.sites.length + p.sitesMore > 1;

const high = (pts: SeriesPoint[] | undefined): number => (pts ?? []).reduce((m, p) => Math.max(m, p[3]), 0);

export function httpPoolsModel(a: SeriesAnswer | null): HttpModel {
  const empty: HttpModel = { present: false, pools: [], machine: {}, machineUnits: {}, times: [], bucketMs: 0, unreadable: false };
  if (!a) return empty;
  const pools = new Map<string, HttpPool>();
  const machine: Record<string, SeriesPoint[]> = {};
  const machineUnits: Record<string, string> = {};
  for (const l of a.lines) {
    if (l.group !== 'http' || !l.key.startsWith('http.')) continue;
    const rest = l.key.slice('http.'.length);
    if (MACHINE_FIELDS.has(rest)) { machine[rest] = l.points; machineUnits[rest] = l.unit; continue; }
    const dot = rest.lastIndexOf('.');
    if (dot <= 0) continue;
    const f = rest.slice(dot + 1), name = rest.slice(0, dot);
    if (!POOL_FIELDS.has(f)) continue;
    let p = pools.get(name);
    if (!p) { p = { name, sites: [], sitesMore: 0, series: {}, units: {}, peak: 0, age: 0, rej: 0 }; pools.set(name, p); }
    p.series[f] = l.points;
    p.units[f] = poolFieldUnit(f, l.unit);
    if (f === 'currentQueueSize') { const s = poolSites(l.label); p.sites = s.sites; p.sitesMore = s.more; }
  }
  for (const p of pools.values()) {
    p.peak = high(p.series.currentQueueSize);
    p.age = high(p.series.maxQueueItemAge);
    p.rej = high(p.series.rejectedRequests);
  }
  const ranked = [...pools.values()].sort((x, y) => y.peak - x.peak || y.age - x.age || (x.name < y.name ? -1 : x.name > y.name ? 1 : 0));
  const step = Math.max(1, a.bucketSeconds) * 1000;
  const s = Date.parse(a.start), e = Date.parse(a.end);
  const times = Number.isFinite(s) && Number.isFinite(e) && e > s ? Array.from({ length: Math.min(5000, Math.ceil((e - s) / step)) }, (_, i) => s + i * step) : [];
  const cover = a.groups.find((g) => g.group === 'http');
  const present = ranked.length > 0 || Object.keys(machine).length > 0;
  return { present, pools: ranked, machine, machineUnits, times, bucketMs: step, unreadable: !present && !!cover && cover.read === 0 && cover.missing > 0 };
}

/** The pools drawn at first: the busiest five. */
export const firstPools = (m: HttpModel): string[] => m.pools.slice(0, FIRST_POOLS).map((p) => p.name);
/** "Show only queueing pools": the queueing pools, busiest first, up to six; the busiest five when none queued. */
export function queueingPools(m: HttpModel, range: string): { names: string[]; answer: string } {
  const top = m.pools.filter((p) => p.peak > 0).slice(0, MAX_POOLS);
  if (!top.length) return { names: firstPools(m), answer: T.quickNone(range) };
  return { names: top.map((p) => p.name), answer: T.quickSome(top.length, top.map((p) => p.name + ' (' + num(p.peak) + ')').join(', ')) };
}

/** A number as the cards write it: whole numbers as they are, others with one decimal. */
export const num = (v: number): string => Number.isInteger(v) ? String(v) : (Math.round(v * 10) / 10).toString();
/** The unit of a pool strip: from the first pool that has the line, else the field's own (a pool without the line has no unit). */
export const stripUnit = (m: Pick<HttpModel, 'pools'>, f: string): string => m.pools.find((p) => p.units[f])?.units[f] ?? poolFieldUnit(f, 'count');
/** The words for a unit of the series answer, beside a strip title. */
export function unitWords(unit: string | undefined): string {
  switch (unit) {
    case 'ms': return 'ms';
    case 'sec': return 'seconds';
    case 'perSec': return 'requests/sec';
    default: return 'requests';
  }
}
/** A value with its unit, for sentences ("The oldest waited 20 ms."). */
export function withUnit(v: number, unit: string | undefined): string {
  if (unit === 'ms') return num(v) + ' ms';
  if (unit === 'sec') return num(v) + ' s';
  if (unit === 'perSec') return num(v) + ' a second';
  return num(v);
}

/** The value of a line at one bucket start, or null when that bucket has no reading (a gap, never a zero). */
export function valueAt(pts: SeriesPoint[] | undefined, t: number): number | null {
  if (!pts) return null;
  let lo = 0, hi = pts.length - 1;
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    if (pts[mid][0] === t) return pts[mid][1];
    if (pts[mid][0] < t) lo = mid + 1; else hi = mid - 1;
  }
  return null;
}

/** The Numbers table of one line: last, average, lowest, highest and when (bucket highs for the highest). */
export function lineStats(pts: SeriesPoint[] | undefined, lastBucket: number | null): { last: number | null; avg: number | null; low: number | null; high: number | null; highAt: number | null } {
  const p = pts ?? [];
  if (!p.length) return { last: null, avg: null, low: null, high: null, highAt: null };
  let sum = 0, low = Infinity, hi = -Infinity, at = p[0][0];
  for (const x of p) { sum += x[1]; low = Math.min(low, x[2]); if (x[3] > hi) { hi = x[3]; at = x[0]; } }
  const tail = p[p.length - 1];
  return { last: lastBucket === null || tail[0] >= lastBucket ? tail[1] : null, avg: Math.round((sum / p.length) * 10) / 10, low, high: hi, highAt: at };
}

/** A strip is "flat at zero" when every reading is 0; a strip with no reading at all is not (it says so in words). */
export const flatZero = (lines: Array<SeriesPoint[] | undefined>): boolean => {
  let any = false;
  for (const pts of lines) for (const p of pts ?? []) { any = true; if (p[3] !== 0) return false; }
  return any;
};
export const noReading = (lines: Array<SeriesPoint[] | undefined>): boolean => lines.every((pts) => !(pts ?? []).length);

/** True when the pool's queue-size line was read and stayed at 0: only then does an empty oldest-age line mean "nothing was waiting"
 * (an age line can also be empty because it was not read, while requests waited). */
export const neverWaited = (p: HttpPool): boolean => flatZero([p.series.currentQueueSize]);

/** The oldest-age strip's "No line here: nothing was waiting." holds only when every pool of the selection never waited. */
export const ageCaptionHolds = (m: HttpModel, sel: string[]): boolean => {
  const pools = m.pools.filter((p) => sel.includes(p.name));
  return pools.length > 0 && pools.every(neverWaited);
};

/** The pools of the selection whose oldest-age line is empty while another pool drew one ("No line for OrdersPool: ..."), counting
 * only pools whose queue size stayed at 0 (for any other pool "nothing was waiting" would not be true). */
export function ageGapNote(m: HttpModel, sel: string[]): string | null {
  const pools = m.pools.filter((p) => sel.includes(p.name));
  const empty = pools.filter((p) => !(p.series.maxQueueItemAge ?? []).length);
  if (!empty.length || empty.length === pools.length) return null;
  const none = empty.filter(neverWaited);
  if (!none.length) return null;
  return T.gapNote(none.length === 1 ? none[0].name : T.gapPools(none.length));
}

export type Tone = 'bad' | 'warn' | 'good';
/** The status line of the first card, as the prototype's statusLine writes it: turned away first, then waiting, then nothing. */
export function poolStatus(m: HttpModel, when: (ms: number) => string, range: string, lastBucket: number | null): { tone: Tone; head: string; lines: string[] } {
  let rej: HttpPool | null = null, worst: HttpPool | null = null;
  for (const p of m.pools) {
    if (p.rej > 0 && (!rej || p.rej > rej.rej)) rej = p;
    if (!worst || p.peak > worst.peak) worst = p;
  }
  const atOf = (pts: SeriesPoint[] | undefined, v: number) => (pts ?? []).find((x) => x[3] === v)?.[0] ?? null;
  if (rej) {
    // The first reading above 0 in the window: true whether the counter is per reading or a running total (P-03 not proven yet).
    const at = (rej.series.rejectedRequests ?? []).find((x) => x[3] > 0)?.[0] ?? null;
    return { tone: 'bad', head: T.rejectedHead(poolWithSites(rej), at === null ? '' : when(at)), lines: [T.rejectedCount + T.queueReached(num(rej.peak))] };
  }
  if (worst && worst.peak > 0) {
    const sz = worst.series.currentQueueSize ?? [];
    const at = atOf(sz, worst.peak);
    const tail = sz[sz.length - 1];
    const now = tail && (lastBucket === null || tail[0] >= lastBucket) ? tail[1] : 0;
    let endAt = at ?? 0;
    for (let i = sz.length - 1; i >= 0; i--) {
      if (sz[i][3] > 0) { endAt = i + 1 < sz.length && sz[i + 1][3] === 0 ? sz[i + 1][0] : sz[i][0]; break; }
    }
    const head = now > 0
      ? T.waitingNow(poolWithSites(worst), num(now), num(worst.peak), at === null ? '' : when(at))
      : T.waitedEnded(poolWithSites(worst), num(worst.peak), at === null ? '' : when(at), when(endAt));
    return { tone: 'warn', head, lines: [T.oldest(withUnit(worst.age, worst.units.maxQueueItemAge)), T.usually] };
  }
  return { tone: 'good', head: T.nothingWaited(range), lines: [] };
}

/** The second card: all three machine-wide lines at 0, or not. A line with no reading is not a 0, so "all at 0" needs all three read. */
export const machineAllZero = (m: HttpModel): boolean => machineState(m) === 'zero';
/** zero: all three read and never above 0. some: a line went above 0. unread: nothing above 0, but a line has no reading. */
export function machineState(m: HttpModel): 'zero' | 'some' | 'unread' {
  if (HTTP_MACHINE.some((x) => (m.machine[x.f] ?? []).some((p) => p[3] !== 0))) return 'some';
  return HTTP_MACHINE.every((x) => (m.machine[x.f] ?? []).length > 0) ? 'zero' : 'unread';
}
/** Whether the server has IIS queues to chart at all: no http lines and the group read with nothing in it. */
export function noIis(a: SeriesAnswer | null, m: HttpModel): boolean {
  if (!a || m.present) return false;
  const cover = a.groups.find((g) => g.group === 'http');
  return !!cover && cover.read > 0;
}
