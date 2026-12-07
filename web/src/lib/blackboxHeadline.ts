import type { PageState } from './blackbox';
import type { TechCard } from './blackboxStatus';
import { BBS_TEXT } from './copy/blackboxStatusCopy';
import { stateNextFor } from './copy/blackboxCopy';

// The one line under a Blackbox's status (BBFLOW-18). The recorder can be running fine while a database it reads is
// failed or needs access. "Nothing to do. It is recording." then reads as "all fine" above cards that say the opposite.

const DATABASES: ReadonlySet<string> = new Set(['sql', 'redis', 'mongo']);

/** The databases that are set up and not working (warn or bad), out of the databases that are set up at all. Idle ones (off, waiting) are not counted. */
export function databasesNeedingFix(cards: readonly TechCard[]): { fix: TechCard[]; total: number } {
  const set = cards.filter((c) => DATABASES.has(c.id) && c.tone !== 'idle');
  return { fix: set.filter((c) => c.tone === 'warn' || c.tone === 'bad'), total: set.length };
}

/** stateNextFor, except that a recorder which runs well but has a database needing a fix says so and names it. */
export function nextLineFor(info: { state: PageState; tone?: string; reason?: string }, thisPc: boolean, kind: 'folder' | 'share' | 'url' | null | undefined, cards: readonly TechCard[]): string {
  if (info.state === 'running') {
    const { fix, total } = databasesNeedingFix(cards);
    if (fix.length > 0) return BBS_TEXT.headFix(fix.length, total, fix.map((c) => c.title));
  }
  return stateNextFor(info, thisPc, kind);
}
