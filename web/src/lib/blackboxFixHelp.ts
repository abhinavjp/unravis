import type { ThisPc } from './blackbox';
import type { CheckConnectionAnswer } from './types';
import { redisSectionOf } from './blackboxRedis';
import { mongoSectionOf } from './blackboxMongo';
import type { TechCard } from './blackboxStatus';
import type { WholeKind } from './blackboxWhole';
import { BBS_TEXT as S } from './copy/blackboxStatusCopy';
import { BBF_TEXT as T } from './copy/blackboxFixHelpCopy';

// The step-by-step help on a failed card of this PC (BBST-7). The scripts are the recorder's own words: each is safe to run twice and
// holds a placeholder or a prompt, never a password. Nothing here asks for, sends or shows a password.

export type FixWhy = 'grant' | 'stopped' | 'redis' | 'mongo';
export interface FixHelp { kind: WholeKind; why: FixWhy; script: string; steps: readonly string[] }

/** The help a card gets, or null when nothing is wrong that a script fixes (a good card, or no script to show). */
export function fixHelpFor(c: TechCard, pc: ThisPc): FixHelp | null {
  if (c.id === 'sql' && c.word === S.sqlStopped) return { kind: 'sql', why: 'stopped', script: T.stoppedScript, steps: T.steps.stopped };
  if (c.id === 'sql' && c.word === S.sqlGrant && pc.sqlShowGrant && pc.sqlGrantScript) return { kind: 'sql', why: 'grant', script: pc.sqlGrantScript, steps: T.steps.grant };
  if (c.id === 'redis' && c.access && pc.redisShowScript && pc.redisAclScript) return { kind: 'redis', why: 'redis', script: pc.redisAclScript, steps: T.steps.redis };
  if (c.id === 'mongo' && c.access && pc.mongoShowScript && pc.mongoAclScript) return { kind: 'mongo', why: 'mongo', script: pc.mongoAclScript, steps: T.steps.mongo };
  return null;
}

export interface CheckDeps {
  checkSql(): Promise<CheckConnectionAnswer>;
  redisCheck(): Promise<ThisPc>;
  mongoCheck(): Promise<ThisPc>;
}

/** "I ran it, check again": asks the recorder again, with what it already holds. ok is true only when recording can use it now. */
export async function checkAgain(h: FixHelp, deps: CheckDeps): Promise<{ ok: boolean; line: string }> {
  try {
    if (h.kind === 'sql') {
      const a = await deps.checkSql();
      return a.ok ? { ok: true, line: T.passed } : { ok: false, line: a.plain || T.stillNot };
    }
    if (h.kind === 'redis') {
      const s = redisSectionOf(await deps.redisCheck());
      return s.kind === 'recording' ? { ok: true, line: T.passed } : { ok: false, line: s.line || T.stillNot };
    }
    const s = mongoSectionOf(await deps.mongoCheck());
    return s.kind === 'recording' ? { ok: true, line: T.passed } : { ok: false, line: s.line || T.stillNot };
  } catch { return { ok: false, line: T.checkFailed }; }
}
