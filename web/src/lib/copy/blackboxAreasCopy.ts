import type { LintEntry } from './copylint';
import { chip } from './chipWords';

/** Words for the headline and the small area cards (Recorder, Disk space, Gaps, Time zone, Files) of the Blackbox status screen (BBST-1). */
export const BBA_TEXT = {
  recorderTitle: 'Recorder',
  recorderOn: chip('recording'),
  recorderLate: chip('running late'),
  recorderStopped: chip('stopped'),
  recorderDisk: chip('stopped, drive full'),
  recorderNoFacts: chip('not read'),
  recorderNoteOn: (every: number): string => 'It reads every ' + every + ' seconds.',
  recorderNoteLate: 'It is running, but its last reading is late.',
  recorderNoteStopped: 'Recording is stopped. Nothing was deleted.',
  recorderNoteDisk: 'The drive is nearly full, so recording stopped. Free space on that drive first.',
  recorderNoteNone: 'Nothing was read from the recorder yet.',
  diskTitle: 'Disk space',
  diskOk: chip('all fine'),
  diskLow: chip('getting full'),
  diskFull: chip('too full'),
  diskNote: (free: number): string => free + '% free on the recording drive.',
  gapsTitle: 'Gaps',
  gapsNone: chip('none'),
  gapsSome: chip('old gaps'),
  gapsNoteNone: 'No stretch of missing readings.',
  gapsNote: (n: number): string => (n === 1 ? '1 stretch' : n + ' stretches') + ' with nothing written. A case never counts missing minutes as zero.',
  tzTitle: 'Time zone',
  tzOk: chip('all fine'),
  tzNote: (zone: string): string => 'Times here show in ' + zone + '. The files keep universal time (UTC).',
  filesTitle: 'Files',
  filesOk: chip('all fine'),
  filesUnread: chip('some unreadable'),
  filesNote: (files: number, days: number): string => (files === 1 ? '1 file' : files + ' files') + (days > 0 ? ', kept ' + (days === 1 ? '1 day' : days + ' days') : '') + '.',
  filesNoteUnread: (n: number): string => (n === 1 ? '1 file was' : n + ' files were') + ' not read to the end.',
  // The headline over the cards: it names what needs the person, in one line.
  headStopped: 'Recording is stopped',
  headLate: 'Recording is late',
  headOne: (name: string): string => '1 thing needs you: ' + name,
  headTwo: (a: string, b: string): string => '2 things need you: ' + a + ' and ' + b,
  headMany: (n: number): string => n + ' things need you',
  headAlso: (names: readonly string[]): string => 'Also needs you: ' + names.join(', ') + '.',
  headFine: 'Nothing needs you now'
};

/** One sample of every string, for the copy lint. */
export function blackboxAreasCopyEntries(): LintEntry[] {
  const T = BBA_TEXT;
  return Object.entries(T).map(([id, value]) => {
    const text = typeof value === 'string' ? value
      : id === 'recorderNoteOn' ? T.recorderNoteOn(10)
      : id === 'diskNote' ? T.diskNote(42)
      : id === 'gapsNote' ? T.gapsNote(2)
      : id === 'tzNote' ? T.tzNote('London')
      : id === 'filesNote' ? T.filesNote(12, 14)
      : id === 'filesNoteUnread' ? T.filesNoteUnread(2)
      : id === 'headOne' ? T.headOne('Redis')
      : id === 'headTwo' ? T.headTwo('Redis', 'MongoDB')
      : id === 'headMany' ? T.headMany(3)
      : T.headAlso(['Redis', 'MongoDB']);
    return { id: 'areas.' + id, text };
  });
}
