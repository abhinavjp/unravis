// The "Let the AI agent read this" screen (BL-1007): what the key keeper holds, and the words built from it. Pure; the calls are in api.ts.

export type AiStatus = 'on' | 'off' | 'stale' | 'orphan' | 'unk';
export type AiState = 'ok' | 'demo' | 'nokeeper' | 'down' | 'unreadable' | 'old' | 'busy';
export type AiConnection = {
  id: string; label: string; user?: string; fingerprint?: string; status: AiStatus;
  databases?: string[]; collection?: string; reads?: string[]; markedAt?: string; change?: number;
};
export type AiList = { state: AiState; generation: number; limit: number; connections: AiConnection[]; notForAi?: string[]; turnOn?: boolean };
export type AiCatalog = { databases: { database: string; collections: string[] }[] };
export type AiResult = 'done' | 'cancelled' | 'changed' | 'refused' | 'full' | 'old' | 'failed' | 'unknown' | 'unsafe';
export type AiChange = { databases: string[]; collection: string; reads: string[]; fingerprint: string; generation: number };

/** How "Turn on for this PC" can end (internal/update/turnon.go). */
export type AiTurnOnResult = 'done' | 'cancelled' | 'update' | 'offline' | 'nosetup' | 'blocked' | 'failed' | 'partly';
export const TURN_ON_ENDS: Record<Exclude<AiTurnOnResult, 'done'>, { title: string; text: string; note: string; again?: string }> = {
  cancelled: { title: 'Nothing changed', text: 'Windows did not get a yes.', note: 'An administrator must say yes or type a password.', again: 'Ask Windows again' },
  update: { title: 'Update Unravis first', text: 'A newer version is out. Nothing changed.', note: 'Update, then turn this on.' },
  offline: { title: 'Download failed', text: 'Nothing changed. Check your internet.', note: 'Setup is always downloaded fresh, for safety.', again: 'Try again' },
  nosetup: { title: 'Not possible from this version', text: 'There is no setup program for this version. Nothing changed.', note: 'Run setup yourself and choose everyone on this PC.' },
  blocked: { title: 'Something needs fixing first', text: 'Setup stopped. Nothing changed.', note: 'See the newest log in %LOCALAPPDATA%\\Unravis\\setup-logs.', again: 'Try again' },
  failed: { title: 'Not turned on', text: 'Setup did not finish. Nothing changed.', note: 'See the newest log in %LOCALAPPDATA%\\Unravis\\setup-logs.', again: 'Try again' },
  partly: { title: 'Setup stopped halfway', text: 'Some changes could not be undone.', note: 'Try again. Setup cleans up first.', again: 'Try again' }
};

/** The typed reads, in the prototype's order. The last three show single requests. */
export const AI_READS: [string, string, boolean][] = [
  ['analyze', 'Totals and speed, compared with before', false], ['breakdown', 'Counts by result, type, hour or size', false],
  ['coverage', 'Which hours have data', false], ['stats', 'How much data is stored', false], ['rollup', 'Counts and timings per time block', false],
  ['requests', 'Single requests: name, result, time, size', true], ['slowest', 'The slowest requests', true], ['activity', 'What ran, in time order', true]
];
export const readLabel = (key: string) => AI_READS.find((r) => r[0] === key)?.[1] ?? key;

export const AI_STATUS_WORDS: Record<AiStatus, string> = {
  on: 'AI can read', off: 'AI cannot read', stale: 'AI blocked: allow again', orphan: 'Login removed: take it away', unk: 'Not known'
};

/** A name from outside, as text that cannot hide or reorder what is beside it. */
export const plainName = (s: string) => s.replace(/[\p{Cc}\p{Cf}\p{Zl}\p{Zp}\p{Default_Ignorable_Code_Point}\u2800\ufffc]/gu, '\ufffd');
/** The same names, in any order. */
export const sameNames = (a: string[] | undefined, b: string[]) => JSON.stringify([...(a ?? [])].sort()) === JSON.stringify([...b].sort());
export const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`;
export const needsYou = (r: AiConnection) => r.status === 'stale' || r.status === 'orphan';
export const isAllowed = (r: AiConnection) => r.status === 'on' || needsYou(r);

export function scopeWords(r: AiConnection): string {
  return `${plural(r.databases?.length ?? 0, 'database')} · ${r.reads?.length ?? 0} of ${AI_READS.length} questions`;
}

export function ageWords(markedAt: string | undefined, now = Date.now()): string {
  if (!markedAt) return '';
  const ms = now - Date.parse(markedAt);
  if (ms < 2 * 60_000) return 'just now';
  const days = Math.floor(ms / 86_400_000);
  return days < 1 ? 'today' : `${plural(days, 'day')} ago`;
}

export function atWords(markedAt: string | undefined): string {
  if (!markedAt) return '';
  const d = new Date(markedAt);
  const month = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'][d.getUTCMonth()];
  const two = (n: number) => String(n).padStart(2, '0');
  return `${d.getUTCDate()} ${month} ${d.getUTCFullYear()}, ${two(d.getUTCHours())}:${two(d.getUTCMinutes())} UTC`;
}

/** The collection names of a catalog, the most common first, each with the number of databases that have it. */
export function collectionsOf(catalog: AiCatalog): [string, number][] {
  const counts = new Map<string, number>();
  for (const d of catalog.databases) for (const c of d.collections) counts.set(c, (counts.get(c) ?? 0) + 1);
  return [...counts].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]));
}

/** What the person has ticked for one connection and not yet allowed. */
export type AiDraft = { collection: string; databases: string[]; reads: string[] };
