import type { LintEntry } from './copylint';
import { saveFailText, type SaveFailDetail } from './zoneChoiceCopy';

/**
 * Every sentence in the Import files popup, in one place so the copy lint and a reviewer can read them together.
 * Wording is taken from prototype/import-popup-WIREFRAME.html. A computer is a server Unravis has been told about;
 * a server name is the name a log file says wrote it (see the glossary in deck.ts).
 */

export const filesWord = (n: number): string => (n === 1 ? ' file' : ' files');

export const POPUP_TEXT = {
  title: 'Add files',
  stepNames: ['Choose', 'Check', 'Result'],
  prog: {
    1: 'Step 1 of 3 · Choose files to import',
    2: 'Step 2 of 3 · Check files with the server before import',
    '3importing': 'Step 3 of 3 · Importing — do not close',
    '3result': 'Step 3 of 3 · Result'
  },

  dropTitle: 'Drop files or a folder here',
  dropSub: 'IIS web logs, log4net, SQL error logs, Windows event logs. Text and CSV only.',
  addFiles: 'Add files',
  addFolder: 'Add a folder',
  continueBtn: 'Continue',
  nothingSent: 'Nothing is sent until you press Add.',

  checking: (n: number): string => 'Checking ' + n + filesWord(n) + ' with the server…',
  checkingSub: 'Nothing is imported yet.',

  fixTitleNeedsComputer: (n: number, name: string, kind: string): string => n + ' ' + kind + filesWord(n) + (n === 1 ? ' comes' : ' come') + ' from ' + name + ', which is not on your computer list.',
  fixHelpNeedsComputer: 'Unravis will not guess which computer wrote a log. Add it once and every file from that server is accepted.',
  fixNoteIis: 'IIS logs are already UTC, no time zone needed.',
  fixAccept: (name: string, n: number): string => 'Add ' + name + ' as a computer and accept ' + n + filesWord(n),
  fixLeaveOut: (n: number): string => 'Leave ' + (n === 1 ? 'this ' : 'these ') + n + filesWord(n) + ' out',
  fixAddAll: (n: number): string => 'Add all ' + n + ' servers',
  fixResolved: (name: string, n: number): string => 'Added ' + name + ', ' + n + filesWord(n) + ' accepted',
  fixUndo: 'Undo',
  fixBringBack: 'Bring them back',
  fixLeftOut: (n: number, kind: string): string => n + ' ' + kind + filesWord(n) + ' left out',
  fixNoComputerTitle: (n: number, kind: string): string => n + ' ' + kind + filesWord(n) + (n === 1 ? ' does not say which computer wrote it.' : ' do not say which computer wrote them.'),
  fixNameLabel: 'Name of the computer',
  fixNameFromFile: 'The name comes from the file, so it cannot be changed here.',
  fixNameHint: 'Suggested from the folder name. Change it if wrong.',
  fixZoneLabel: 'Time zone of its clock',
  fixZoneHelp: 'This log uses the computer\u2019s own clock, so the time zone changes where events land on the timeline.',
  fixZoneFromList: (name: string, zone: string): string => 'Suggested: ' + zone + ', the zone saved for ' + name + '. Change it if the clock is set to another zone.',
  fixZoneFromCase: (zone: string): string => 'Suggested: ' + zone + ', the zone this case shows times in. Change it if the computer\u2019s clock is set to another zone.',
  fixZoneNone: 'No zone is suggested. Pick the zone the computer\u2019s clock is set to.',
  fixZonePick: 'Pick a time zone',
  fixZoneDiffers: (name: string, zone: string): string => name + ' is already saved with the zone ' + zone + '. Pick that zone, or give this computer another name.',
  fixAddWithZone: (name: string, zone: string, n: number): string => 'Add ' + name + ' with ' + (zone === '' ? 'its zone' : 'zone ' + zone) + ' and accept ' + n + filesWord(n),
  fixUseName: (name: string, n: number): string => 'Use ' + name + ' and accept ' + n + filesWord(n),

  yearTitle: (n: number, kind: string): string => (n === 1 ? 'This ' + kind + ' log does not say which year it was written in.' : n + ' ' + kind + ' logs do not say which year they were written in.'),
  yearHelp: 'Redis writes only the day and month on each line, so Unravis needs the year to place events on the timeline. We guessed from the file’s last-saved date. Change it if the log is from another year. If the log runs past New Year, Unravis moves on to the next year by itself.',
  yearLabel: 'Year this log was written',
  yearHint: 'A four-digit year, 2000 to 2100.',
  yearProblem: 'Use a four-digit year between 2000 and 2100, like 2026.',
  yearAccept: (year: string, n: number): string => 'Use ' + year + ' and accept ' + n + filesWord(n),
  yearResolved: (year: string, n: number): string => 'Year ' + year + ' added, ' + n + filesWord(n) + ' accepted',
  yearChange: 'Change the year',
  yearLeftOut: (n: number, kind: string): string => n + ' ' + kind + ' log' + (n === 1 ? '' : 's') + ' left out',
  yearSampleHead: 'What the file looks like',
  yearSampleGap: '(the gap is where the year would be)',

  notSupportedHead: (n: number): string => n + filesWord(n) + (n === 1 ? ' is' : ' are') + ' not supported',
  notSupportedReason: 'This file is not supported',
  removeFromList: 'Remove from list',
  remove: 'Remove',
  kindPickerPlaceholder: 'Tell us what this is',
  kinds: ['IIS web log', 'log4net', 'SQL error log', 'Windows event log', 'Hangfire', 'other'],

  ack: 'I understand this is read-only and nothing is changed on these computers',
  importBtn: (n: number): string => 'Add ' + n + filesWord(n),
  fixesNeeded: (n: number): string => n + (n === 1 ? ' fix' : ' fixes') + ' needed before you can add',

  discardTitle: (n: number): string => 'Discard ' + n + filesWord(n) + '?',
  discardBody: 'These files are still on the list. Discarding clears them and closes the popup.',
  discardKeep: 'Keep them',
  discardNow: 'Discard',

  checkFailed: 'The server could not check these files.',
  checkAgain: 'Check again',

  closeWhileImporting: 'An import is running. Press Cancel first.',
  closeWhileStopping: 'Cancel was pressed. Close this once the file being sent has finished.',
  addFailed: (name: string, reason: string, detail: SaveFailDetail = {}): string => name + ' could not be added. ' + saveFailText(reason, detail),

  impLine: (p: number, total: number): string => 'Importing ' + p + ' of ' + total + filesWord(total),
  cancel: 'Cancel',

  resultHero: (n: number): string => n + filesWord(n) + ' imported',
  resultImported: 'Imported',
  resultNotImported: 'Not imported',
  resultNoType: 'No file type chosen',
  resultReadAgain: 'Read again',
  resultReadingAgain: 'Reading again…',
  resultReadAgainHelp: 'Unravis still holds this file, so you do not need to choose it again.',
  resultFixZoneHelp: 'This log uses the computer’s own clock, so Unravis needs its time zone. Pick it, and the file is read again.',
  resultFixZoneButton: 'Save the time zone and read again',
  resultFixComputerHelp: 'This file names a computer that is not on your list. Add it, and the file is read again.',
  resultFixComputerButton: (name: string): string => 'Add ' + name + ' and read again',
  resultFixYearHelp: 'Redis writes only the day and month on each line. Give the year this log was written in, and the file is read again.',
  resultFixYearButton: (year: string): string => 'Use ' + year + ' and read again',
  resultFixYearLabel: 'Year this log was written',
  computersLine: (n: number, names: string): string => 'Added ' + n + (n === 1 ? ' computer: ' : ' computers: ') + names + '.',
  seeComputers: 'See computers',
  openTimeline: 'Open timeline',
  importMore: 'Import more',

  badge: { ready: 'ready', found: 'found', needsChecking: 'needs checking' }
} as const;

/** Every fixed sentence in POPUP_TEXT plus one sample of each built sentence, for the copy lint. */
export function popupCopyEntries(): LintEntry[] {
  const entries: LintEntry[] = [];
  const walk = (prefix: string, value: unknown) => {
    if (typeof value === 'string') entries.push({ id: prefix, text: value });
    else if (Array.isArray(value)) value.forEach((inner, index) => walk(prefix + '.' + index, inner));
    else if (value && typeof value === 'object') for (const [key, inner] of Object.entries(value)) walk(prefix + '.' + key, inner);
  };
  walk('popup.text', POPUP_TEXT);
  const T = POPUP_TEXT;
  const samples: Record<string, string> = {
    checking: T.checking(13),
    fixTitleNeedsComputer: T.fixTitleNeedsComputer(8, 'iis_sandboxapi', 'IIS'),
    fixAccept: T.fixAccept('iis_sandboxapi', 8),
    fixLeaveOut: T.fixLeaveOut(8),
    fixAddAll: T.fixAddAll(2),
    fixResolved: T.fixResolved('iis_sandboxapi', 8),
    fixLeftOut: T.fixLeftOut(8, 'IIS'),
    fixNoComputerTitle: T.fixNoComputerTitle(3, 'SQL error log'),
    fixUseName: T.fixUseName('sql-prod-2', 3),
    fixZoneFromList: T.fixZoneFromList('BG-SRV-UK-01', 'Europe/London'),
    fixZoneFromCase: T.fixZoneFromCase('Europe/London'),
    fixAddWithZone: T.fixAddWithZone('BG-SRV-UK-01', 'Europe/London', 1),
    fixZoneDiffers: T.fixZoneDiffers('BG-SRV-UK-01', 'Europe/London'),
    fixAddWithZoneNone: T.fixAddWithZone('BG-SRV-UK-01', '', 2),
    resultFixComputerButton: T.resultFixComputerButton('BG-SRV-UK-01'),
    resultFixYearButton: T.resultFixYearButton('2026'),
    yearTitle: T.yearTitle(1, 'Redis'),
    yearTitleMany: T.yearTitle(3, 'Redis'),
    yearAccept: T.yearAccept('2026', 1),
    yearResolved: T.yearResolved('2026', 1),
    yearLeftOut: T.yearLeftOut(2, 'Redis'),
    notSupportedHead: T.notSupportedHead(2),
    importBtn: T.importBtn(13),
    importBtn1: T.importBtn(1),
    fixesNeeded: T.fixesNeeded(2),
    fixesNeeded1: T.fixesNeeded(1),
    discardTitle: T.discardTitle(13),
    discardTitle1: T.discardTitle(1),
    impLine: T.impLine(4, 13),
    addFailedLabel: T.addFailed('iis_sandboxapi', 'label'),
    addFailedZone: T.addFailed('iis_sandboxapi', 'zone'),
    addFailedLocked: T.addFailed('iis_sandboxapi', 'locked'),
    addFailedOther: T.addFailed('iis_sandboxapi', 'failed'),
    resultHero: T.resultHero(13),
    computersLine: T.computersLine(2, 'iis_sandboxapi, sql-prod-2')
  };
  for (const [key, text] of Object.entries(samples)) entries.push({ id: 'popup.sample.' + key, text });
  return entries;
}
