/**
 * Reads one planned range part by part, newest first, and keeps what arrived. No DOM and no fetch of its own: the caller
 * passes `read`. A part too big for one read is halved; a stop or a failure keeps the loaded parts, and run() carries on
 * with the rest. Nothing unread is ever reported as read.
 */
import { chunkCutShort, mergeAnswers, splitChunk, type Chunk, type RangePlan } from './blackboxRange';
import type { SeriesAnswer } from './blackboxSeries';

export type LoadStatus = 'loading' | 'stopped' | 'failed' | 'done';
export interface LoadState {
  status: LoadStatus;
  /** The loaded parts as one answer; null before the first part. */
  answer: SeriesAnswer | null;
  /** Share of the planned reads already loaded, by time, 0 to 1. */
  progress: number;
  /** What the failed read threw; undefined unless status is 'failed'. */
  error?: unknown;
}
export type ReadPart = (chunk: Chunk, signal: AbortSignal) => Promise<SeriesAnswer | null>;

export interface RangeLoad {
  state(): LoadState;
  /** Reads what is still missing. Does nothing while a read is running or when everything is loaded. */
  run(): Promise<void>;
  /** Drops the read in flight. Loaded parts stay. */
  stop(): void;
}

export function createRangeLoad(plan: RangePlan, read: ReadPart, onChange: (s: LoadState) => void): RangeLoad {
  let queue: Chunk[] = [...plan.chunks];
  const done: Array<{ chunk: Chunk; answer: SeriesAnswer }> = [];
  let state: LoadState = { status: 'stopped', answer: null, progress: 0 };
  let ctl: AbortController | null = null;

  const length = (cs: Chunk[]) => cs.reduce((n, c) => n + c.endMs - c.startMs, 0);
  const set = (status: LoadStatus, error?: unknown) => {
    const got = length(done.map((d) => d.chunk)), left = length(queue);
    state = { status, answer: state.answer, progress: got + left ? got / (got + left) : 1, ...(status === 'failed' ? { error } : {}) };
    onChange(state);
  };

  async function run() {
    if (ctl || !queue.length) return;
    const mine = (ctl = new AbortController());
    set('loading');
    try {
      while (queue.length) {
        const chunk = queue[0];
        const answer = await read(chunk, mine.signal);
        if (mine.signal.aborted) return;
        if (!answer) throw null;
        const halves = chunkCutShort(chunk, answer) ? splitChunk(chunk) : null;
        if (halves) { queue.splice(0, 1, ...halves); continue; }
        const merged = mergeAnswers([...done, { chunk, answer }]);
        if (!merged) throw null;
        done.push({ chunk, answer });
        queue.shift();
        // Nothing older than the oldest saved reading exists, so those reads are not made.
        const oldest = answer.oldestSaved ? Date.parse(answer.oldestSaved) : NaN;
        if (Number.isFinite(oldest)) queue = queue.filter((c) => c.endMs > oldest);
        state = { ...state, answer: merged };
        set(queue.length ? 'loading' : 'done');
      }
    } catch (e) {
      if (mine.signal.aborted) return;
      set('failed', e);
    } finally {
      if (ctl === mine) ctl = null;
    }
  }

  return {
    state: () => state,
    run,
    stop() {
      if (!ctl) return;
      ctl.abort();
      ctl = null;
      set('stopped');
    }
  };
}
