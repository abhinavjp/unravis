import { hostNeed } from './fileKinds';

/**
 * Which computer a file came from, and which time zone that computer's clock uses (packet P4). Pure: no DOM, no fetch.
 *
 * The server keeps one list of computers (the host list). An import names one by its label, and the server refuses a label that is not
 * in the list. A kind whose file does not say which computer wrote it (HTTPERR, Query Store) needs a label. A kind that writes the clock of
 * its computer (the SQL Server error log, the Windows event log) needs a label whose entry also has a time zone.
 */

/** The part of a host entry this module reads. The full entry is `HostEntry` in cases.ts. */
export interface HostRef { label: string; tz: string; aliases?: readonly string[] }

/** The server's limit for a label, in bytes (internal/hosts). */
export const MAX_HOST_LABEL = 253;
/** The server's limit for a zone name. */
export const MAX_ZONE_NAME = 64;

const LABEL = /^[A-Za-z0-9][A-Za-z0-9._-]*$/;

export type LabelProblem = '' | 'empty' | 'long' | 'chars' | 'taken';

/** Why a new computer's name cannot be used, or ''. The same rules the server applies, so a bad name is caught before the call. */
export function labelProblem(label: string, entries: readonly ListedHost[] | null): LabelProblem {
  const text = label.trim();
  if (text === '') return 'empty';
  if (text.length > MAX_HOST_LABEL) return 'long';
  if (!LABEL.test(text)) return 'chars';
  if (findListedHost(text, entries)) return 'taken';
  return '';
}

/** The part of a host entry the name check reads: its label and the other names it answers to. */
export interface ListedHost { label: string; aliases?: readonly string[] }

/** How the server compares computer names (importer.HostKey in Go): ignoring case, surrounding spaces and one trailing dot. */
export const hostKey = (name: string): string => name.trim().toLowerCase().replace(/\.$/, '');

function holders<T extends ListedHost>(key: string, entries: readonly T[]): T[] {
  return entries.filter((entry) => hostKey(entry.label) === key || (entry.aliases ?? []).some((alias) => hostKey(alias) === key));
}

/**
 * The entry that already answers to this name, or undefined. Same order as the server's lookup (host list, then the importers' fallback):
 * the name as a label or one of its other names (aliases), else, for a fully qualified name such as web-b.corp.example.test, the short name
 * before the first dot. The server keeps one entry per computer, so a Salt minion id that is already listed that way must reuse that entry,
 * never add a copy. When more than one entry would answer, there is no match: the person is asked rather than a computer guessed.
 * Shared test cases with the Go rule: internal/hosts/testdata/name-match.json.
 */
export function findListedHost<T extends ListedHost>(name: string, entries: readonly T[] | null): T | undefined {
  if (!entries) return undefined;
  const exact = holders(hostKey(name), entries);
  if (exact.length > 0) return exact.length === 1 ? exact[0] : undefined;
  const dot = name.indexOf('.');
  if (dot <= 0) return undefined;
  const short = holders(hostKey(name.slice(0, dot)), entries);
  return short.length === 1 ? short[0] : undefined;
}

/**
 * The label of the listed computer this name belongs to when the name is not that computer's own label (it is one of its other names, or
 * the fully qualified form of it), else ''. The list shows labels only, so this is the name the person can actually pick.
 */
export function listedOwnerLabel(name: string, entries: readonly ListedHost[] | null): string {
  const found = findListedHost(name, entries);
  return found && hostKey(found.label) !== hostKey(name) ? found.label : '';
}

export type ZoneProblem = '' | 'empty' | 'unknown';

const WINDOWS_ZONE_ID = /^(?:[a-z][a-z. ]* standard time(?: \([a-z]+\))?|russia time zone \d{1,2}|utc[+-]\d{2})$/i;

/** The browser checks IANA names. Windows IDs go to the server, which checks them against its Windows zone table. */
export function zoneNameProblem(tz: string): ZoneProblem {
  const text = tz.trim();
  if (text === '') return 'empty';
  if (text.length > MAX_ZONE_NAME || text.toLowerCase() === 'local') return 'unknown';
  if (WINDOWS_ZONE_ID.test(text)) return '';
  if (/[\s\\]/.test(text)) return 'unknown';
  try {
    new Intl.DateTimeFormat('en', { timeZone: text });
    return '';
  } catch {
    return 'unknown';
  }
}

/** The zone names to suggest while typing: UTC first, then the browser's own list when it has one. */
export function zoneSuggestions(): string[] {
  const intl = Intl as unknown as { supportedValuesOf?: (key: string) => string[] };
  let names: string[] = [];
  try { names = intl.supportedValuesOf?.('timeZone') ?? []; } catch { names = []; }
  return ['UTC', ...names.filter((name) => name !== 'UTC')];
}

export type HostProblem = '' | 'pick' | 'gone' | 'no-zone';

/**
 * What is missing for a file of this kind. '' when nothing is, or when the kind needs no computer. `entries` is null before the list has been
 * read: a label already chosen is then trusted rather than called missing.
 */
export function hostProblem(kind: string, host: string, entries: readonly HostRef[] | null): HostProblem {
  const need = hostNeed(kind);
  if (need === 'none') return '';
  const label = host.trim();
  if (label === '') return need === 'optional' ? '' : 'pick';
  if (entries === null) return '';
  const entry = findListedHost(label, entries);
  if (!entry) return 'gone';
  if (need === 'host-tz' && entry.tz.trim() === '') return 'no-zone';
  return '';
}

/** The time zone saved for a label, or ''. */
export const zoneOf = (label: string, entries: readonly HostRef[] | null): string => findListedHost(label.trim(), entries)?.tz.trim() ?? '';

/** The zones offered first on a card that asks for one. A person can still pick any other zone offered by the suggestion. */
export const COMMON_ZONES: readonly string[] = ['UTC', 'Europe/London', 'Europe/Paris', 'America/New_York', 'America/Chicago', 'America/Denver', 'America/Los_Angeles', 'Asia/Dubai', 'Asia/Kolkata', 'Asia/Tokyo', 'Australia/Sydney'];

/** Where a suggested zone came from. `none` means nothing is suggested and the person picks. */
export type ZoneSource = 'listed' | 'case' | 'none';

/**
 * The zone to offer first for a computer's clock: the zone already saved for a computer of that name, else the zone the case shows times in,
 * else none. A zone is never guessed beyond these two, so a wrong one cannot slip in unseen.
 */
export function suggestZone(name: string, entries: readonly HostRef[] | null, caseZone: string): { zone: string; source: ZoneSource } {
  const wanted = name.trim().toLowerCase();
  const listed = wanted === '' ? '' : (entries?.find((entry) => entry.label.toLowerCase() === wanted)?.tz.trim() ?? '');
  if (listed !== '' && zoneNameProblem(listed) === '') return { zone: listed, source: 'listed' };
  const fallback = (caseZone ?? '').trim();
  if (fallback !== '' && zoneNameProblem(fallback) === '') return { zone: fallback, source: 'case' };
  return { zone: '', source: 'none' };
}
