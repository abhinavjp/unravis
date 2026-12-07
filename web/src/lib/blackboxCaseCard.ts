import type { BlackboxItem, ThisPc } from './blackbox';
import type { DraftSource } from './wizardFlow';

// Small pure helpers for the case creation screens that touch a Blackbox (BBFLOW-4, 9 and 10).
// They read what the Blackbox list and this PC already say; they call nothing and keep nothing.

export type DatabaseKind = 'sql' | 'redis' | 'mongo';

/**
 * The name of a Blackbox that records this kind of database, or null when none is known to.
 * The match is by kind only: the Blackbox list does not say which server a collector reads, so it cannot match an address.
 * SQL comes from each row's own status page. Redis and MongoDB come from the recorder on this PC, and only while it reads them.
 */
export function recordedBy(kind: DatabaseKind, items: readonly BlackboxItem[], pc: Pick<ThisPc, 'listed' | 'listId' | 'redisState' | 'mongoState'> | null | undefined): string | null {
  if (kind === 'sql') {
    const hit = items.find((i) => i.facts?.sql?.enabled === true && i.facts.sql.state === 'on');
    return hit ? hit.name : null;
  }
  if (!pc || !pc.listed || !pc.listId) return null;
  const reading = kind === 'redis' ? ['ok', 'no-password-needed'] : ['ok', 'no-credential-needed'];
  const state = kind === 'redis' ? pc.redisState : pc.mongoState;
  if (!state || !reading.includes(state)) return null;
  const row = items.find((i) => i.id === pc.listId);
  return row ? row.name : null;
}

/** The Blackbox a case draft already reads (a case reads one), or null. */
export function draftBlackbox(list: readonly DraftSource[]): DraftSource | null {
  return list.find((s) => s.kind === 'blackbox') ?? null;
}

/** The draft with every Blackbox source taken out. Used when the owner switches the Blackbox the case reads. */
export function withoutBlackbox(list: readonly DraftSource[]): DraftSource[] {
  return list.filter((s) => s.kind !== 'blackbox').map((s) => ({ ...s }));
}
