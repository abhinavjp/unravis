/**
 * The state of "Find the cause" for one open Charts window (BL-1178): the two time boxes, the one read that is running and its answer.
 * It lives beside the charts, not in the panel, so the answer stays while Busiest programs, What happened or Server details is open.
 * One read at a time: a newer one stops the older one, whose late answer is dropped.
 */
import { blackboxApi, refusalText } from './blackbox';
import { BB_REFUSAL } from './copy/blackboxCopy';
import { CAUSE_TEXT } from './copy/blackboxCauseCopy';
import { MAX_WINDOW_MS, fitsRange, readCauseAnswer, readTimes, type CauseAnswer, type TimesError } from './blackboxCause';

export type CauseStatus = 'first' | 'loading' | 'failed' | 'toolong' | 'answer';
export interface CauseWindow { startMs: number; endMs: number }
export interface CauseRunDeps {
  /** POST /api/blackbox/{id}/suspects for one window. */
  read: (body: { start: string; end: string }, signal: AbortSignal) => Promise<unknown>;
  /** A moment as the text of a time box (wall time in the chosen zone). */
  wall: (ms: number) => string;
  /** The zone the boxes are read in. */
  zone: () => string;
  /** A failure in plain words; '' when it has none. */
  failure: (error: unknown) => string;
  /** The words for an answer in a shape this page does not know. */
  badAnswer: string;
}

export class CauseRun {
  from = $state('');
  to = $state('');
  error = $state<TimesError | ''>('');
  status = $state<CauseStatus>('first');
  answer = $state<CauseAnswer | null>(null);
  /** The time that is being checked or was checked; null before the first check and after Stop. */
  win = $state<CauseWindow | null>(null);
  /** The checked time a new range cleared, until the next check. */
  lost = $state<CauseWindow | null>(null);
  failText = $state('');
  more = $state(false);
  compareOpen = $state(false);
  open = $state<Record<string, boolean>>({});
  /** How many reads were sent (for the tests: a time that is too long sends none). */
  sent = 0;
  private deps: CauseRunDeps;
  private abort: AbortController | null = null;

  constructor(deps: CauseRunDeps) { this.deps = deps; }

  /** The answer that may be shown: none while the boxes hold a wrong time, so two different times are never on one screen. */
  get shown(): CauseAnswer | null { return this.status === 'answer' && !this.error ? this.answer : null; }

  private halt() { this.abort?.abort(); this.abort = null; }
  private fold() { this.more = false; this.compareOpen = false; this.open = {}; }
  private boxes(w: CauseWindow) { this.from = this.deps.wall(w.startMs); this.to = this.deps.wall(w.endMs); }

  /** The range the charts show changed: a checked time that still fits is kept with its answer; one that does not is cleared and named. */
  rangeChanged(range: CauseWindow) {
    this.error = '';
    this.lost = null;
    if (this.win && !fitsRange(this.win, range)) {
      this.halt();
      this.lost = this.win;
      this.win = null;
      this.answer = null;
      this.status = 'first';
      this.fold();
    }
    this.boxes(this.win ?? range);
  }

  /** The zone choice changed: the boxes say the same moments in the new zone. */
  rezone(range: CauseWindow) { if (!this.error) this.boxes(this.win ?? range); }

  /** Check this time: reads the boxes, says what is wrong with them, and sends nothing for a wrong or too long time. */
  submit(range: CauseWindow): void {
    const r = readTimes(this.from, this.to, this.deps.zone(), range);
    if ('error' in r) { this.error = r.error; return; }
    this.error = '';
    this.ask(r.startMs, r.endMs);
  }

  /** Checks a time when it is 24 hours or less; a longer one is not sent, and the page says so. */
  ask(startMs: number, endMs: number): void {
    if (endMs - startMs <= MAX_WINDOW_MS) { void this.check(startMs, endMs); return; }
    this.halt();
    this.error = '';
    this.lost = null;
    this.win = { startMs, endMs };
    this.boxes(this.win);
    this.answer = null;
    this.status = 'toolong';
    this.fold();
  }

  /** Use the whole range shown. */
  whole(range: CauseWindow) { this.ask(range.startMs, range.endMs); }

  /** Swap them: the two boxes change places and are read again. */
  swap(range: CauseWindow) { const f = this.from; this.from = this.to; this.to = f; this.submit(range); }

  /** Reads one window. The boxes show it. */
  async check(startMs: number, endMs: number): Promise<void> {
    this.halt();
    const mine = new AbortController();
    this.abort = mine;
    this.error = '';
    this.lost = null;
    this.win = { startMs, endMs };
    this.boxes(this.win);
    this.answer = null;
    this.failText = '';
    this.status = 'loading';
    this.fold();
    this.sent++;
    try {
      const raw = await this.deps.read({ start: new Date(startMs).toISOString(), end: new Date(endMs).toISOString() }, mine.signal);
      if (mine.signal.aborted) return;
      const got = readCauseAnswer(raw);
      if (!got) { this.failText = this.deps.badAnswer; this.status = 'failed'; return; }
      this.answer = got;
      this.status = 'answer';
    } catch (error) {
      if (mine.signal.aborted) return;
      this.failText = this.deps.failure(error);
      this.status = 'failed';
    } finally {
      if (this.abort === mine) this.abort = null;
    }
  }

  /** Try again repeats the same time. */
  retry() { if (this.win) void this.check(this.win.startMs, this.win.endMs); }

  /** Stop keeps the times in the boxes and shows no answer. */
  stop() { this.halt(); this.win = null; this.answer = null; this.status = 'first'; }

  /** Leaving the charts stops a read that is still running. */
  dispose() { this.halt(); }
}

/** The run of one Blackbox: it reads POST /api/blackbox/{id}/suspects, the route behind `unravis blackbox suspects` and blackbox_get_suspects. */
export function causeRunFor(id: string, wall: (ms: number) => string, zone: () => string): CauseRun {
  return new CauseRun({
    read: (body, signal) => blackboxApi.suspects(id, body, signal),
    wall, zone,
    failure: (error) => refusalText(error, BB_REFUSAL),
    badAnswer: CAUSE_TEXT.badAnswer
  });
}
