/**
 * Summary first (BL-1009 P-18), with no DOM and no fetch of its own. On a window over 2 hours the charts ask the recorder's
 * stored per-minute summaries first and draw those lines at once, then read every reading as before; the full answer takes
 * the summary's place part by part and, when the read is done, nothing of the summary is left on screen.
 *
 * The two reads never run at the same time: the full read starts when the summary read has answered, failed or been given
 * up after `waitMs`. A summary that is not quick, has no stored hour, or holds under half of the range is not drawn. Only
 * the lines come from the summary: every other part of the screen waits for the full read as it always did.
 */
import type { RangePlan } from './blackboxRange';
import type { LoadState, LoadStatus, RangeLoad } from './blackboxRangeLoad';
import { readSeriesAnswer, type SeriesAnswer, type SeriesLine, type SeriesRequest } from './blackboxSeries';

/** The summaries answer only a window over this long (the server's own rule for "auto"). */
export const SUMMARY_OVER_MS = 2 * 3_600_000;
/** How long the summary may take before it is given up and the full read starts without it. */
export const SUMMARY_WAIT_MS = 3000;
/** A summary that holds less than this share of the range is not drawn. */
const SUMMARY_MIN_SHARE = 0.5;

/** The stretch the plan reads: the oldest part's start to the newest part's end. */
const readSpan = (plan: RangePlan): { startMs: number; endMs: number } => ({ startMs: plan.chunks[plan.chunks.length - 1].startMs, endMs: plan.chunks[0].endMs });

/** Whether this range is long enough for the summary to be asked first. */
export function wantsSummary(plan: RangePlan): boolean {
  if (!plan.chunks.length) return false;
  const { startMs, endMs } = readSpan(plan);
  return endMs - startMs > SUMMARY_OVER_MS;
}

/** The summary ask for a plan: the stored summaries only, so a recorder that keeps none answers at once. */
export function summaryRequest(plan: RangePlan, width: number): SeriesRequest {
  const { startMs, endMs } = readSpan(plan);
  return { start: new Date(startMs).toISOString(), end: new Date(endMs).toISOString(), width, resolution: 'auto', storedOnly: true };
}

export interface SummaryPreview {
  answer: SeriesAnswer;
  /** From when the summary holds the range. */
  fromMs: number;
  /** True when it holds the whole stretch that is read. */
  whole: boolean;
}

const isObj = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v);

/** The summary answer when it can stand in for the lines, else null: not a summary, no stored hour, no point, or under half of the range. */
export function readSummaryPreview(raw: unknown, plan: RangePlan): SummaryPreview | null {
  if (!isObj(raw) || raw.resolution !== 'minute' || !isObj(raw.summary)) return null;
  if (!(typeof raw.summary.summaryHours === 'number' && raw.summary.summaryHours > 0)) return null;
  const answer = readSeriesAnswer(raw);
  if (!answer || !plan.chunks.length || !answer.lines.some((l) => l.points.length)) return null;
  const { startMs, endMs } = readSpan(plan);
  const covered = answer.coveredFrom ? Date.parse(answer.coveredFrom) : startMs;
  if (!Number.isFinite(covered)) return null;
  // Nothing older than the oldest saved reading exists, so that stretch is not missing from the summary.
  const oldest = answer.oldestSaved ? Date.parse(answer.oldestSaved) : NaN;
  const from = Math.max(startMs, Number.isFinite(oldest) ? Math.min(oldest, endMs) : startMs);
  const fromMs = Math.max(covered, from);
  if (endMs - fromMs < (endMs - from) * SUMMARY_MIN_SHARE) return null;
  return { answer, fromMs, whole: fromMs - from < 60_000 };
}

/** What the chart's lines come from while a summary is in hand. */
export type SummaryStage = 'summary' | 'mixed';
export interface SummaryChart {
  /** The answer the lines and their gaps are drawn from. */
  answer: SeriesAnswer;
  /** 'summary': only the summary is drawn. 'mixed': every reading from `fullFromMs`, the summary before it. */
  stage: SummaryStage;
  /** From when the summary holds the range. */
  summaryFromMs: number;
  /** From when every reading is loaded (stage 'mixed'). */
  fullFromMs: number;
}

/**
 * The lines to draw while a summary is in hand, or null when the full answer stands alone (no summary, the read is done, or
 * the full answer already reaches as far back as the summary). With parts of the full read loaded, each line keeps its full
 * points and gets the summary's points before them; nothing else of the full answer changes.
 */
export function summaryChart(full: SeriesAnswer | null, status: LoadStatus | undefined, fullFromMs: number, preview: SummaryPreview | null): SummaryChart | null {
  if (!preview) return null;
  const s = preview.answer;
  if (!full) return { answer: s, stage: 'summary', summaryFromMs: preview.fromMs, fullFromMs: NaN };
  if (status === 'done' || !(fullFromMs > preview.fromMs)) return null;
  const step = Math.max(1, s.bucketSeconds) * 1000;
  // A summary point stands for the stretch after its time: one that reaches into the loaded part is left out.
  const before = (l: SeriesLine) => l.points.filter((p) => p[0] + step <= fullFromMs);
  const older = new Map(s.lines.map((l) => [l.key, before(l)] as const));
  if (![...older.values()].some((pts) => pts.length)) return null;
  const have = new Set(full.lines.map((l) => l.key));
  const lines: SeriesLine[] = [
    ...full.lines.map((l) => { const pts = older.get(l.key); return pts?.length ? { ...l, points: [...pts, ...l.points] } : l; }),
    ...s.lines.filter((l) => !have.has(l.key) && older.get(l.key)?.length).map((l) => ({ ...l, points: older.get(l.key)! }))
  ];
  // The summary's gaps before the loaded part; one that reaches into it ends where the loaded part starts, so the line still breaks there.
  const gaps = [
    ...s.gaps.filter((g) => Date.parse(g.from) < fullFromMs).map((g) => (Date.parse(g.to) > fullFromMs ? { ...g, to: new Date(fullFromMs).toISOString(), seconds: Math.floor((fullFromMs - Date.parse(g.from)) / 1000) } : g)),
    ...full.gaps
  ];
  return { answer: { ...full, lines, gaps }, stage: 'mixed', summaryFromMs: preview.fromMs, fullFromMs };
}

/** The picked lines to draw from a summary: the person's own picks when the summary has any of them, else the usual first lines. */
export function summaryKeys(picked: string[], lines: SeriesLine[], defaults: (lines: SeriesLine[]) => string[]): string[] {
  const have = new Set(lines.map((l) => l.key));
  return picked.some((k) => have.has(k)) ? picked : defaults(lines);
}

export interface SummaryFirstLoad extends RangeLoad {
  /** The summary in hand, or null. It stays until the load is thrown away; summaryChart decides whether it is still drawn. */
  preview(): SummaryPreview | null;
}

export interface SummaryFirstOptions {
  plan: RangePlan;
  /** Reads the summary; null when this range does not ask for one. */
  read: ((signal: AbortSignal) => Promise<unknown>) | null;
  /** Told when the summary phase starts and when a stop ends it. The full load tells its own changes, the first as soon as the summary phase is over. */
  onChange: () => void;
  waitMs?: number;
  /** For tests: the timer of the wait. */
  setTimer?: (run: () => void, ms: number) => unknown;
  clearTimer?: (id: unknown) => void;
}

/** Puts the summary read in front of a full load. The result is used exactly as the full load is. */
export function createSummaryFirst(full: RangeLoad, opt: SummaryFirstOptions): SummaryFirstLoad {
  const setTimer = opt.setTimer ?? ((run, ms) => setTimeout(run, ms));
  const clearTimer = opt.clearTimer ?? ((id) => clearTimeout(id as ReturnType<typeof setTimeout>));
  let asked = false;
  let preview: SummaryPreview | null = null;
  // The summary read in flight: its controller and the way to end the wait for it.
  const flight: { phase: { ctl: AbortController; end: (stopped: boolean) => void } | null } = { phase: null };
  const inFlight = () => flight.phase;
  const waiting: LoadState = { status: 'loading', answer: null, progress: 0 };

  async function run() {
    if (flight.phase) return;
    if (!asked && opt.read) {
      asked = true;
      const ctl = new AbortController();
      let timer: unknown;
      // Three ways out: the summary answered (or failed), it was not quick, or the load was stopped.
      const out = await new Promise<{ raw: unknown; stopped: boolean }>((resolve) => {
        flight.phase = { ctl, end: (stopped) => resolve({ raw: null, stopped }) };
        timer = setTimer(() => resolve({ raw: null, stopped: false }), opt.waitMs ?? SUMMARY_WAIT_MS);
        opt.onChange();
        opt.read!(ctl.signal).then((raw) => resolve({ raw, stopped: false }), () => resolve({ raw: null, stopped: false }));
      });
      clearTimer(timer);
      // A summary read that is still running is dropped before the full read starts, so the two never run together.
      ctl.abort();
      // A stop can also land after the answer settled and before this line runs: then this phase is no longer the one in flight.
      const stopped = out.stopped || inFlight()?.ctl !== ctl;
      if (stopped) return;
      flight.phase = null;
      preview = readSummaryPreview(out.raw, opt.plan);
    }
    await full.run();
  }

  return {
    state: () => (flight.phase ? waiting : full.state()),
    preview: () => preview,
    run,
    stop() {
      const ended = flight.phase;
      if (!ended) { full.stop(); return; }
      flight.phase = null;
      ended.end(true);
      opt.onChange();
    }
  };
}
