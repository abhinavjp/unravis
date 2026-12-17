import type { LintEntry } from './copylint';
import { chip } from './chipWords';

/**
 * Words for "Which drives to watch" (FID-22): the Disk space card line, the per-drive list on the Disk detail, the picker, the path box and the
 * validation messages. Every sentence is the approved prototype's (web/prototype/blackbox-status-PROTOTYPE.html). The validation sentences
 * are also the server's own (docs/blackbox/FID-22-api.md section 6). The card never says "floor".
 */
const FULL = 'Use a full path such as \\\\fileserver\\backups or D:\\Archive. ';

export const DISKS = {
  // The tone words of one place.
  allFine: chip('all fine'),
  gettingFull: chip('getting full'),
  tooFull: chip('too full'),
  lowOnSpace: chip('low on space'),
  cantRead: chip("can't read"),
  couldNotRead: chip('could not read'),
  stillWaiting: chip('still waiting'),
  notRead: chip('not read'),
  notCheckedYet: 'Not checked yet',
  notSavedYet: 'Not saved yet',
  holdsRecordings: 'holds the recordings',
  removable: 'removable',
  network: 'network',
  optical: 'optical',
  // The Windows words for why a path did not answer.
  why: { notFound: 'not found', accessDenied: 'access denied', unavailable: 'unavailable', notReady: 'not ready', unreadable: 'no size reported' } as Record<string, string>,
  whyOther: 'not found',

  // The Disk space card line and the sentence on the detail.
  line: (count: number, letter: string, pct: number | undefined, stopped: boolean, low: string, unreadable: string, waiting: string): string =>
    count + ' drives and paths watched.' + (letter && pct !== undefined ? ' ' + letter + ': ' + pct + '% free.' : '') + (stopped ? ' Recording stopped.' : '') + (low ? ' ' + low : '')
    + (unreadable ? ' ' + unreadable : '') + (waiting ? ' ' + waiting : ''),
  lowText: (names: string, many: boolean): string => names + (many ? ' are' : ' is') + ' low on space.',
  unreadableText: (names: string): string => 'Could not read ' + names + '.',
  waitingLine: (n: number, pct: number | undefined, age: string): string => n + ' still waiting' + (pct === undefined ? '.' : ' (last read ' + pct + '% free, ' + age + ').'),
  stoppedSay: (floor: number | undefined, letter: string): string => 'Recording stopped: less than ' + (floor === undefined ? 'its limit' : floor + '%') + ' free on drive ' + letter + '.',
  gettingFullSay: (letter: string, pct: number, floor: number | undefined): string => letter + ': is getting full, ' + pct + '% free.' + (floor === undefined ? '' : ' Recording stops below ' + floor + '% free.'),
  cantReadSay: (name: string, why: string): string => name + " can't be read (Windows says: " + why + ').',
  slowSay: (names: string, many: boolean): string => names + (many ? ' are' : ' is') + ' slow to answer. Blackbox keeps waiting and shows the last reading.',
  onlyCanStop: (letter: string): string => ' Only ' + letter + ': can stop the recording.',
  notAffected: ' Recording is not affected.',

  // The note for the server admin (Another server).
  adminStopped: (floor: number | undefined, letter: string): string => 'Less than ' + (floor === undefined ? 'its limit' : floor + '%') + ' is free on drive ' + letter + ', so recording stopped. Please free space or move the recording folder.',
  adminGettingFull: (letter: string, pct: number): string => letter + ': is getting full (' + pct + '% free).',
  adminLow: (name: string, pct: number): string => name + ' is low on space (' + pct + '% free).',
  adminLowTail: ' Recording is not affected. Please free space.',
  adminCantRead: (name: string, why: string): string => name + ' (Windows says: ' + why + ')',
  adminCantReadTail: ' cannot be read from the recorder PC. Please check the share name, that the server is on, and that the recorder’s Windows login may read it. Recording is not affected.',
  noteTitle: (count: number): string => 'Drives and paths watched (' + count + '):',
  noteCantRead: (name: string, why: string): string => '  ' + name + " can't be read (Windows says: " + why + ')',
  noteWaiting: (name: string, pct: number | undefined, age: string): string => '  ' + name + ' still waiting for this share' + (pct === undefined ? '' : ', last read ' + pct + '% free, ' + age),
  noteFree: (name: string, pct: number, total: string, word: string, recording: boolean): string => '  ' + name + ' ' + pct + '% free of ' + total + ' (' + word + (recording ? ', recordings drive' : '') + ')',
  noteSkipped: (name: string): string => '  ' + name + ' is listed but never read',
  noteFloor: (letter: string, floor: number | undefined): string => 'Recording stops only if ' + letter + ': is below ' + (floor === undefined ? 'its limit' : floor + '%') + ' free.',

  // The per-drive list on the detail.
  listTitle: 'Drives and paths watched',
  changeWatched: 'Change what is watched',
  watchOther: 'Watch other drives too',
  onlyWatched: (letter: string): string => 'Only ' + letter + ': is watched.',
  windowsSays: (why: string): string => 'Windows says: ' + why + '. It is tried again every minute.',
  waitingNums: (pct: number | undefined, free: string, total: string, age: string): string => 'Still waiting for this share.' + (pct === undefined ? '' : ' Last read ' + pct + '% free (' + free + ' of ' + total + '), ' + age + '.'),
  pickerWaiting: (pct: number | undefined, age: string): string => 'Still waiting for this share.' + (pct === undefined ? '' : ' Last read ' + pct + '% free, ' + age + '.'),
  freeOf: (free: string, total: string, pct: number): string => free + ' free of ' + total + ' (' + pct + '%)',
  waitingAct: 'Nothing to do. Recording is not affected. This row updates by itself when the share answers.',
  cantReadAct: 'Recording is not affected. Check the path with whoever runs that server.',
  lowAct: (letter: string): string => 'Recording is not affected. Only ' + letter + ': can stop the recording.',
  onlyCanStopShort: (letter: string): string => 'Only ' + letter + ': can stop the recording.',
  stopsBelow: (floor: number): string => 'Recording stops below this line (' + floor + '% free).',
  skippedNums: 'Not read. The recorder never waits for a drive that can disappear.',
  openRecordings: 'Open the recordings folder',
  stopsAt: (floor: number, letter: string): string => floor + '% free on ' + letter + ':',
  hintMany: (used: string, cap: number): string => 'Recordings use ' + used + ', and may use up to ' + cap + ' GB.',

  // The folded picker.
  pickTitle: 'Which drives to watch',
  now: (short: string): string => 'Now: ' + short,
  note: (letter: string, floor: number | undefined): string => 'Only ' + letter + ': can stop the recording, when it is below ' + (floor === undefined ? 'its limit' : floor + '%') + ' free. The other drives are only watched and shown here.',
  noteNoLetter: 'The other drives are only watched and shown here.',
  chooseHeading: 'Choose what to watch',
  drivesGroup: 'Drives in this PC',
  sharesGroup: 'Network shares and folders',
  masterName: 'All drives',
  masterPlain: 'Every drive in this PC, including ones you add later.',
  countOf: (n: number, total: number): string => n + ' of ' + total,
  alwaysOn: 'Always on: this drive holds the recordings.',
  freeNow: (free: string, pct: number): string => free + ' free (' + pct + '%)',
  notOffered: 'Not offered: it can be unplugged. To watch it anyway, add its path below.',
  noneAdded: 'None added yet.',
  remove: 'Remove',
  removeLabel: (path: string): string => 'Remove ' + path,
  notCheckedLine: 'Not checked yet. Press Test this path, or Save, to read it.',
  keptLine: (why: string): string => 'Windows says: ' + why + '. It is kept and tried again every minute.',
  sameSpace: (letter: string): string => '. Same space as drive ' + letter + ':',
  ticked: (n: number, total: number): string => n + ' of ' + total + ' drives ticked.',
  tooOldUpdate: 'Update the recorder',
  tooOldUpdated: 'The recorder was updated. Reading it again.',
  loading: 'Reading which drives this PC has…',

  // The path box.
  addLabel: 'Add a path',
  placeholder: '\\\\fileserver\\backups',
  addHint: 'A network share, such as \\\\fileserver\\backups, or a folder, such as E:\\Archive.',
  testButton: 'Test this path',
  testHint: 'Checks that this path can be read. Nothing is saved.',
  testBold: 'Test this path.',
  addButton: 'Add to list',
  addBold: 'Add to list.',
  addHintText: 'Puts it in the list. It is not watched until you press Save.',
  added: 'Added to the list. It is not watched until you press Save.',
  removed: (path: string): string => 'Removed ' + path + '. Press Save to stop watching it.',
  testing: 'Testing…',
  reached: (free: string, total: string, pct: number, letter: string, low: boolean, recording: string): string =>
    'Reached. ' + free + ' free of ' + total + ' (' + pct + '%).' + (letter ? ' This is on drive ' + letter + ':.' : '') + (low ? ' Low on space. Only ' + recording + ': can stop the recording.' : ''),
  reachedNote: ' This PC can read it. The recorder reads it with its own Windows login, so that login needs to read it too.',
  testWaiting: 'Still waiting for this share. Nothing to do. Recording is not affected.',
  testCantRead: (path: string, why: string): string => "Can't read " + path + '. Windows says: ' + why + '. Check the name, that the server is on, and that this PC may read it. Recording is not affected.',

  // The footing.
  footLocal: (n: number, paths: boolean): string => 'Reading the free space of ' + n + (paths ? ' drives and paths' : n === 1 ? ' drive' : ' drives') + ' is a few small operating-system calls and writes nothing to disk.',
  footShare: ' A network share is read on its own, in the background, at low priority (its own thread), so it never holds up recording. A slow share is simply waited for, and its last good reading stays on screen.',

  // The Save and Discard bar and the leave prompt.
  save: 'Save',
  saving: 'Saving…',
  discard: 'Discard',
  discarded: 'Changes dropped.',
  saved: (short: string): string => 'Saved. Now: ' + short + '.',
  savedCantRead: " A path can't be read now. Recording is not affected.",
  savedNothing: 'Nothing changed.',
  notSaved: 'Not saved. Check the message under the box.',
  typedNotAdded: 'You typed a path but did not add it. Press Add to list, or clear the box.',
  failed: 'The choice was not saved. Try again.',
  tooOldFallback: 'This recorder is too old to choose which drives to watch. Update it first.',
  busy: 'Another change to this PC is running. Try again in a moment.',

  // The short words in the "Now:" chip and after a save.
  allDrives: (n: number): string => 'All drives (' + n + ')',
  onlyDrive: (letter: string): string => letter + ': only',
  nDrives: (n: number): string => n + ' drives',
  withPaths: (total: number, drives: string, paths: number): string => total + ' drives and paths watched (' + drives + ' + ' + (paths === 1 ? '1 path' : paths + ' paths') + ')',
  allOf: (n: number): string => 'all ' + n + ' drives',

  // Validation (the prototype's, and the server's).
  typeAPath: 'Type a path, such as \\\\fileserver\\backups.',
  script: 'That looks like a script, not a path.',
  control: 'A path cannot contain control characters.',
  tooLong: 'A path can have up to 260 characters.',
  slashes: 'Use backslashes (\\), not slashes (/). For example \\\\fileserver\\backups.',
  oneBackslash: FULL + 'Yours starts with one backslash. A server name starts with two.',
  relative: FULL + 'Yours is a relative path, so it does not say which drive or server it is on.',
  noDriveOrServer: FULL + 'Yours has no drive letter or server name.',
  needsBackslash: FULL + 'Yours needs a backslash right after the drive letter.',
  noServer: FULL + 'Yours has no server name after the two backslashes.',
  serverSpaces: FULL + 'A server name cannot have spaces.',
  noShare: FULL + 'Yours has a server name but no share name. Add one, such as \\\\fileserver\\backups.',
  forbidden: 'A path cannot contain any of these characters: * ? " < > | : Remove them and try again.',
  above: 'That path goes above its share. Check the .. parts.',
  pathTwice: 'That path is already in the list.',
  driveTwice: 'That drive is already in the list.',
  tickIt: ' Tick it above.',
  over16: 'You can watch up to 16 drives and paths.'
};

/** One sample of every string, for the copy lint. */
export function blackboxDisksCopyEntries(): LintEntry[] {
  const T = DISKS;
  const sample = (id: string, value: unknown): string => {
    if (typeof value === 'string') return value;
    if (typeof value === 'function') {
      const call: Record<string, () => string> = {
        line: () => T.line(3, 'D', 63, false, T.lowText('Drive E:', false), T.unreadableText('\\\\old\\share'), T.waitingLine(1, 43, '4 min ago')),
        lowText: () => T.lowText('Drive E: and Drive F:', true),
        unreadableText: () => T.unreadableText('E:'),
        waitingLine: () => T.waitingLine(1, 43, '4 min ago'),
        stoppedSay: () => T.stoppedSay(10, 'D'),
        gettingFullSay: () => T.gettingFullSay('D', 18, 10),
        cantReadSay: () => T.cantReadSay('\\\\old\\share', 'not found'),
        slowSay: () => T.slowSay('\\\\fileserver\\backups', false),
        onlyCanStop: () => T.onlyCanStop('D'),
        adminStopped: () => T.adminStopped(10, 'D'),
        adminGettingFull: () => T.adminGettingFull('D', 18),
        adminLow: () => T.adminLow('E:', 12),
        adminCantRead: () => T.adminCantRead('\\\\old\\share', 'not found'),
        noteTitle: () => T.noteTitle(3),
        noteCantRead: () => T.noteCantRead('\\\\old\\share', 'not found'),
        noteWaiting: () => T.noteWaiting('\\\\fileserver\\backups', 43, '4 min ago'),
        noteFree: () => T.noteFree('D:', 63, '550.5 GB', 'all fine', true),
        noteSkipped: () => T.noteSkipped('E:'),
        noteFloor: () => T.noteFloor('D', 10),
        onlyWatched: () => T.onlyWatched('D'),
        windowsSays: () => T.windowsSays('not found'),
        waitingNums: () => T.waitingNums(43, '1.6 TB', '3.6 TB', '4 min ago'),
        pickerWaiting: () => T.pickerWaiting(43, '4 min ago'),
        freeOf: () => T.freeOf('349.6 GB', '550.5 GB', 63),
        lowAct: () => T.lowAct('D'),
        onlyCanStopShort: () => T.onlyCanStopShort('D'),
        stopsBelow: () => T.stopsBelow(10),
        stopsAt: () => T.stopsAt(10, 'D'),
        hintMany: () => T.hintMany('1.2 GB', 20),
        now: () => T.now('D: only'),
        note: () => T.note('D', 10),
        countOf: () => T.countOf(2, 3),
        freeNow: () => T.freeNow('349.6 GB', 63),
        removeLabel: () => T.removeLabel('\\\\fileserver\\backups'),
        keptLine: () => T.keptLine('not found'),
        sameSpace: () => T.sameSpace('E'),
        ticked: () => T.ticked(2, 3),
        removed: () => T.removed('\\\\fileserver\\backups'),
        reached: () => T.reached('1.6 TB', '3.6 TB', 43, '', false, 'D'),
        testCantRead: () => T.testCantRead('\\\\old\\share', 'not found'),
        footLocal: () => T.footLocal(2, true),
        saved: () => T.saved('D: only'),
        allDrives: () => T.allDrives(3),
        onlyDrive: () => T.onlyDrive('D'),
        nDrives: () => T.nDrives(5),
        withPaths: () => T.withPaths(3, 'D: only', 2),
        allOf: () => T.allOf(3)
      };
      return call[id]?.() ?? '';
    }
    return '';
  };
  return Object.entries(T).filter(([, value]) => typeof value !== 'object').map(([id, value]) => ({ id: 'disks.' + id, text: sample(id, value) })).filter((entry) => entry.text !== '');
}
