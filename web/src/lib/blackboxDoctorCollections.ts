import { COLLECT as T } from './copy/blackboxDoctorCopy';

/**
 * What this PC records, from the doctor's `collections[]` (BL-1174, BL-1177): one entry per recorder group. Pure rules only: which
 * entries are broken, the card for each (a stopped recorder is one card, not one per collection) and the tile of each area.
 * The server rebuilds every sentence and line from (group, reason). Prototype: docs/prototypes/blackbox-doctor-collections.
 */
export interface Collection { class: string; group: string; state: string; reason: string; say: string; fix: string[]; action?: string }
export type Mark = 'ok' | 'part' | 'bad' | 'quiet';

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v);
const str = (v: unknown) => (typeof v === 'string' ? v : '');

/** A report from a recorder without the list, or a malformed row, gives no rows: the section is then not shown. */
export function parseCollections(value: unknown): Collection[] {
  if (!Array.isArray(value)) return [];
  return value.filter(isRecord).filter((c) => str(c.group) && str(c.reason)).map((c) => ({
    class: str(c.class), group: str(c.group), state: str(c.state), reason: str(c.reason), say: str(c.say),
    fix: Array.isArray(c.fix) ? c.fix.filter((l): l is string => typeof l === 'string') : [], action: str(c.action) || undefined
  }));
}

export const markOf = (c: Collection): Mark =>
  c.reason === 'partial' ? 'part' : c.state === 'observed' ? 'ok' : c.state === 'stale_or_failed' ? 'bad' : 'quiet';

export const nameOf = (c: Collection): string => T.names[c.group] ?? (c.group.startsWith('sql:') ? T.sqlCheck(c.group.slice(4)) : c.group);
export const wordOf = (c: Collection): string => T.reasonWord[c.reason] ?? T.markWord[markOf(c)];
export const sayOf = (c: Collection): string => T.say[`${c.group}:${c.reason}`] ?? T.say[c.reason] ?? c.say;

/** A line of a fix split into its words and the command to copy, when it ends in one. */
export function splitStep(line: string): { text: string; command: string } {
  const m = /(unravis(?:-blackbox)? .*?)(?: \(to check again\))?$/.exec(line);
  return m ? { text: line.slice(0, m.index).replace(/:\s*$/, ''), command: m[1] } : { text: line, command: '' };
}

export interface Problem { key: string; mark: Mark; name: string; word: string; say: string; fix: string[]; action?: string; area?: 'redis' | 'mongo' }

/** One card per thing to do. Everything a stopped recorder stops is one card. */
export function problemsOf(list: readonly Collection[]): Problem[] {
  const out = new Map<string, Problem & { count: number }>();
  for (const c of list) {
    const mark = markOf(c);
    if (mark !== 'bad' && mark !== 'part') continue;
    const down = c.reason.startsWith('recorder-');
    const family = c.group === 'mongoOps' ? 'mongo' : c.group;
    const key = down ? 'recorder' : c.reason === 'source-failed' ? family : c.group;
    const seen = out.get(key);
    if (seen) { seen.count += 1; continue; }
    out.set(key, {
      key, mark, count: 1, name: nameOf(c), word: wordOf(c), say: sayOf(c), fix: c.fix, action: c.action,
      area: c.reason === 'source-failed' && (family === 'redis' || family === 'mongo') ? family : undefined
    });
  }
  return [...out.values()].map(({ count, ...p }) => (p.key === 'recorder' && count > 1 ? { ...p, name: T.stopped(count), say: T.stoppedSay } : p));
}

export interface Area { id: string; name: string; mark: Mark; word: string; on: number; total: number; off: number; rows: Collection[] }
const ORDER: Record<Mark, number> = { bad: 0, part: 1, quiet: 2, ok: 3 };

export function areasOf(list: readonly Collection[]): Area[] {
  const out: Area[] = [];
  for (const [id, name] of T.areas) {
    const rows = list.filter((c) => c.class === id).sort((a, b) => ORDER[markOf(a)] - ORDER[markOf(b)]);
    if (!rows.length) continue;
    const marks = rows.map(markOf);
    const on = marks.filter((m) => m === 'ok').length;
    const broken = marks.filter((m) => m === 'bad' || m === 'part').length;
    const mark: Mark = broken ? (on || marks.includes('part') ? 'part' : 'bad') : on ? 'ok' : 'quiet';
    out.push({ id, name, mark, word: mark === 'quiet' ? wordOf(rows[0]) : T.markWord[mark], on, total: rows.length, off: rows.length - on - broken, rows });
  }
  return out;
}

export function countsOf(list: readonly Collection[]): { on: number; off: number; broken: number } {
  const marks = list.map(markOf);
  const on = marks.filter((m) => m === 'ok').length;
  const broken = marks.filter((m) => m === 'bad' || m === 'part').length;
  return { on, off: marks.length - on - broken, broken };
}
