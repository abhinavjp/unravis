import type { HelpScripts } from './blackbox';
import { BBY_RULES, BBY_TEXT as T, type HelpDb, type WhySurface } from './copy/blackboxWhyCopy';

/**
 * The one helper behind every "Why you see this" line, the rule table it links to, and "How to set it up" for a
 * Blackbox on another server (BBFLOW-8, 13). The words are in copy/blackboxWhyCopy.ts; nothing here invents a sentence.
 */

/** The "Why you see this" sentence of a pop-up: whether the Blackbox is on this PC or another server, and what that allows. */
export function whyText(thisPc: boolean, surface: WhySurface): string {
  if (surface === 'connect') return thisPc ? T.whyPcConnect : T.whyRemoteConnect;
  if (surface === 'change') return thisPc ? T.whyPcChange : T.whyRemoteChange;
  if (surface === 'apply') return thisPc ? T.whyPcApply : T.whyRemoteApply;
  return thisPc ? T.whyPcStatus : T.whyRemoteStatus;
}

/** The rows of the rule table, in order. */
export function ruleRows(): ReadonlyArray<readonly [string, string, string]> {
  return BBY_RULES;
}

const STEPS: Record<HelpDb, readonly string[]> = { sql: T.howSql, redis: T.howRedis, mongo: T.howMongo };

export interface CardHelp {
  steps: readonly string[];
  /** The recorder's own admin text for this database; empty when this build did not send it. */
  script: string;
  /** What "Copy the fix" puts on the clipboard: the steps, then the text to run. Never a password. */
  copyText: string;
}

/** The plain steps an admin does on that server, the recorder's own script text, and the one text to copy. */
export function cardHelp(db: HelpDb, scripts: HelpScripts | undefined): CardHelp {
  const steps = STEPS[db];
  const script = (scripts && typeof scripts[db] === 'string' ? scripts[db] : '').trim();
  const numbered = steps.map((s, i) => (i + 1) + '. ' + s.replace(/`/g, ''));
  const copyText = numbered.join('\n') + (script ? '\n\n' + script : '');
  return { steps, script, copyText };
}

/** Why a database card on another server has no state of its own. Only Redis and MongoDB: SQL Server falls back to this only when its status page says nothing. */
export function notKnownReason(db: HelpDb): string {
  return db === 'sql' ? T.notKnownSql : db === 'redis' ? T.notKnownRedis : T.notKnownMongo;
}
