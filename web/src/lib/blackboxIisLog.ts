// The "IIS request logs" group of Open charts (BL-1002, BL-AUD-076), as pure functions over the series answer: one card per
// website from the iisLog.W3SVC<id>.<field> lines, the flag lines turned into plain reasons, the group lines (coverSec,
// omitted, leftOut*) turned into the window words and the left-out note. No DOM, no fetch: the same answer the rest of the
// charts view reads (POST /api/blackbox/{id}/series), so the screen and the doors (`unravis blackbox series --group iisLog`,
// MCP blackbox_get_series, Code mode unravis.blackbox_get_series) show the same numbers. A value that was not read is a gap,
// never a zero.
import type { SeriesAnswer, SeriesGroupCover, SeriesLine, SeriesPoint } from './blackboxSeries';
import { IIS_LOG_TEXT as T } from './copy/blackboxIisLogCopy';

export const IIS_LOG_GROUP = 'iisLog';
const SITE_KEY = /^iisLog\.(W3SVC\d{1,9})\.([A-Za-z0-9]+)$/;

export type IisUnit = 'count' | 'ms' | 'bytes';
export type IisColor = 'teal' | 'red' | 'blue' | 'amber' | 'green' | 'violet' | 'grey';
export interface IisField { k: string; unit: IisUnit; strip: string; name: string; short: string; mean: string; color: IisColor; dash: string }

/** Every number of a site, in the order the prototype lists them (its FIELDS table). */
export const IIS_FIELDS: IisField[] = [
  { k: 'requests', unit: 'count', strip: 'req', name: 'Requests', short: 'Requests', mean: 'Requests logged in each reading.', color: 'teal', dash: '' },
  { k: 'status5xx', unit: 'count', strip: 'fail', name: 'Server errors (5xx)', short: 'Server errors', mean: 'Requests the server answered with an error (5xx).', color: 'red', dash: '6 3' },
  { k: 'p95Ms', unit: 'ms', strip: 'time', name: 'Slowest 5%', short: 'Slowest 5%', mean: '95 of 100 requests were quicker. The line shows at most this long (95th percentile of time-taken).', color: 'blue', dash: '6 3' },
  { k: 'maxMs', unit: 'ms', strip: 'time', name: 'Slowest request', short: 'Slowest', mean: 'The longest time-taken in each reading.', color: 'red', dash: '8 3 2 3' },
  { k: 'over1s', unit: 'count', strip: 'slow', name: 'Slower than 1 second', short: 'Over 1 s', mean: 'Requests that took longer than 1 second.', color: 'blue', dash: '' },
  { k: 'over5s', unit: 'count', strip: 'slow', name: 'Slower than 5 seconds', short: 'Over 5 s', mean: 'Requests that took longer than 5 seconds.', color: 'amber', dash: '6 3' },
  { k: 'status4xx', unit: 'count', strip: 'fail', name: 'Visitor errors (4xx)', short: 'Visitor errors', mean: 'Requests the server refused because of what the visitor asked for (4xx).', color: 'amber', dash: '' },
  { k: 'over30s', unit: 'count', strip: 'slow', name: 'Slower than 30 seconds', short: 'Over 30 s', mean: 'Requests that took longer than 30 seconds.', color: 'red', dash: '2 3' },
  { k: 'p99Ms', unit: 'ms', strip: 'time', name: 'Slowest 1%', short: 'Slowest 1%', mean: '99 of 100 requests were quicker. The line shows at most this long (99th percentile of time-taken).', color: 'amber', dash: '2 3' },
  { k: 'status2xx', unit: 'count', strip: 'req', name: 'Succeeded (2xx)', short: 'Succeeded', mean: 'Requests that worked (2xx).', color: 'green', dash: '6 3' },
  { k: 'status3xx', unit: 'count', strip: 'req', name: 'Redirected (3xx)', short: 'Redirected', mean: 'Requests sent on to another address (3xx).', color: 'blue', dash: '2 3' },
  { k: 'status500', unit: 'count', strip: 'code', name: 'Error 500', short: '500', mean: 'Requests that got an internal server error (500).', color: 'red', dash: '' },
  { k: 'status502', unit: 'count', strip: 'code', name: 'Bad gateway (502)', short: '502', mean: 'Requests that got a bad gateway error (502).', color: 'violet', dash: '6 3' },
  { k: 'status503', unit: 'count', strip: 'code', name: 'Unavailable (503)', short: '503', mean: 'Requests that got a service unavailable error (503).', color: 'blue', dash: '2 3' },
  { k: 'status504', unit: 'count', strip: 'code', name: 'Gateway timeout (504)', short: '504', mean: 'Requests that got a gateway timeout (504).', color: 'amber', dash: '8 3 2 3' },
  { k: 'p50Ms', unit: 'ms', strip: 'time', name: 'Typical request', short: 'Typical', mean: 'Half of the timed requests were quicker than this (median of time-taken).', color: 'teal', dash: '' },
  { k: 'timed', unit: 'count', strip: 'health', name: 'Requests with a time', short: 'With a time', mean: 'Requests whose log line had a time-taken value.', color: 'grey', dash: '' },
  { k: 'skipped', unit: 'count', strip: 'health', name: 'Lines not read', short: 'Not read', mean: 'Log lines the recorder could not read.', color: 'amber', dash: '6 3' },
  { k: 'behindBytes', unit: 'bytes', strip: 'bytes', name: 'Log not read yet', short: 'Not read yet', mean: 'Size of the log the recorder has not read yet.', color: 'violet', dash: '' }
];
export const IIS_FIELD: Record<string, IisField> = Object.fromEntries(IIS_FIELDS.map((f) => [f.k, f]));

export interface IisStrip { id: string; title: string; keys: string[] }
export const IIS_STRIPS: IisStrip[] = [
  { id: 'req', title: 'Requests', keys: ['requests', 'status2xx', 'status3xx'] },
  { id: 'fail', title: 'Failed requests', keys: ['status4xx', 'status5xx'] },
  { id: 'code', title: 'Server error codes', keys: ['status500', 'status502', 'status503', 'status504'] },
  { id: 'slow', title: 'Slow requests', keys: ['over1s', 'over5s', 'over30s'] },
  { id: 'time', title: 'Response time', keys: ['p50Ms', 'p95Ms', 'p99Ms', 'maxMs'] },
  { id: 'health', title: 'Reading the log', keys: ['timed', 'skipped'] },
  { id: 'bytes', title: 'Log not read yet', keys: ['behindBytes'] }
];
/** The "More lines" toggles of a card. */
export const IIS_MORE: Array<{ id: string; label: string; keys: string[] }> = [
  { id: 'ok', label: 'Succeeded and redirected', keys: ['status2xx', 'status3xx'] },
  { id: 'codes', label: 'Exact error codes', keys: ['status500', 'status502', 'status503', 'status504'] },
  { id: 'slow', label: 'Slow requests', keys: ['over1s', 'over5s', 'over30s'] },
  { id: 'health', label: 'Reading health', keys: ['timed', 'skipped', 'behindBytes'] }
];
/** The lines a card draws at first: requests, failed requests and response time. */
export const IIS_USUAL = ['requests', 'status4xx', 'status5xx', 'p50Ms', 'p95Ms', 'p99Ms', 'maxMs'];
/** The lines of "Only slow-or-failing lines" (the prototype's chip names them). */
export const IIS_QUICK = ['requests', 'status5xx', 'p95Ms', 'over5s'];

export type IisShape = 'ring' | 'diamond' | 'square' | 'triangle' | 'cross';
export interface IisFlag { k: string; name: string; shape: IisShape; text: string }
/** The six flags, one plain sentence each (REQ-010): used by the card note, the gap reason and the lane tooltip. */
export const IIS_FLAGS: IisFlag[] = [
  { k: 'flagReset', name: 'Reset', shape: 'ring', text: 'The recorder just started reading this log, so nothing was counted yet.' },
  { k: 'flagRollover', name: 'New day', shape: 'diamond', text: "IIS started a new day's log file." },
  { k: 'flagNoTimeTaken', name: 'No times', shape: 'square', text: 'This log has no time-taken column, so there are counts but no times.' },
  { k: 'flagLayoutUnverified', name: 'Layout unconfirmed', shape: 'square', text: "The log's column layout could not be confirmed, so only counts are shown." },
  { k: 'flagBehind', name: 'Catching up', shape: 'triangle', text: 'The recorder is catching up on a large log; the rest comes in the next readings.' },
  { k: 'flagUnreadable', name: 'Not readable', shape: 'cross', text: 'The recorder could not read this log (a missing permission, the file is gone, or its folder is a link).' }
];
export const IIS_FLAG: Record<string, IisFlag> = Object.fromEntries(IIS_FLAGS.map((f) => [f.k, f]));
/** Flags drawn as marks on the card's lane and listed under "Noted in this log". */
export const IIS_NOTED = ['flagReset', 'flagRollover', 'flagBehind'];

export interface IisSite {
  id: string;
  /** The site's name from the IIS configuration (the server's label carries it), or '' when the configuration gives none. */
  name: string;
  /** What the card shows: the name, else "Site 12". */
  title: string;
  series: Record<string, SeriesPoint[]>;
  /** Bucket start times (ms) at which each flag was set. */
  flags: Record<string, number[]>;
  /** Sum of the requests line over the window (busiest site first). */
  total: number;
  /** Fewer lines than a full site: the answer was cut at the server's cap. */
  cut: boolean;
}
export interface IisLeftOut { notDaily: number; off: number; central: number }
export interface IisModel {
  /** The group was read at least once in the window (any iisLog line, or its cover says so). */
  present: boolean;
  sites: IisSite[];
  /** Bucket start times (ms) of the window, from the answer. */
  times: number[];
  bucketMs: number;
  /** Seconds each reading covered (lowest and highest in the window); null when no reading said. */
  cover: { lo: number; hi: number } | null;
  /** The latest left-out counts the recorder wrote in the window; null when none (nothing left out, or an older recorder). */
  leftOut: IisLeftOut | null;
  /** Sites with logging on that were not read (over the site limit of 32), latest reading. */
  omitted: number;
  truncated: boolean;
  /** Time (ms) of the last bucket with any iisLog line; null when none. */
  lastAt: number | null;
}

const has = Object.prototype.hasOwnProperty;
const lastOf = (pts: SeriesPoint[] | undefined): number | null => (pts && pts.length ? pts[pts.length - 1][1] : null);

/** The site name in a server label "... (IIS site Default Web Site, W3SVC1)"; '' for "... (IIS W3SVC1)". */
export function siteNameOf(label: string, id: string): string {
  const tail = ', ' + id + ')';
  const at = label.lastIndexOf(' (IIS site ');
  if (at < 0 || !label.endsWith(tail)) return '';
  return label.slice(at + ' (IIS site '.length, label.length - tail.length).trim();
}
export const siteNumber = (id: string): string => id.replace(/^W3SVC/, '');
export const siteTitle = (id: string, name: string): string => name || T.siteTitle(siteNumber(id));
/** The full label of a card and its picker entry: the title with the W3SVC id beside it, "Shop (W3SVC91)" (BL-1045: the server's own
 * site label is the name plus its id; the prototype's cards show the title alone). */
export const siteFullLabel = (s: Pick<IisSite, 'id' | 'title'>): string => s.title + ' (' + s.id + ')';

/** The bucket start times of a window: start, start + bucket, ... (the answer's own grid). */
export function windowTimes(a: Pick<SeriesAnswer, 'start' | 'end' | 'bucketSeconds'>): number[] {
  const s = Date.parse(a.start), e = Date.parse(a.end), step = Math.max(1, a.bucketSeconds) * 1000;
  if (!Number.isFinite(s) || !Number.isFinite(e) || e <= s) return [];
  const n = Math.min(5000, Math.ceil((e - s) / step));
  return Array.from({ length: n }, (_, i) => s + i * step);
}

/** The model of the group from one series answer. */
export function iisLogModel(a: SeriesAnswer | null): IisModel {
  const empty: IisModel = { present: false, sites: [], times: [], bucketMs: 0, cover: null, leftOut: null, omitted: 0, truncated: false, lastAt: null };
  if (!a) return empty;
  const lines = a.lines.filter((l) => l.group === IIS_LOG_GROUP || l.key.startsWith(IIS_LOG_GROUP + '.'));
  const cov = a.groups.find((g) => g.group === IIS_LOG_GROUP);
  const by = new Map<string, IisSite>();
  let lastAt: number | null = null;
  // readAt: the newest reading of a counted line (flags mark events, not readings).
  let readAt: number | null = null;
  const seen = (pts: SeriesPoint[]) => { if (pts.length) lastAt = Math.max(lastAt ?? -Infinity, pts[pts.length - 1][0]); };
  for (const l of lines) {
    const m = SITE_KEY.exec(l.key);
    seen(l.points);
    if (l.points.length && !/\.flag[A-Z]/.test(l.key)) readAt = Math.max(readAt ?? -Infinity, l.points[l.points.length - 1][0]);
    if (!m) continue;
    const [, id, field] = m;
    let s = by.get(id);
    if (!s) { s = { id, name: '', title: '', series: {}, flags: {}, total: 0, cut: false }; by.set(id, s); }
    if (!s.name) s.name = siteNameOf(typeof l.label === 'string' ? l.label : '', id);
    if (field.startsWith('flag')) { if (has.call(IIS_FLAG, field)) s.flags[field] = l.points.filter((p) => p[3] > 0).map((p) => p[0]); }
    else if (has.call(IIS_FIELD, field)) s.series[field] = l.points;
  }
  const group = (k: string) => lines.find((l) => l.key === IIS_LOG_GROUP + '.' + k);
  const sites = [...by.values()];
  for (const s of sites) {
    s.title = siteTitle(s.id, s.name);
    s.total = (s.series.requests ?? []).reduce((t, p) => t + p[1], 0);
    // A site with counts but without its 4xx line lost lines to the cap (4xx is in the full set of every site that was read).
    s.cut = !!a.truncated && !!s.series.requests && !s.series.status4xx;
  }
  sites.sort((x, y) => y.total - x.total || Number(siteNumber(x.id)) - Number(siteNumber(y.id)));
  const cs = group('coverSec')?.points ?? [];
  const cover = cs.length ? { lo: Math.round(Math.min(...cs.map((p) => p[2]))), hi: Math.round(Math.max(...cs.map((p) => p[3]))) } : null;
  // A group count (left out, omitted) is current only when its last point is at the newest reading of the group: a site left out an
  // hour ago and read since must not still count as missing.
  const lo = (k: string) => { const pts = group(k)?.points; return pts?.length && pts[pts.length - 1][0] === readAt ? lastOf(pts) ?? 0 : 0; };
  const left = { notDaily: Math.round(lo('leftOutNotDaily')), off: Math.round(lo('leftOutOff')), central: Math.round(lo('leftOutCentral')) };
  return {
    present: lines.length > 0 || (cov?.read ?? 0) > 0,
    sites, times: windowTimes(a), bucketMs: Math.max(1, a.bucketSeconds) * 1000, cover,
    leftOut: left.notDaily + left.off + left.central > 0 ? left : null,
    omitted: Math.round(lo('omitted')), truncated: !!a.truncated, lastAt
  };
}

/** True when the line belongs to this group (the picker of the other groups leaves it out: the cards draw it). */
export const isIisLogLine = (l: Pick<SeriesLine, 'key' | 'group'>): boolean => l.group === IIS_LOG_GROUP || l.key.startsWith(IIS_LOG_GROUP + '.');

/** How many sites are left out (the badge counts them beside the sites read). */
export const leftOutCount = (lo: IisLeftOut | null): number => (lo ? lo.notDaily + lo.off + lo.central : 0);

/** The left-out note (D-1 A: the reason the recorder wrote). Null when the recorder wrote none. */
export function leftOutSentence(lo: IisLeftOut | null): string | null {
  if (!lo || !leftOutCount(lo)) return null;
  const parts: string[] = [];
  if (lo.notDaily) parts.push(T.leftOutNotDaily(lo.notDaily));
  if (lo.off) parts.push(T.leftOutOff(lo.off));
  if (lo.central) parts.push(T.leftOutCentral(lo.central));
  return T.leftOutPrefix + parts.join('. ') + '.';
}

/** The "No IIS websites were found" state: no site lines and no site left out. When every site was left out (no log file for today,
 * logging off), the cards are replaced by the badge and the left-out note with its How-to, never by "no websites were found". */
export const showsEmpty = (m: Pick<IisModel, 'sites' | 'leftOut'>): boolean => !m.sites.length && !leftOutCount(m.leftOut);

/** The badge: "3 sites read", or "1 of 4 sites read" when some sites are left out. */
export function badgeText(m: IisModel): string {
  const readable = m.sites.filter((s) => Object.keys(s.series).length).length;
  const total = m.sites.length + leftOutCount(m.leftOut);
  return readable === total ? T.sitesRead(total) : T.sitesReadOf(readable, total);
}

/** "Every 15 s." from the coverSec line; mixed readings say "Every 15 to 30 s." (D-4 A: counts are per reading). */
export function windowWords(m: Pick<IisModel, 'cover'>, fallbackSec: number): string {
  const c = m.cover ?? { lo: Math.round(fallbackSec), hi: Math.round(fallbackSec) };
  return T.every(Math.max(1, c.lo), Math.max(1, c.hi));
}

/** The value of a field at a bucket (average of the readings in it), or null when nothing was read there (a gap). */
export function valueAt(site: IisSite, key: string, t: number): number | null {
  const pts = site.series[key];
  if (!pts) return null;
  let lo = 0, hi = pts.length - 1;
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    if (pts[mid][0] === t) return pts[mid][1];
    if (pts[mid][0] < t) lo = mid + 1; else hi = mid - 1;
  }
  return null;
}

/** The highest value of a field in [from, to] and when (the bucket's highest reading, so a spike inside a long bucket shows). */
export function seriesMax(site: IisSite, key: string, from = -Infinity, to = Infinity): { val: number; at: number } | null {
  let best: { val: number; at: number } | null = null;
  for (const p of site.series[key] ?? []) {
    if (p[0] < from || p[0] > to) continue;
    if (!best || p[3] > best.val) best = { val: p[3], at: p[0] };
  }
  return best;
}

const fmtN = (v: number) => Math.round(v).toLocaleString('en-GB');
/** A value in the card's words: "1,234", "820 ms", "2.4 s", "3.1 MB". */
export function fieldValue(key: string, v: number): string {
  const u = IIS_FIELD[key]?.unit ?? 'count';
  if (u === 'ms') return v < 1000 ? fmtN(v) + ' ms' : (v / 1000).toFixed(v < 10000 ? 1 : 0) + ' s';
  if (u === 'bytes') { const mb = v / 1e6; return (mb < 10 ? mb.toFixed(1) : fmtN(mb)) + ' MB'; }
  return fmtN(v);
}

const anyFlag = (s: IisSite, k: string) => (s.flags[k]?.length ?? 0) > 0;
export const isUnreadable = (s: IisSite) => anyFlag(s, 'flagUnreadable');
export const isCountsOnly = (s: IisSite) => anyFlag(s, 'flagNoTimeTaken') || anyFlag(s, 'flagLayoutUnverified');
export const isBehind = (s: IisSite) => anyFlag(s, 'flagBehind');

/** The bucket where a site's spike is, by the prototype's limits (20 server errors, 5 over 5 s, 20 over 1 s, 1.5 s for the slowest 5%). */
export function siteSpike(s: IisSite, from = -Infinity, to = Infinity): number | null {
  const checks: Array<[string, number]> = [['status5xx', 20], ['over5s', 5], ['over1s', 20], ['p95Ms', 1500]];
  for (const [k, thr] of checks) {
    const m = seriesMax(s, k, from, to);
    if (m && m.val >= thr) return m.at;
  }
  return null;
}

export type IisTone = 'good' | 'warn' | 'bad' | 'idle';
/** The chip of a card: its state in a word, and the spike time when there is one. */
export function siteChip(s: IisSite, lastBucket: number | null, from = -Infinity, to = Infinity): { tone: IisTone; text: string; spike: number | null } {
  const spike = siteSpike(s, from, to);
  if (isUnreadable(s)) return { tone: 'bad', text: T.chipUnreadable, spike: null };
  if (isCountsOnly(s)) return { tone: 'warn', text: T.chipCountsOnly, spike };
  if (isBehind(s)) return { tone: 'warn', text: T.chipBehind, spike };
  const lastRead = Object.values(s.series).some((pts) => pts.length && lastBucket != null && pts[pts.length - 1][0] >= lastBucket);
  if (!lastRead) return { tone: 'idle', text: T.chipNoReading, spike: null };
  return { tone: 'good', text: T.chipOk, spike };
}

/**
 * The one sentence under a card's title. A failure is named whenever the site had a server error in the range (the prototype
 * names it from 20; a smaller count is still a failure, so "No failures" is said only when there was none).
 */
export function siteVerdict(s: IisSite, when: (ms: number) => string, from = -Infinity, to = Infinity): string {
  const m5 = seriesMax(s, 'status5xx', from, to);
  const ms5 = seriesMax(s, 'over5s', from, to);
  const ms1 = seriesMax(s, 'over1s', from, to);
  const mt = seriesMax(s, 'maxMs', from, to);
  const mp95 = seriesMax(s, 'p95Ms', from, to);
  if (m5 && m5.val > 0) return T.failures(fieldValue('status5xx', m5.val), when(m5.at));
  if (ms5 && ms5.val >= 5) return T.slow5(fieldValue('over5s', ms5.val), when(ms5.at));
  if (ms1 && ms1.val >= 20) return T.slow1(fieldValue('over1s', ms1.val), when(ms1.at));
  if (mt) return T.okSlowest(fieldValue('maxMs', mt.val), when(mt.at));
  if (mp95) return T.okP95(fieldValue('p95Ms', mp95.val), when(mp95.at));
  return T.okNoTimes;
}

/** The folded card's summary: "1,234 requests, 2 server errors" from the last reading. */
export function siteSummary(s: IisSite): string {
  const r = lastOf(s.series.requests);
  if (r == null) return '';
  const e = lastOf(s.series.status5xx);
  return T.sum(fmtN(r), e == null ? null : Math.round(e));
}

/** The strips a card draws for its ticked lines, in the prototype's order. */
export function siteStrips(s: IisSite, picks: ReadonlySet<string>): IisStrip[] {
  const noTimes = isCountsOnly(s);
  return IIS_STRIPS.filter((st) => st.keys.some((k) => picks.has(k) && s.series[k]) || (st.id === 'time' && noTimes && IIS_USUAL.some((k) => picks.has(k))));
}
/** The default ticks of a site: the usual lines it has. */
export const defaultPicks = (s: IisSite): Set<string> => new Set(IIS_USUAL.filter((k) => s.series[k]));

/** Runs of consecutive flagged buckets: [first, last] bucket start times. */
export function flagRuns(times: number[], bucketMs: number): Array<[number, number]> {
  const out: Array<[number, number]> = [];
  for (const t of [...times].sort((a, b) => a - b)) {
    const run = out[out.length - 1];
    if (run && t - run[1] <= bucketMs * 1.5) run[1] = t; else out.push([t, t]);
  }
  return out;
}

/** The "Noted in this log" items of a site: reset and new day at a time, catching up since a time with the bytes still unread. */
export function siteNotes(s: IisSite, bucketMs: number, when: (ms: number) => string): Array<{ flag: IisFlag; head: string; text: string }> {
  const out: Array<{ flag: IisFlag; head: string; text: string }> = [];
  for (const k of IIS_NOTED) {
    const f = IIS_FLAG[k];
    for (const [a] of flagRuns(s.flags[k] ?? [], bucketMs)) {
      let more = '';
      if (k === 'flagBehind') { const b = lastOf(s.series.behindBytes); if (b) more = T.stillUnread(fieldValue('behindBytes', b)); }
      out.push({ flag: f, head: k === 'flagBehind' ? T.notedSince(f.name, when(a)) : T.notedAt(f.name, when(a)), text: f.text + more });
    }
  }
  return out;
}

/** Why a bucket has no reading: the flag that explains it, else null. */
export function gapReason(s: IisSite, t: number): string | null {
  for (const f of IIS_FLAGS) if ((s.flags[f.k] ?? []).includes(t)) return f.text;
  return null;
}

/**
 * The reading stopped before the window ends while the recorder kept recording (the group is no longer in the samples): the
 * sentence of the prototype's switched-off state. Null while the group is read to the end, or when it was skipped to stay light.
 */
export function switchedOff(m: IisModel, answerLast: string | undefined, cover: SeriesGroupCover | undefined): boolean {
  if (!m.present || m.lastAt == null || !answerLast) return false;
  if ((cover?.slow ?? 0) > 0 || (cover?.busy ?? 0) > 0) return false;
  const last = Date.parse(answerLast);
  return Number.isFinite(last) && last - m.lastAt > Math.max(3 * m.bucketMs, 5 * 60_000);
}

/** The group is wanted on this server: it was read, or IIS is there (its queue or worker groups were read). */
export function iisOnServer(a: SeriesAnswer | null): boolean {
  if (!a) return false;
  return a.groups.some((g) => (g.group === 'iis' || g.group === 'http' || g.group === IIS_LOG_GROUP) && (g.read > 0 || g.missing > 0));
}

/** The keys a card draws, for the parity test (REQ-023): every field and flag the model reads. */
export const drawnSiteKeys = (): string[] => [...IIS_FIELDS.map((f) => f.k), ...IIS_FLAGS.map((f) => f.k)];

/** The sentence under the IIS request log row in What to record (BL-1002 P-10):
 * on, with the recorder's cadence read from the row's own "Every N s" text, or off. */
export function iisRecordNote(on: boolean, cadence: string): string {
  if (!on) return T.recOff;
  const m = /(\d+)\s*s\b/.exec(cadence);
  return T.recOn(m ? Number(m[1]) : 15);
}
