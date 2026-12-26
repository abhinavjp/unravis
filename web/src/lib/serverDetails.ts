// The "Server details" screen (BL-1325): the hourly server facts of a window, as POST /api/blackbox/{id}/facts answers them.
// The same answer 'unravis blackbox facts', the MCP tool and Code mode read, so the screen adds nothing they cannot see.
import { forgetSession, readSessionToken } from './api';
import { SD_TEXT as T } from './copy/serverDetailsCopy';

export interface SetFact { count: number; hash: string }
export interface FactsLatest {
  t: string; os?: string; iis?: string; zone?: string; dotNetRelease?: number; pendingReboot: boolean; bootTime?: string;
  sql: { instance: string; version: string }[];
  services: { name: string; state: string; start: string }[];
  certificates: { id: string; notAfter: string; daysLeft: number; state: 'ok' | 'ends-soon' | 'expired' }[];
  hotfixes?: string[]; scheduledTasks?: SetFact; firewall?: SetFact; dns?: SetFact; iisBindings?: SetFact; iisPools?: SetFact;
  unread: string[];
}
export interface FactsChange { t: string; what: string; name?: string; from?: string; to?: string }
/**
 * One watched path of the newest paths reading (BL-1178). `name` is the path of the recorder's fixed list, or "added path N" for a
 * path added in the settings (its text is never served). It is recorded text: show it as plain text, never as HTML or a link.
 */
export interface FactsPath { name: string; title?: string; exists: boolean; folder: boolean; bytes: number; modified?: string; problem?: string; logFolder?: boolean; added?: boolean }
export interface FactsAnswer {
  missing: boolean;
  facts: { readings: number; latest: FactsLatest | null; changes: FactsChange[]; changesMore: number };
  /** Absent when the window holds no paths reading: the paths collector is off, or the recorder is older than it. */
  paths?: FactsPath[]; pathsAt?: string;
}

export type Span = '24h' | '7d';
export const spanMs: Record<Span, number> = { '24h': 24 * 3600_000, '7d': 7 * 24 * 3600_000 };

export async function readServerDetails(id: string, span: Span, now: number = Date.now()): Promise<FactsAnswer> {
  const token = readSessionToken();
  if (!token) throw new Error(T.readError);
  const body = { start: new Date(now - spanMs[span]).toISOString(), end: new Date(now).toISOString() };
  let response: Response;
  try {
    response = await fetch('/api/blackbox/' + encodeURIComponent(id) + '/facts', {
      method: 'POST', credentials: 'same-origin', headers: { 'X-Audit-Token': token, 'Content-Type': 'application/json' }, body: JSON.stringify(body)
    });
  } catch {
    throw new Error(T.readError);
  }
  if (response.status === 401) forgetSession();
  if (!response.ok) {
    const refused = (await response.json().catch(() => ({}))) as { error?: string };
    throw new Error(refused.error ?? T.readError);
  }
  return (await response.json()) as FactsAnswer;
}

export type ChangeKind = 'restart' | 'service' | 'settings' | 'certificate';
export const changeKind = (what: string): ChangeKind =>
  what === 'boot-time' || what === 'pending-reboot' || what.startsWith('hotfix-') ? 'restart'
    : what.startsWith('service-') ? 'service'
      : what.startsWith('certificate-') ? 'certificate'
        : 'settings';

// The facts are read once an hour: a reading older than two hours means at least one was missed.
export const isStale = (lastIso: string, now: number): boolean => now - Date.parse(lastIso) > 2 * 3600_000;

export function dotNetName(release: number): string {
  const known: [number, string][] = [[533320, '4.8.1'], [528040, '4.8'], [461808, '4.7.2'], [461308, '4.7.1'], [460798, '4.7'], [394802, '4.6.2']];
  return known.find(([min]) => release >= min)?.[1] ?? T.release(release);
}

/** One change in a sentence. `when` formats a time the way the rest of the app does. */
export function changeSentence(c: FactsChange, when: (iso: string) => string): string {
  const name = c.name ?? '';
  const from = c.from || T.nothing;
  const to = c.to || T.nothing;
  switch (c.what) {
    case 'boot-time': return T.restarted(c.to ? when(c.to) : '');
    case 'pending-reboot': return c.to === 'yes' ? T.rebootWaiting : T.rebootDone;
    case 'hotfix-added': return T.hotfixAdded(name);
    case 'hotfix-removed': return T.hotfixRemoved(name);
    case 'os': return T.changed(T.windows, from, to);
    case 'iis': return T.changed(T.iis, from, to);
    case 'time-zone': return T.changed(T.timeZone, from, to);
    case 'dotnet': return T.changed(T.dotnet, c.from ? dotNetName(Number(c.from)) : T.nothing, c.to ? dotNetName(Number(c.to)) : T.nothing);
    case 'sql-version': return T.changed(T.sqlOf(name), from, to);
    case 'service-state': return T.serviceState(name, T.state(from), T.state(to));
    case 'service-start': return T.serviceStart(name, T.start(from), T.start(to));
    case 'service-added': return T.serviceAdded(name);
    case 'service-removed': return T.serviceRemoved(name);
    case 'certificate-added': return T.certAdded(name);
    case 'certificate-removed': return T.certRemoved(name);
    case 'scheduled-tasks': return T.setChanged(T.tasks, from, to);
    case 'firewall-rules': return T.setChanged(T.firewall, from, to);
    case 'dns-settings': return T.setChanged(T.dns, from, to);
    case 'iis-bindings': return T.setChanged(T.bindings, from, to);
    case 'iis-pools': return T.setChanged(T.pools, from, to);
    default: return c.what;
  }
}

export interface DayGroup { day: string; changes: FactsChange[] }

/** Newest first, cut to `limit`, grouped by the day `dayOf` gives. */
export function groupByDay(changes: readonly FactsChange[], limit: number, dayOf: (iso: string) => string): DayGroup[] {
  const out: DayGroup[] = [];
  const newest = [...changes].sort((a, b) => Date.parse(b.t) - Date.parse(a.t)).slice(0, limit);
  for (const c of newest) {
    const day = dayOf(c.t);
    const last = out[out.length - 1];
    if (last?.day === day) last.changes.push(c);
    else out.push({ day, changes: [c] });
  }
  return out;
}

/* ------------------------------------------------------------ logs and settings files (BL-1178) */

export type PathState = 'found' | 'unread' | 'missing';
/** One line of the files list. `path` is empty for a path added in the settings; `note` says why a path could not be read. */
export interface PathRow { key: string; state: PathState; title: string; path: string; modified?: string; note: string; hint: string; tip: string }
export interface PathsModel { recorded: boolean; found: PathRow[]; unread: PathRow[]; missing: PathRow[]; summary: string }

/** Recorded text as one plain line: no control or direction-changing characters, cut short. The screen prints it as text. */
export function plainPath(raw: unknown, max = 260): string {
  if (typeof raw !== 'string') return '';
  // eslint-disable-next-line no-control-regex
  const s = raw.replace(/[\u0000-\u001f\u007f-\u009f\u200b-\u200f\u202a-\u202e\u2066-\u2069\ufeff]/g, ' ').replace(/\s+/g, ' ').trim();
  return s.length > max ? s.slice(0, max - 1) + '…' : s;
}

export function sizeWords(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return '';
  if (bytes < 1024) return bytes + ' bytes';
  const units = ['KB', 'MB', 'GB', 'TB'];
  let v = bytes / 1024, i = 0;
  while (v >= 1024 && i < units.length - 1) { v /= 1024; i++; }
  return (v >= 100 || Number.isInteger(v) ? Math.round(v) : v.toFixed(1)) + ' ' + units[i];
}

/**
 * The files list in three groups, each in the recorder's order: found, could not be read (unreadable, or a link that is not
 * followed), not found. A path that could not be looked at is never listed as not found. `recorded` is false when the answer
 * holds no paths reading at all.
 */
export function pathsModel(paths: readonly FactsPath[] | undefined | null): PathsModel {
  const model: PathsModel = { recorded: Array.isArray(paths), found: [], unread: [], missing: [], summary: '' };
  if (!Array.isArray(paths)) return model;
  paths.forEach((p, i) => {
    if (!p || typeof p !== 'object' || typeof p.name !== 'string') return;
    const added = p.added === true || /^added path \d+$/.test(p.name);
    const state: PathState = p.problem ? 'unread' : p.exists ? 'found' : 'missing';
    const title = added ? T.extraPath(p.name.replace(/\D+/g, '') || String(i + 1)) : plainPath(p.title, 80) || T.pathNoTitle;
    const kind = p.folder ? T.folder : T.file(sizeWords(p.bytes));
    model[state].push({
      key: i + ':' + p.name, state, title, path: added ? '' : plainPath(p.name),
      modified: state === 'found' && typeof p.modified === 'string' && Number.isFinite(Date.parse(p.modified)) ? p.modified : undefined,
      note: state !== 'unread' ? '' : p.problem === 'link' ? T.pathLink : T.pathUnread,
      hint: added ? T.pathPrivate : state === 'found' && p.folder && p.logFolder ? T.openNewest : '',
      tip: state !== 'found' ? '' : added ? kind + '. ' + T.addedInSettings : kind
    });
  });
  model.summary = T.pathsSummary(model.found.length, model.unread.length, model.missing.length);
  return model;
}
