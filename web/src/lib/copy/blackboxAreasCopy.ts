import type { LintEntry } from './copylint';
import { chip } from './chipWords';

/** Words for the headline and the small area cards (Recorder, Disk space, Gaps, Time zone, Files) of the Blackbox status screen (BBST-1). */
export const BBA_TEXT = {
  recorderTitle: 'Recorder',
  recorderOn: chip('recording'),
  recorderLate: chip('running late'),
  recorderStopped: chip('stopped'),
  recorderNoFacts: chip('not read'),
  recorderNoteOn: (every: number, last: string): string => `Every ${every} s. ${last ? `Last read ${last}.` : ''}`.trim(),
  recorderNoteLate: 'It is running, but its last reading is late.',
  recorderNoteStopped: 'Recording is stopped. Nothing was deleted.',
  recorderNoteDisk: (letter?: string): string => `Stopped. The drive is nearly full. Free space on ${letter ? 'drive ' + letter : 'that drive'} first.`,
  recorderNoteNone: 'Nothing was read from the recorder yet.',
  diskTitle: 'Disk space',
  diskOk: chip('all fine'),
  diskLow: chip('getting full'),
  diskFull: chip('too full'),
  diskNote: (free: number, floor?: number): string => `${free}% free.${floor == null ? '' : ` Recording stops below ${floor}% free.`}`,
  diskNoteStopped: (free: number): string => `${free}% free. Recording stopped.`,
  gapsTitle: 'Gaps',
  gapsNone: chip('none'),
  gapsSome: chip('old gaps'),
  gapsNoteNone: 'No stretch of missing readings.',
  gapsNote: (n: number, longest: string): string => `${n} ${n === 1 ? 'gap' : 'gaps'}${longest ? `, longest ${longest}` : ''}.`,
  tzTitle: 'Time zone',
  tzOk: chip('all fine'),
  tzNote: (zone: string): string => zone,
  filesTitle: 'Files',
  filesOk: chip('all fine'),
  filesUnread: chip('some unreadable'),
  filesNote: (files: number, days: number): string => (files === 1 ? '1 file' : files + ' files') + (days > 0 ? ', kept ' + (days === 1 ? '1 day' : days + ' days') : '') + '.',
  filesNoteUnread: (n: number): string => (n === 1 ? '1 file was' : n + ' files were') + ' not read to the end.',
  // The headline over the cards: it names what needs the person, in one line.
  headStopped: 'Recording is stopped',
  headDisk: 'Recording has stopped',
  headLate: 'Recording is late',
  headOne: (name: string): string => '1 thing needs you: ' + name,
  headTwo: (a: string, b: string): string => '2 things need you: ' + a + ' and ' + b,
  headMany: (n: number): string => n + ' things need you',
  headAlso: (names: readonly string[]): string => 'Also needs you: ' + names.join(', ') + '.',
  headFine: 'Nothing needs you now',
  lastRead: (when: string): string => `Last reading ${when}.`,
  storage: (used: string, cap: string): string => `${used} of ${cap} used.`,
  rowStopped: 'Recorder stopped',
  rowFine: 'Nothing needs you',
  rowOne: (name: string): string => `${name} needs you`,
  rowTwo: (a: string, b: string): string => `${a} and ${b} need you`,
  rowMany: (name: string, more: number): string => `${name} and ${more} more need you`,
  rowThisPc: 'this PC',
  rowAnother: 'another server',
  thisPc: 'This PC',
  another: 'Another server',
  viewOnly: 'View only',
  viewOnlyHint: 'Unravis only reads this Blackbox. Make changes on that server.',
  areas: 'Areas',
  more: 'More about this recorder',
  copyAdmin: 'Copy a note for the server admin',
  adminTitle: 'Note for the server admin',
  /** The note panel of "Copy a Redis security note" (Redis on another server). */
  redisNoteTitle: 'Note for whoever runs Redis',
  closeNote: 'Close note',
  copied: 'Copied.',
  charts: 'Open charts',
  chartsLabel: (name: string): string => 'Open charts: ' + name,
  chartsWait: (seconds?: number): string => seconds && seconds > 0 ? 'Charts appear after the first reading, within about ' + seconds + ' s.' : 'Charts appear after the first reading.',
  chartsPaused: 'Recording is paused, so there are no new readings. Press Start recording to see charts.',
  chartsStopped: 'Recording is stopped, so there are no new readings. Start recording to see charts.',
  chartsNotSetUp: 'Charts appear after recording is set up and takes its first reading.',
  copyFailed: 'Could not copy.',
  sendNote: 'Send the note below to the server admin.',
  sendRedisNote: 'Send the note below to whoever runs Redis.',
  /** The same note copied from the step-by-step guide: the prototype words it shorter there. */
  sendGuideNote: 'Send the note below to the admin.',
  selectNote: 'Select the note below and copy it by hand.',
  snapshot: 'Take a snapshot',
  start: 'Start recording',
  stop: 'Stop recorder',
  stopQuestion: 'Stop recording on this PC? Nothing is deleted.',
  stopYes: 'Yes, stop',
  unavailable: 'Nothing was read yet.',
  // Off by choice or never set up is not a problem (DEV-12): grey, one plain reason, nothing counted.
  off: chip('off'),
  sqlOffThisPc: 'Optional. You have not turned this on.',
  sqlOffOther: 'Optional. Not turned on at this server.',
  sqlOffSayThisPc: 'SQL Server is on this PC. Recording it is optional and you have not turned it on. Nothing is broken.',
  sqlOffSayOther: 'This Blackbox is not recording SQL Server. Recording it is optional. Nothing is broken.',
  stateNotSetUp: 'Not set up',
  headOptional: (names: readonly string[]): string => 'Not in use (optional): ' + names.join(', ') + '.',
  copyRequest: 'Copy a request for the server admin',
  sqlNeedsAccess: 'The login cannot read the health numbers.',
  notSetUp: 'Not set up',
  notFoundHere: (local: boolean): string => local ? 'Not found on this PC. Set it up only if you use it.' : 'Not found on this server.',
  refused: 'Refused',
  noAccess: 'No access',
  noAnswer: 'No answer',
  nothingAnswered: (where: string): string => `Nothing answered at ${where}.`,
  redisRefused: 'Redis refused the saved password.',
  mongoRefused: 'MongoDB refused the saved login.',
  readBasic: 'Reads the basic health numbers.',
  // BL-1040: the MongoDB card mark and detail paragraph, copied from the approved prototype. The Encryption words are the form's (blackboxConnectionCopy).
  mongoRemoteMark: 'Another server (accepted)',
  mongoRemote: (address: string, encryption: string, date: string): string => `This PC reads ${address} over the network.${encryption ? ' ' + encryption + '.' : ''} Processor and disk figures are still this PC\u2019s.${date ? ' Accepted on ' + date + '.' : ''}`
};

/** One sample of every string, for the copy lint. */
export function blackboxAreasCopyEntries(): LintEntry[] {
  const T = BBA_TEXT;
  return Object.entries(T).map(([id, value]) => {
    const text = typeof value === 'string' ? value
      : id === 'chartsLabel' ? T.chartsLabel('web')
      : id === 'chartsWait' ? T.chartsWait(15)
      : id === 'recorderNoteOn' ? T.recorderNoteOn(10, '3 Dec, 16:14')
      : id === 'nothingAnswered' ? T.nothingAnswered('localhost:27017')
      : id === 'recorderNoteDisk' ? T.recorderNoteDisk('D')
      : id === 'diskNote' ? T.diskNote(42, 10)
      : id === 'diskNoteStopped' ? T.diskNoteStopped(8)
      : id === 'gapsNote' ? T.gapsNote(2, '3 min')
      : id === 'tzNote' ? T.tzNote('London')
      : id === 'filesNote' ? T.filesNote(12, 14)
      : id === 'filesNoteUnread' ? T.filesNoteUnread(2)
      : id === 'headOne' ? T.headOne('Redis')
      : id === 'headTwo' ? T.headTwo('Redis', 'MongoDB')
      : id === 'headMany' ? T.headMany(3)
      : id === 'lastRead' ? T.lastRead('3 Dec, 16:14')
      : id === 'storage' ? T.storage('100 MB', '2 GB')
      : id === 'rowOne' ? T.rowOne('SQL')
      : id === 'rowTwo' ? T.rowTwo('SQL', 'Redis')
      : id === 'rowMany' ? T.rowMany('SQL', 2)
      : id === 'mongoRemote' ? T.mongoRemote('uk-01-mongo.example.test:27017', 'Encryption off', '3 Dec')
      : id === 'notFoundHere' ? T.notFoundHere(true)
      : id === 'headOptional' ? T.headOptional(['SQL Server', 'Redis'])
      : T.headAlso(['Redis', 'MongoDB']);
    return { id: 'areas.' + id, text };
  });
}
