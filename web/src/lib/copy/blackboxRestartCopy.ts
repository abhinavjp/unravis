import type { LintEntry } from './copylint';

/** Words of the "recorder restarting" states (BL-1049), copied from the approved prototype (blackbox-status-charts-PROTOTYPE.html, constant RST). */
export const RESTART = {
  title: 'Applying your change',
  restart: 'The recorder is restarting. This usually takes under a minute. You do not need to do anything.',
  slow: 'This is taking longer than usual. You do not need to do anything yet.',
  windows: 'Waiting for your OK in the Windows permission window. It may be behind your other windows.',
  since: (seconds: number): string => 'Started ' + seconds + ' s ago',
  note: 'Last reading before the restart',
  lateHead: 'Recorder unreachable',
  late1: 'The recorder has not answered for 90 seconds after the restart.',
  late2: 'Open Windows Services, find "Unravis Blackbox" and start it if it is stopped. Then press Check again.',
  checkAgain: 'Check again',
  checkedAgain: 'Checked again. Still no answer.',
  // The Recorder card.
  cardRestarting: 'Restarting',
  cardWindows: 'Waiting for you',
  cardUnreachable: 'Unreachable',
  cardLate: 'No answer for 90 s.',
  lastRead: (when: string): string => 'Last read ' + when + '.',
  // The other cards keep their last reading.
  lastKnown: (word: string): string => 'Last known: ' + word,
  notChecked: 'Not checked',
  cannot: 'Cannot check right now: the recorder is not answering.',
  // Why a button is off.
  whyWait: 'Wait until the restart finishes',
  whyWindows: 'Waiting for your answer in the Windows window',
  whyLate: 'The recorder is not answering. Fix that first (see the red box)',
  // After the recorder answers again.
  restarted: 'Restarted. Recording again.'
};

export function restartCopyEntries(): LintEntry[] {
  const entries: LintEntry[] = [];
  for (const [id, value] of Object.entries(RESTART)) {
    entries.push({ id: 'restart.' + id, text: typeof value === 'string' ? value : id === 'since' ? RESTART.since(12) : id === 'lastRead' ? RESTART.lastRead('18:55') : RESTART.lastKnown('Recording') });
  }
  return entries;
}
