/**
 * The state of "Find the cause" for one open Charts window (BL-1178): the two time boxes, the one read that is running and its answer.
 * It lives beside the charts, not in the panel, so the answer stays while Busiest programs, What happened or Server details is open.
 * One read at a time: a newer one stops the older one, whose late answer is dropped. An answer is only ever shown for the time that
 * was asked (`win`): when the boxes were changed while it was read, the page names that time beside the title (`late`).
 */
import { blackboxApi, refusalText } from './blackbox';
import { BB_REFUSAL } from './copy/blackboxCopy';
import { CAUSE_TEXT } from './copy/blackboxCauseCopy';
import { MAX_WINDOW_MS, fitsRange, readCauseAnswer, readTimes, shortenedStart, type CauseAnswer, type TimesError } from './blackboxCause';

const MINUTE = 60_000;
export type CauseStatus = 'first' | 'loading' | 'failed' | 'toolong' | 'answer';
export interface CauseWindow { startMs: number; endMs: number }
export interface CauseRunDeps {
  /** POST /api/blackbox/{id}/suspects for one window. */
  read: (body: { start: string; end: string }, signal: AbortSignal) => Promise<unknown>;
  /** A moment as a time box holds it ("14:05", with its day when the range shown covers two days), in the chosen zone. */
  box: (ms: number, range: CauseWindow) => string;
  /** The zone the boxes are read in. */
  zone: () => string;
  /** When the first reading was written (NaN when not known): a time that starts before it is shortened to it. */
  first?: () => number;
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
  /** True when the answer came after the boxes were changed, until the next check or until the boxes are written again. */
  private cameLate = $state(false);
  failText = $state('');
  more = $state(false);
  compareOpen = $state(false);
  open = $state<Record<string, boolean>>({});
  /** How many reads were sent (for the tests: a time that is too long sends none). */
  sent = 0;
  private deps: CauseRunDeps;
  private abort: AbortController | null = null;
  /** The range the charts show, as rangeChanged last gave it: the boxes say a day when it covers two. */
  private range: CauseWindow | null = null;

  constructor(deps: CauseRunDeps) { this.deps = deps; }

  /** The answer that may be shown: none while the boxes hold a wrong time, so two different times are never on one screen. */
  get shown(): CauseAnswer | null { return this.status === 'answer' && !this.error ? this.answer : null; }

  /** True while a read is running. */
  get reading(): boolean { return this.abort !== null; }
  /** True when the boxes no longer say the checked time: the person is typing another one. */
  get edited(): boolean {
    const w = this.win;
    if (!w) return false;
    const r = this.range ?? w;
    return this.from.trim() !== this.deps.box(w.startMs, r) || this.to.trim() !== this.deps.box(w.endMs, r);
  }

  /**
   * True when the answer shown came after the boxes were changed and they still say another time: it is the answer of the time that
   * was asked (`win`), not of what the boxes say, so the page names its time beside the title. Boxes changed after an answer is
   * shown do not count (the approved screen keeps the findings as they are).
   */
  get late(): boolean { return this.cameLate && this.edited; }

  private halt() { this.abort?.abort(); this.abort = null; }
  /** A read that was stopped by a wrong time in the boxes leaves no "Checking…" behind once the wrong time is gone. */
  private settle() { if (this.status === 'loading' && !this.abort) { this.win = null; this.answer = null; this.status = 'first'; } }
  private fold() { this.more = false; this.compareOpen = false; this.open = {}; }
  private boxes(w: CauseWindow) { const r = this.range ?? w; this.from = this.deps.box(w.startMs, r); this.to = this.deps.box(w.endMs, r); }

  /** The range the charts show changed: a checked time that still fits is kept with its answer; one that does not is cleared and named. */
  rangeChanged(range: CauseWindow) {
    this.range = range;
    this.error = '';
    this.lost = null;
    this.settle();
    if (this.win && !fitsRange(this.win, range)) {
      this.halt();
      this.lost = this.win;
      this.win = null;
      this.answer = null;
      this.status = 'first';
      this.fold();
    }
    this.boxes(this.win ?? range);
    this.cameLate = false;
  }

  /** The zone choice changed: the boxes say the same moments in the new zone. */
  rezone(range: CauseWindow) {
    this.range = range;
    if (this.error) return;
    this.boxes(this.win ?? range);
    this.cameLate = false;
  }

  /** Check this time: reads the boxes, says what is wrong with them, and sends nothing for a wrong or too long time. */
  submit(range: CauseWindow): void {
    this.range = range;
    const r = readTimes(this.from, this.to, this.deps.zone(), range);
    if ('error' in r) {
      this.error = r.error;
      // The page shows only the wrong time now (no "Checking…", no Stop), so a read that is still running is stopped: one read at a
      // time, and none that the person cannot see or stop. Its late answer is dropped.
      if (this.status === 'loading') { this.halt(); this.win = null; }
      return;
    }
    this.error = '';
    this.ask(r.startMs, r.endMs);
  }

  /** Checks a time when it is 24 hours or less; a longer one is not sent, and the page says so. */
  ask(startMs: number, endMs: number): void {
    // The boxes hold whole minutes, so a whole minute is what is checked: the time on the screen is the time that was asked.
    const from = Math.floor(startMs / MINUTE) * MINUTE, to = Math.floor(endMs / MINUTE) * MINUTE;
    if (to - from >= MINUTE) { startMs = from; endMs = to; }
    // Nothing is recorded before the first reading, so a time that can be checked starts there; the page says so (CAUSE_TEXT.coverage).
    // A time that is too long as the person chose it is not shortened: the page says it is too long.
    if (endMs - startMs <= MAX_WINDOW_MS) { void this.check(shortenedStart(startMs, endMs, this.deps.first?.() ?? NaN) ?? startMs, endMs); return; }
    this.halt();
    this.error = '';
    this.lost = null;
    this.win = { startMs, endMs };
    this.boxes(this.win);
    this.answer = null;
    this.cameLate = false;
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
    this.cameLate = false;
    this.failText = '';
    this.status = 'loading';
    this.fold();
    this.sent++;
    try {
      const raw = await this.deps.read({ start: new Date(startMs).toISOString(), end: new Date(endMs).toISOString() }, mine.signal);
      if (mine.signal.aborted) return;
      const got = readCauseAnswer(raw);
      if (!got) { this.failText = this.deps.badAnswer; this.status = 'failed'; return; }
      // The boxes were changed while this read ran: the answer is still the one that was asked for, and is shown with its time.
      this.cameLate = this.edited;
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
  stop() { this.halt(); this.win = null; this.answer = null; this.cameLate = false; this.status = 'first'; }

  /** Leaving the charts stops a read that is still running. */
  dispose() { this.halt(); }
}

/** The run of one Blackbox: it reads POST /api/blackbox/{id}/suspects, the route behind `unravis blackbox suspects` and blackbox_get_suspects. */
export function causeRunFor(id: string, box: (ms: number, range: CauseWindow) => string, zone: () => string, first: () => number = () => NaN): CauseRun {
  return new CauseRun({
    read: (body, signal) => blackboxApi.suspects(id, body, signal),
    box, zone, first,
    failure: (error) => refusalText(error, BB_REFUSAL),
    badAnswer: CAUSE_TEXT.badAnswer
  });
}
