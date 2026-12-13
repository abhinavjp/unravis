import type { BlackboxItem } from './blackbox';
import { RESTART as T } from './copy/blackboxRestartCopy';
import type { AreaCard, Headline } from './blackboxAreas';

/** The poll interval while a restart is shown (BL-1049). */
export const RESTART_POLL_MS = 2000;
/** From this many seconds the text says it takes longer than usual. */
export const RESTART_SLOW_SECONDS = 60;
const DEFAULT_GRACE = 90;

export type RestartKind = 'restart' | 'slow' | 'windows' | 'late';
export interface RestartView { kind: RestartKind; seconds: number }

/**
 * What the status screens show for a restart of the recorder on this PC, or null. The server decides: `restarting` is set and the
 * state says "unreachable" only after the grace; the page never turns "unreachable" or "stopped" into a red state by itself.
 */
export function restartOf(item: BlackboxItem | undefined): RestartView | null {
  const r = item?.restarting;
  if (!item || !item.thisPc || !r) return null;
  const seconds = Math.max(0, Math.floor(r.elapsedSeconds || 0));
  const grace = r.graceSeconds > 0 ? r.graceSeconds : DEFAULT_GRACE;
  if (item.state.state === 'unreachable' && seconds >= grace) return { kind: 'late', seconds };
  if (r.waitingForWindows) return { kind: 'windows', seconds };
  return { kind: seconds >= RESTART_SLOW_SECONDS ? 'slow' : 'restart', seconds };
}

/** Why the buttons that act on the recorder are off, or '' when they are on. */
export function restartReason(view: RestartView | null): string {
  return !view ? '' : view.kind === 'late' ? T.whyLate : view.kind === 'windows' ? T.whyWindows : T.whyWait;
}

/** The words of the headline, the list row and the strip on the detail screens. */
export function restartHead(view: RestartView, again = false): { tone: 'idle' | 'bad'; text: string; sub: string; counter: string } {
  if (view.kind === 'late') return { tone: 'bad', text: T.lateHead, sub: (again ? T.checkedAgain : T.late1) + ' ' + T.late2, counter: '' };
  const sub = view.kind === 'windows' ? T.windows : view.kind === 'slow' ? T.slow : T.restart;
  return { tone: 'idle', text: T.title, sub, counter: view.kind === 'windows' ? '' : T.since(view.seconds) };
}

/**
 * The cards while the recorder restarts: the Recorder card is neutral (red only after the grace), every other card keeps its last
 * reading and is marked `stale` ("Last known: ..."). After the grace, parts that were never set up say they cannot be checked.
 */
export function restartCards(cards: AreaCard[], view: RestartView | null, last: string): AreaCard[] {
  if (!view) return cards;
  const late = view.kind === 'late';
  return cards.map((card) => {
    if (card.id === 'recorder') {
      return late ? { ...card, tone: 'bad', word: T.cardUnreachable, note: T.cardLate, off: undefined }
        : { ...card, tone: 'idle', word: view.kind === 'windows' ? T.cardWindows : T.cardRestarting, note: last ? T.lastRead(last) : card.note, off: undefined };
    }
    if (late && card.off) return { ...card, stale: true, unknown: true, word: T.notChecked, note: T.cannot };
    return { ...card, stale: true };
  });
}

/** The headline over the cards while the recorder restarts. */
export function restartHeadline(view: RestartView, again = false): Headline {
  const head = restartHead(view, again);
  return { tone: head.tone, text: head.text, sub: head.counter ? head.sub + ' ' + head.counter : head.sub };
}

export const restartedLine = (item: BlackboxItem): string => item.thisPc && item.restartNote ? T.restarted : '';
