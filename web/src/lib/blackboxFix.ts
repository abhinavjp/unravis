import type { CheckKind } from './copy/blackboxCheckCopy';

/**
 * Where a "fix" button of the Check box goes. Every failed state of SQL Server, Redis and MongoDB opens the real form for that
 * database's details, right on top of the Blackbox status pop-up. It never opens the Servers screen or the saved list behind it.
 * This file is pure: the pop-up gives it what it knows about this PC and it answers which form to open.
 */
export type FixSurface =
  | 'change-step'    // this PC, recorder installed: SQL Server (the Change window of the Blackbox)
  | 'redis-connect'  // this PC, recorder installed: the Redis address and password pop-up
  | 'mongo-connect'  // this PC, recorder installed: the MongoDB login pop-up
  | 'sql-form'       // another server: the SQL Server connection form, stacked on top
  | 'mongo-drawer'   // another server: the MongoDB connection form, stacked on top
  | 'redis-inline'   // another server: the server, port and password boxes in the row itself
  | 'note';          // nowhere to edit (this PC without the recorder): a plain sentence that says what to do

export interface FixContext {
  /** The Blackbox is the one on this PC. */
  thisPc: boolean;
  /** The recorder is installed on this PC and reports its settings. */
  recorderReady: boolean;
}

export function fixSurface(kind: CheckKind, ctx: FixContext): FixSurface {
  if (ctx.thisPc) {
    if (!ctx.recorderReady) return 'note';
    return kind === 'sql' ? 'change-step' : kind === 'redis' ? 'redis-connect' : 'mongo-connect';
  }
  return kind === 'sql' ? 'sql-form' : kind === 'redis' ? 'redis-inline' : 'mongo-drawer';
}

/** What the fix button says. The words name the thing that is changed, not the screen it lives on. */
export const FIX_LABEL: Record<CheckKind, string> = {
  sql: 'Change how SQL Server is read',
  redis: 'Change the Redis address',
  mongo: 'Change the MongoDB connection'
};

/** The title of the form that opens, and of the plain note when there is nothing to edit. */
export const FIX_TITLE: Record<CheckKind, string> = {
  sql: 'SQL Server details',
  redis: 'Redis address',
  mongo: 'MongoDB connection'
};

export const FIX_TEXT = {
  close: 'Close',
  closeLabel: (kind: CheckKind): string => 'Close ' + FIX_TITLE[kind] + ' and go back to the Blackbox',
  /** The plain note for this PC without the recorder: what to do, in a first-time investigator's words. */
  noteThisPc: (kind: CheckKind): string => kind === 'sql'
    ? 'The recorder reads SQL Server with its own Windows login. It is not installed here yet. Place a Blackbox on this PC, then check again.'
    : 'The recorder reads ' + (kind === 'redis' ? 'Redis' : 'MongoDB') + ' on this PC. It is not installed here yet. Place a Blackbox on this PC, then check again.',
  sqlIntro: (server: string): string => 'Type the SQL Server details of ' + (server || 'this server') + '. Save connection keeps them on this PC and checks again.',
  mongoIntro: 'Type the MongoDB connection of this server. Save connection keeps it on this PC. Close this window to check again.',
  redisIntro: 'Type where Redis is and its password. They are used for this one check and then forgotten.',
  changeNote: 'You came here from Check connection. Saving restarts the recorder, then the check runs again.',
  portChangeRestarts: 'Saving restarts the recorder so it reads Redis on the new port.'
};

/** The next-step actions of the backend that used to open the Servers screen or the saved list. They are now this fix button. */
export const EDIT_ACTIONS: ReadonlySet<string> = new Set(['open-wizard-server', 'open-wizard-security', 'open-wizard-database', 'change-saved']);

export interface FixPlan {
  /** True when the failed state gets the edit button. Every failed state does. */
  edit: boolean;
  label: string;
  surface: FixSurface;
  /** The backend's own step button is kept only when it is not an edit one (copy script, ask the admin, type the password). */
  keepStep: boolean;
}

/** The plan for one failed answer: the edit button is always there, and the backend step stays only when it is not an edit one. */
export function fixPlan(kind: CheckKind, action: string, ctx: FixContext): FixPlan {
  return { edit: true, label: FIX_LABEL[kind], surface: fixSurface(kind, ctx), keepStep: !!action && action !== 'retry' && action !== 'none' && !EDIT_ACTIONS.has(action) };
}

