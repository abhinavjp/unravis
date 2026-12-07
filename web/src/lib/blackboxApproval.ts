import { APPROVAL as T } from './copy/blackboxApprovalCopy';

/** The credential call is shown as "waiting for Windows" once it has been pending this long. */
export const SHOW_AFTER_MS = 1000;
/** How long Windows may be left unanswered. The server gives up at the same time. */
export const WAIT_SECONDS = 120;
/** A Cancel click this soon after the waiting panel appeared is a double click on Start recording, so it is ignored. */
export const CANCEL_GUARD_MS = 800;

/** `2:00`, `0:59`: minutes, then seconds with two digits. A negative or odd number counts as 0:00. */
export function countdown(seconds: number): string {
  const s = Number.isFinite(seconds) ? Math.max(0, Math.floor(seconds)) : 0;
  return Math.floor(s / 60) + ':' + String(s % 60).padStart(2, '0');
}

/** Seconds left of the wait, from when the panel appeared. */
export const secondsLeft = (shownAt: number, now: number): number => Math.max(0, WAIT_SECONDS - Math.floor((now - shownAt) / 1000));

/** Whether a Cancel click now counts. False in the first 800 ms of the panel. */
export const cancelAllowed = (shownAt: number, now: number): boolean => now - shownAt >= CANCEL_GUARD_MS;

/** True when the address carries a login, as in mongodb://user@host or mongodb://user:secret@host. */
export const addressHasLogin = (address: string): boolean => /:\/\/[^/?#\s]*@/.test(address);

export type FailureKind = 'declined' | 'no-admin' | 'changed' | 'timeout' | 'refused';
export interface Failure {
  kind: FailureKind;
  lead: string;
  text: string;
  /** The primary button stays off: pressing it again cannot help. */
  blocked: boolean;
  /** Where focus goes: the password box for a refused login, else the primary button. */
  focus: 'password' | 'primary';
}

/**
 * The reason words the server answers with, by outcome. Matching is by reason, never by text.
 * The names follow FailureWords in internal/blackbox (thispc.go, mongopassword_words.go); that folder was not in the checkout this was
 * written from, so check this table against it first when a reason does not show the right message.
 */
// The server's own reasons (internal/blackbox thispc.go, mongopassword_words.go, redispassword_words.go). A timeout has no reason of its own:
// the page counts the same two minutes down and answers it itself, so the list is empty.
export const REASONS: Record<FailureKind, readonly string[]> = {
  declined: ['declined'],
  'no-admin': ['no-admin'],
  changed: ['helper-changed'],
  timeout: [],
  refused: ['mongo-auth-refused', 'redis-password-refused']
};

const kindOfReason = (reason: string | undefined): FailureKind | undefined =>
  reason ? (Object.keys(REASONS) as FailureKind[]).find((kind) => REASONS[kind].includes(reason)) : undefined;

/** The message for a refusal reason, or undefined when the reason is not in the table (the server's own words are used then). */
export function failureOf(reason: string | undefined, db: 'mongo' | 'redis'): Failure | undefined {
  const kind = kindOfReason(reason);
  switch (kind) {
    case 'declined': return { kind, lead: T.declinedLead, text: T.declinedText, blocked: false, focus: 'primary' };
    case 'no-admin': return { kind, lead: T.noAdminLead, text: T.noAdminText, blocked: true, focus: 'primary' };
    case 'changed': return { kind, lead: T.changedLead, text: T.changedText, blocked: true, focus: 'primary' };
    case 'timeout': return { kind, lead: T.timeoutLead, text: T.timeoutText, blocked: false, focus: 'primary' };
    case 'refused': return { kind, lead: T.refusedLead(db), text: T.refusedText(db), blocked: false, focus: 'password' };
    default: return undefined;
  }
}

/** The page's own timeout (0:00 reached before the server answered). */
export const timedOut = (_db: 'mongo' | 'redis'): Failure => ({ kind: 'timeout', lead: T.timeoutLead, text: T.timeoutText, blocked: false, focus: 'primary' });

/** Watches one credential call: reports when it has been pending long enough to show the waiting panel, and can cancel it. */
export interface Watch {
  run<T>(call: (signal: AbortSignal) => Promise<T>): Promise<T>;
  /** Aborts the call. `why` says whether a person pressed Cancel, the countdown ended, or the dialog went away. */
  abort(why: 'cancel' | 'timeout' | 'leave'): void;
  readonly sent: boolean;
  readonly ended: 'cancel' | 'timeout' | 'leave' | undefined;
  /** The refusal reason of the failed call, when the server gave one. */
  readonly reason: string | undefined;
}

export function createWatch(hooks: { onWaiting: () => void; onEnd: () => void }, afterMs = SHOW_AFTER_MS): Watch {
  let controller: AbortController | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const w = { sent: false, ended: undefined as Watch['ended'], reason: undefined as string | undefined };
  return {
    get sent() { return w.sent; },
    get ended() { return w.ended; },
    get reason() { return w.reason; },
    async run<R>(call: (signal: AbortSignal) => Promise<R>): Promise<R> {
      w.sent = true;
      controller = new AbortController();
      timer = setTimeout(hooks.onWaiting, afterMs);
      try {
        return await call(controller.signal);
      } catch (e) {
        const reason = (e as { refusal?: { reason?: unknown } } | null)?.refusal?.reason;
        if (typeof reason === 'string') w.reason = reason;
        throw e;
      } finally {
        clearTimeout(timer);
        controller = undefined;
        hooks.onEnd();
      }
    },
    abort(why) {
      if (!controller) return;
      w.ended = why;
      controller.abort();
    }
  };
}
