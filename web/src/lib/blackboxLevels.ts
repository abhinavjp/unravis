// The level picker under Process list (BL-1018): how many programs the Recorder lists each time it records. Pure: no DOM, no fetch.
// Contract: docs/prototypes/contracts/blackbox-record-processes.md. The costs are measured (docs/blackbox/BL-1018-footprint.md).

import type { Selection } from './blackboxChecks';

export interface Level { v: string; name: string; cpu?: number; mem?: number; day: number; days: number }

/** The six levels, in the order they are drawn. `top10` is today's behaviour and the default. */
export const LEVELS: readonly Level[] = [
  { v: 'top5', name: 'Top 5', cpu: 5, mem: 3, day: 7, days: 7 },
  { v: 'top10', name: 'Top 10', cpu: 10, mem: 5, day: 14, days: 7 },
  { v: 'top20', name: 'Top 20', cpu: 20, mem: 10, day: 26, days: 7 },
  { v: 'top50', name: 'Top 50', cpu: 50, mem: 25, day: 61, days: 7 },
  { v: 'top100', name: 'Top 100', cpu: 100, mem: 50, day: 117, days: 7 },
  { v: 'all', name: 'Every program', day: 490, days: 4 }
];
export const DEFAULT_LEVEL = 'top10';
/** The capability word of a recorder that reads `record.processScope`. */
export const SCOPE_CAPABILITY = 'record.processScope';

const find = (v: string): Level | undefined => LEVELS.find((l) => l.v === v);
/** A saved or typed value as one of the six levels: absent and the old word `top` read as `top10`; anything unknown reads as `top10`. */
export const normalizeLevel = (v: string | undefined | null): string => (v === 'top' || !v || !find(v) ? DEFAULT_LEVEL : v);
export const levelOf = (s: Pick<Selection, 'processScope'>): string => normalizeLevel(s.processScope);
/** "Top 10", "Top 50", "Every program". */
export const levelName = (v: string): string => find(normalizeLevel(v))?.name ?? 'Top 10';
/** The radio label: "Top 10 (default)", "Every program (safety limit 600)". */
export const levelLabel = (v: string): string => v === DEFAULT_LEVEL ? 'Top 10 (default)' : v === 'all' ? 'Every program (safety limit 600)' : levelName(v);
export const levelDay = (v: string): number => find(normalizeLevel(v))?.day ?? 14;
export const levelCost = (v: string): string => levelDay(v) + ' MB a day';
/** True when the draft level differs from the saved one. */
export const scopeChanged = (saved: Pick<Selection, 'processScope'>, draft: Pick<Selection, 'processScope'>): boolean => levelOf(saved) !== levelOf(draft);
/** The recorder lists these on a recorder that reports the capability; an answered list that leaves the word out is an older recorder, an unanswered one is not judged. */
export const recorderTooOldForLevels = (capabilities: readonly string[] | undefined): boolean => (capabilities?.length ?? 0) > 0 && !capabilities?.includes(SCOPE_CAPABILITY);

export const LV = {
  legend: 'How many programs to record, and disk used a day',
  saved: (v: string): string => 'Saved now: ' + levelName(v) + '.',
  /** The reason line under the radios. Empty for a Top level. */
  reasonFor: (v: string): string => v === 'all' ? 'Every running program, up to 600. Keeps about 4 days, not 7.' : '',
  needsList: 'Nothing is recorded while Process list is off. Turn it on to choose.',
  tooOld: 'This recorder is too old for this. Update the recorder first.',
  updateButton: 'Update the recorder',
  updating: 'Updating the recorder...',
  updated: 'Recorder updated.',
  updateFailed: 'The recorder could not be updated. Try again, or update it from the Recorder card.',
  pick: (v: string): string => 'Not saved yet. Press Save to record the ' + levelName(v) + ', about ' + levelCost(v) + '.',
  all: 'Not saved yet. This lists every running program each time it records, about ' + levelCost('all') + '. Press Save to confirm.',
  back: 'Not saved yet. Press Save to go back to the Top 10, about ' + levelCost('top10') + '.',
  /** The pending line for a level that differs from what is saved. */
  pending: (saved: string, draft: string): string => normalizeLevel(saved) === normalizeLevel(draft) ? '' : draft === 'all' ? LV.all : draft === DEFAULT_LEVEL ? LV.back : LV.pick(draft),
  cascade: 'Process list is off, so your pick went back to Top 10.',
  still: 'Programs recorded is back at Top 10. Pick a higher level again if you want it.',
  /** What the save bar's "Changed:" line says about the level. */
  changed: (from: string, to: string): string => 'Changed: How many programs to record, ' + levelName(from) + ' (' + levelCost(from) + ') to ' + levelName(to) + ' (' + levelCost(to) + ')',
  /** The saved strip, appended to the screen's own "Saved." words. */
  savedStrip: (previous: string, now: string): string => now === 'all'
    ? 'Every program is now recorded, about ' + levelCost('all').replace('a day', 'of disk a day') + '. To go back, pick ' + levelName(previous) + ' and press Save.'
    : now === DEFAULT_LEVEL ? 'Back to the Top 10.' : 'Now recording the ' + levelName(now) + ', about ' + levelCost(now) + '.',
  listOff: 'Process list is now off. No programs are recorded.',
  fold: 'Cost and history details',
  foldLess: 'Less detail',
  foldTable: 'What each level costs. One reading every 15 seconds, measured on 9 Dec 2026 on a PC with 608 programs.',
  headLevel: 'Level', headRows: 'Rows each time', headDisk: 'Disk a day', headKept: 'History kept',
  rowsOf: (l: Level): string => l.cpu && l.mem ? 'up to ' + (l.cpu + l.mem) : 'all, up to 600',
  daysOf: (l: Level): string => l.days + ' days',
  foldParas: [
    'Each Top level keeps that many of the busiest programs by processor, plus about half as many of the biggest by memory. Server speed is hardly touched: about 0.5 ms of work each time it records. The list of running programs is read again every time it records, so "every program" means every program running at that moment. The safety limit of 600 is fixed: any program beyond it is counted, not listed, and recording never stops.',
    'Your existing recordings stay until the 2 GB history limit is reached; then the oldest go first. At the Top levels that is about 7 days. With every program it is about 4, so the oldest 3 days are removed sooner. A small quiet program can be missed below every program.',
    'Saved for each program: its name, when it started, and how much processor and memory it uses. Never its path or command line.'
  ],
  foldHint: 'To see a change from a terminal (you still save it here):',
  foldCommand: 'unravis blackbox record set --area recorder --process-scope top50'
};
