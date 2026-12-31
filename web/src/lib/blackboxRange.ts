/**
 * Any From/To range in the Blackbox charts, with no DOM: what the typed stamps mean, how a long range is cut into bounded
 * reads on one bucket grid (newest first), and how the answers are joined back into one. One read holds only so much, so a
 * long range is many ordinary reads; a part that was not read stays "not loaded", never "not recorded".
 */
import { joinSqlTop } from './blackboxSqlTop';
import { alignedRequest, type SeriesAnswer, type SeriesEventId, type SeriesEventProvider, type SeriesGap, type SeriesLine, type SeriesPoint, type SeriesProc, type SeriesTargetState } from './blackboxSeries';
import { joinSqlCards } from './blackboxSqlChecks';
import type { SeriesSql } from './blackboxSqlNames';
import { parseStamp } from './tracing/pickerModel';
import { wallToUtc } from './zoneStamp';

export type RangeError = 'missing' | 'invalid' | 'order' | 'future';
export type ParsedRange = { startMs: number; endMs: number; error?: undefined } | { error: RangeError };

/** From and To as the wall clock of `zone` (`YYYY-MM-DDTHH:mm`). A To in the future is read up to now. */
export function parseRange(from: string, to: string, zone: string, now: number): ParsedRange {
  if (!from || !to) return { error: 'missing' };
  const at = (wall: string): number => (Number.isFinite(parseStamp(wall)) ? parseStamp(wallToUtc(wall, zone)) : NaN);
  const startMs = at(from), endMs = at(to);
  const year = (s: string): number => Number(s.slice(0, 4));
  if (!Number.isFinite(startMs) || !Number.isFinite(endMs) || year(from) < 1970 || year(to) < 1970) return { error: 'invalid' };
  if (startMs >= endMs) return { error: 'order' };
  if (startMs >= now) return { error: 'future' };
  return { startMs, endMs: Math.min(endMs, now) };
}

/** The longest stretch one read is asked for: well inside what a read holds at the recorder's fastest usual cadence. */
export const CHUNK_MS = 24 * 3_600_000;

export interface Chunk { startMs: number; endMs: number; points: number }
export interface RangePlan {
  /** The range the chart's axis shows: what the person asked for. */
  fromMs: number; toMs: number; bucketSeconds: number;
  /** The reads, newest first. */
  chunks: Chunk[];
}

/**
 * The reads for [fromMs, toMs]. Only the part that can hold a reading (oldestMs to newestMs) is read, and the bucket size
 * comes from that part, so a very early From does not flatten the saved days. A readable part of a day or less is one
 * request, exactly as before.
 */
export function planRange(fromMs: number, toMs: number, intervalSeconds: number, maxPoints: number, saved: { oldestMs?: number; newestMs?: number } = {}): RangePlan {
  let start = Math.max(fromMs, saved.oldestMs ?? fromMs);
  let end = Math.min(toMs, saved.newestMs !== undefined ? saved.newestMs + 1000 : toMs);
  // Wholly outside what is saved: one read says so, however long the range is.
  const outside = !(start < end);
  if (outside) { start = fromMs; end = toMs; }
  const whole = alignedRequest(start, end, intervalSeconds, maxPoints);
  const plan = { fromMs, toMs, bucketSeconds: whole.bucketSeconds };
  if (outside || end - start <= CHUNK_MS) return { ...plan, chunks: [{ startMs: whole.startMs, endMs: whole.endMs, points: whole.points }] };
  const step = whole.bucketSeconds * 1000;
  const per = Math.max(1, Math.floor(CHUNK_MS / step));
  const chunks: Chunk[] = [];
  // The grid hangs from the readable end, never rounded up past now: the server would cut a future end and change the bucket.
  for (let at = end; at > start;) {
    const points = Math.min(per, Math.ceil((at - start) / step));
    chunks.push({ startMs: at - points * step, endMs: at, points });
    at -= points * step;
  }
  return { ...plan, chunks };
}

export interface Segment { kind: 'saved' | 'none' | 'unloaded'; startMs: number; endMs: number }

/**
 * [fromMs, toMs] as the coverage strip shows it: no recording before the oldest saved reading and in the gaps, not loaded
 * before loadedFromMs, saved elsewhere. An unread stretch is never called "no recording".
 */
export function coverageSegments(fromMs: number, toMs: number, loadedFromMs: number, oldestMs: number | null, gaps: Array<{ from: string; to: string }>): Segment[] {
  const out: Segment[] = [];
  const add = (kind: Segment['kind'], a: number, b: number) => {
    const startMs = Math.max(a, out.length ? out[out.length - 1].endMs : fromMs), endMs = Math.min(b, toMs);
    if (endMs <= startMs) return;
    const last = out[out.length - 1];
    if (last && last.kind === kind) last.endMs = endMs; else out.push({ kind, startMs, endMs });
  };
  const oldest = oldestMs ?? fromMs;
  add('none', fromMs, oldest);
  const loaded = Math.max(loadedFromMs, oldest, fromMs);
  add('unloaded', fromMs, loaded);
  for (const g of [...gaps].sort((a, b) => Date.parse(a.from) - Date.parse(b.from))) {
    add('saved', loaded, Date.parse(g.from));
    add('none', Math.max(loaded, Date.parse(g.from)), Date.parse(g.to));
  }
  add('saved', loaded, toMs);
  return out;
}

/** True when the read left saved time at the start of the chunk unread. */
export const chunkCutShort = (c: Chunk, a: Pick<SeriesAnswer, 'coveredFrom'>): boolean => !!a.coveredFrom && Date.parse(a.coveredFrom) > c.startMs;

/** A chunk that did not fit one read, as two halves on the same grid, newer first; null when it is already one bucket. */
export function splitChunk(c: Chunk): [Chunk, Chunk] | null {
  if (c.points < 2) return null;
  const older = Math.floor(c.points / 2), newer = c.points - older;
  const mid = c.startMs + ((c.endMs - c.startMs) / c.points) * older;
  return [{ startMs: mid, endMs: c.endMs, points: newer }, { startMs: c.startMs, endMs: mid, points: older }];
}

/** How many intervals apart two readings are before the server calls it a gap (blackbox.LateIntervals). */
const LATE_INTERVALS = 3;
const MAX_PROCESSES = 8; // as many as one answer carries

function sumBy<T>(rows: T[], key: (r: T) => string, add: (into: T, r: T) => void, copy: (r: T) => T): T[] {
  const out = new Map<string, T>();
  for (const r of rows) {
    const had = out.get(key(r));
    if (had) add(had, r); else out.set(key(r), copy(r));
  }
  return [...out.values()];
}
const once = <T>(rows: T[], key: (r: T) => string): T[] => sumBy(rows, key, () => {}, (r) => r);

function joinSql(parts: SeriesSql[]): SeriesSql | undefined {
  if (!parts.length) return undefined;
  return parts.reduce((a, b) => ({
    ...joinSqlTop(a, b),
    files: a.files + b.files, samples: a.samples + b.samples, missing: a.missing + b.missing, dropped: a.dropped + b.dropped, corrupt: a.corrupt + b.corrupt,
    torn: a.torn + b.torn, truncated: a.truncated + b.truncated, locked: a.locked || b.locked, unsupported: a.unsupported || b.unsupported,
    limited: a.limited || b.limited, newer: a.newer || b.newer, failed: a.failed || b.failed,
    checks: joinSqlCards([a.checks, b.checks]), cpuPoints: a.cpuPoints || b.cpuPoints ? [...(a.cpuPoints ?? []), ...(b.cpuPoints ?? [])] : undefined
  }));
}

/** One hole seen by two parts comes back twice, each cut at its own part's start: join the overlapping ones of one cause. */
function joinGaps(rows: SeriesGap[]): SeriesGap[] {
  const out: SeriesGap[] = [];
  for (const g of [...rows].sort((a, b) => Date.parse(a.from) - Date.parse(b.from))) {
    const had = out.find((o) => o.cause === g.cause && Date.parse(g.from) < Date.parse(o.to));
    if (!had) { out.push({ ...g }); continue; }
    if (Date.parse(g.to) > Date.parse(had.to)) had.to = g.to;
    had.seconds = Math.floor((Date.parse(had.to) - Date.parse(had.from)) / 1000);
  }
  return out;
}

/**
 * The answers for adjacent chunks, as one. Parts may arrive in any order. coveredFrom becomes the start of the unbroken
 * loaded run that reaches the newest part. A process outside one chunk's busiest programs has no points for that chunk.
 */
export function mergeAnswers(loaded: Array<{ chunk: Chunk; answer: SeriesAnswer }>): SeriesAnswer | null {
  if (!loaded.length) return null;
  const parts = [...loaded].sort((a, b) => a.chunk.startMs - b.chunk.startMs);
  const answers = parts.map((p) => p.answer);
  if (answers.length === 1) return answers[0];
  // Different point widths cannot be joined into one line.
  if (answers.some((a) => a.bucketSeconds !== answers[0].bucketSeconds)) return null;
  const newest = answers[answers.length - 1];
  const all = <T>(pick: (a: SeriesAnswer) => T[]): T[] => answers.flatMap(pick);

  // A hole across a chunk edge is seen by neither read; it is one only across parts that were both read in full.
  const limit = LATE_INTERVALS * (newest.intervalSeconds || 15) * 1000;
  const across: SeriesGap[] = [];
  let lastMs: number | null = null;
  let coveredFromMs = parts[0].chunk.startMs;
  parts.forEach(({ chunk, answer }, i) => {
    const cut = chunkCutShort(chunk, answer);
    const joined = i > 0 && parts[i - 1].chunk.endMs === chunk.startMs && !cut;
    if (i > 0 && !joined) { lastMs = null; coveredFromMs = chunk.startMs; }
    if (cut) coveredFromMs = Date.parse(answer.coveredFrom!);
    if (lastMs !== null && answer.first && Date.parse(answer.first) - lastMs > limit) {
      across.push({ from: new Date(lastMs).toISOString(), to: answer.first, seconds: Math.floor((Date.parse(answer.first) - lastMs) / 1000), cause: 'late' });
    }
    if (answer.last) lastMs = Date.parse(answer.last);
  });
  const gaps = joinGaps([...all((a) => a.gaps), ...across]);

  const lines = sumBy<SeriesLine>(all((a) => a.lines), (l) => l.key, (into, l) => { into.points.push(...l.points); into.label = l.label; }, (l) => ({ ...l, points: [...l.points] }));
  const processes = sumBy<SeriesProc>(all((a) => a.processes), (p) => p.name, (into, p) => {
    into.peakCpuPct = Math.max(into.peakCpuPct, p.peakCpuPct);
    into.cpu.push(...p.cpu); into.workingSet.push(...p.workingSet); into.privateBytes.push(...p.privateBytes);
  }, (p) => ({ ...p, cpu: [...p.cpu], workingSet: [...p.workingSet], privateBytes: [...p.privateBytes] }))
    .sort((a, b) => b.peakCpuPct - a.peakCpuPct || (a.name < b.name ? -1 : 1))
    .slice(0, MAX_PROCESSES);
  const byTime = (p: SeriesPoint, q: SeriesPoint) => p[0] - q[0];
  for (const l of lines) l.points.sort(byTime);

  const eventIds = sumBy<SeriesEventId>(all((a) => a.eventIds), (e) => `${e.channel}/${e.eventId}/${e.level}`, (into, e) => { into.count += e.count; }, (e) => ({ ...e }))
    .sort((a, b) => b.count - a.count || a.eventId - b.eventId || a.channel - b.channel || a.level - b.level);
  // The rows split by source (BL-1141): one per channel, event id, level and source, with the earliest first and the latest last time.
  const eventProviders = answers.some((a) => a.eventProviders) ? sumBy<SeriesEventProvider>(all((a) => a.eventProviders ?? []), (e) => `${e.channel}/${e.eventId}/${e.level}/${e.provider ?? 0}`, (into, e) => {
    into.count += e.count;
    if (e.firstAt && (!into.firstAt || Date.parse(e.firstAt) < Date.parse(into.firstAt))) into.firstAt = e.firstAt;
    if (e.lastAt && (!into.lastAt || Date.parse(e.lastAt) > Date.parse(into.lastAt))) into.lastAt = e.lastAt;
  }, (e) => ({ ...e }))
    .sort((a, b) => b.count - a.count || a.eventId - b.eventId || (a.provider ?? 0) - (b.provider ?? 0) || a.channel - b.channel || a.level - b.level) : undefined;
  const groups = sumBy(all((a) => a.groups), (g) => g.group, (into, g) => {
    into.read += g.read; into.missing += g.missing; into.slow += g.slow; into.busy += g.busy;
    if (g.partial !== undefined) into.partial = (into.partial ?? 0) + g.partial;
    // BL-1008f: the readings that named the group as not applying here, so a long range still says "none installed".
    if (g.absent !== undefined) into.absent = (into.absent ?? 0) + g.absent;
    if (g.unread?.length) into.unread = [...new Set([...(into.unread ?? []), ...g.unread])];
  }, (g) => ({ ...g }));
  const targetStates = sumBy<SeriesTargetState>(all((a) => a.targetStates ?? []), (t) => `${t.kind}/${t.name}/${t.state}`, (into, t) => { into.samples += t.samples; }, (t) => ({ ...t }))
    .sort((a, b) => a.kind.localeCompare(b.kind) || a.name.localeCompare(b.name) || a.state.localeCompare(b.state));
  const names = (pick: (a: SeriesAnswer) => string[] | null): string[] | null => {
    const out = [...new Set(answers.flatMap((a) => pick(a) ?? []))];
    return out.length ? out : null;
  };
  const sum = (pick: (a: SeriesAnswer) => number): number => answers.reduce((n, a) => n + pick(a), 0);

  return {
    ...newest,
    start: parts[0].answer.start,
    coveredFrom: new Date(coveredFromMs).toISOString(),
    samples: sum((a) => a.samples),
    first: answers.find((a) => a.first)?.first,
    last: [...answers].reverse().find((a) => a.last)?.last,
    lines, processes, eventIds, eventProviders, groups, gaps, targetStates,
    hostBreaks: once(all((a) => a.hostBreaks ?? []), (g) => g.from),
    markers: once(all((a) => a.markers), (m) => `${m.t}/${m.kind}/${m.detail ?? ''}`).sort((a, b) => Date.parse(a.t) - Date.parse(b.t)),
    dumps: once(all((a) => a.dumps), (d) => d.name).sort((a, b) => Date.parse(b.mtime) - Date.parse(a.mtime)),
    truncated: answers.some((a) => a.truncated),
    sql: joinSql(answers.flatMap((a) => (a.sql ? [a.sql] : []))),
    read: { files: sum((a) => a.read.files), samples: sum((a) => a.read.samples), torn: sum((a) => a.read.torn), dropped: names((a) => a.read.dropped), missing: names((a) => a.read.missing) }
  };
}
