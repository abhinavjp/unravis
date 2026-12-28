// The row lists of the series answer (slow Redis commands, Redis latency spikes, MongoDB operations; BL-1120). Read from the same
// route the AI tool blackbox_get_events uses ("rows": true). Everything here is recorded text: shown as plain text only.

/** The longest range the lists are asked for, the same as blackbox_get_events: the server holds every reading of the range at once. */
export const ROWS_MAX_MS = 24 * 3_600_000;

export interface SlowRow { t: number; command: string; durationMs: number }
export interface SpikeRow { t: number; event: string; lastMs: number; maxMs: number }
export interface MongoRow { t: number; op: string; plan: string; secs: number; waiting: boolean; yields: number }
/** rows: there are some. none: recorded, nothing slow. notRead: the recorder said it could not read the server. notRecorded: no reading at all. */
export type RowState = 'rows' | 'none' | 'notRead' | 'notRecorded';
export interface RowsView {
  slow: SlowRow[]; spikes: SpikeRow[]; mongo: MongoRow[];
  total: { slow: number; spikes: number; mongo: number };
  redisState: RowState; spikeState: RowState; mongoState: RowState;
  truncated: boolean; incomplete: boolean;
}

const isObj = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v);
const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);
const num = (v: unknown): number => (typeof v === 'number' && Number.isFinite(v) && v >= 0 ? v : 0);
const word = (v: unknown): string => (typeof v === 'string' && v ? v.slice(0, 64) : 'other');
const at = (v: unknown): number => (typeof v === 'string' ? Date.parse(v) : NaN);

/** The lists of one series answer, or null when the answer holds none (never invented). */
export function readRows(v: unknown): RowsView | null {
  if (!isObj(v) || !isObj(v.rows)) return null;
  const r = v.rows;
  const rows = <T extends { t: number }>(src: unknown, make: (o: Record<string, unknown>) => T): T[] =>
    list(src).filter(isObj).map(make).filter((x) => Number.isFinite(x.t));
  const slow = rows(r.slowCommands, (o) => ({ t: at(o.t), command: word(o.command), durationMs: num(o.durationMs) }));
  const spikes = rows(r.latencySpikes, (o) => ({ t: at(o.t), event: word(o.event), lastMs: num(o.lastMs), maxMs: num(o.maxMs) }));
  const mongo = rows(r.mongoOperations, (o) => ({
    t: at(o.firstSeen), op: word(o.op), plan: typeof o.plan === 'string' ? o.plan.slice(0, 32) : '', secs: num(o.secs), waiting: o.waiting === true, yields: num(o.yields)
  }));
  const counts = isObj(r.counts) ? r.counts : {};
  const notRead = list(v.notRead);
  const recorded = (group: string) => list(v.groups).some((g) => isObj(g) && g.group === group && num(g.read) > 0);
  const state = (n: number, kind: 'redis' | 'mongo', group: string): RowState =>
    n ? 'rows' : notRead.includes(kind) ? 'notRead' : recorded(group) ? 'none' : 'notRecorded';
  const read = isObj(v.read) ? v.read : {};
  return {
    slow, spikes, mongo,
    total: { slow: Math.max(slow.length, num(counts.slowCommands)), spikes: Math.max(spikes.length, num(counts.latencySpikes)), mongo: Math.max(mongo.length, num(counts.mongoOperations)) },
    redisState: state(slow.length, 'redis', 'redis'), spikeState: state(spikes.length, 'redis', 'redis'), mongoState: state(mongo.length, 'mongo', 'mongoOps'),
    truncated: r.truncated === true, incomplete: list(read.dropped).length > 0 || list(read.missing).length > 0 || at(v.coveredFrom) > at(v.start)
  };
}

export const msWords = (ms: number): string => (ms >= 1000 ? (ms / 1000).toFixed(ms >= 10_000 ? 0 : 1) + ' s' : (ms >= 10 ? Math.round(ms) : Math.round(ms * 10) / 10) + ' ms');
