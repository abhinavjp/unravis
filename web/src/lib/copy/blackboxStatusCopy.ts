import type { LintEntry } from './copylint';
import { chip } from './chipWords';

/** Words for the summary line and the "What it records" cards on a Blackbox status screen. Plain words, only what Unravis has read. */
export const BBS_TEXT = {
  // The same verdict and scope line as What happened in the charts. Only to be shown when the recording state says it is running.
  verdictOk: 'The recorder is working normally. Nothing to do about the recorder.',
  verdictScope: 'This is about the recorder only. For the server itself, read the charts and the Windows events.',
  heldInRecording: (n: number): string => (n === 1 ? '1 reading was held back' : n + ' readings were held back') + ' in the recording. See What happened.',
  usedOf: (used: string, cap: string): string => used + ' used of ' + cap,
  usedOnly: (used: string): string => used + ' recorded',
  since: (when: string): string => 'Recording since ' + when,
  kept: (days: number): string => days === 1 ? 'Kept for 1 day' : 'Kept for ' + days + ' days',
  // The headline of the status pop-up while the recorder runs but a database it reads is failed or needs access (BBFLOW-18).
  headFix: (fix: number, total: number, names: readonly string[]): string => 'Recording. ' + fix + ' of ' + total + (total === 1 ? ' database needs' : ' databases ' + (fix === 1 ? 'needs' : 'need')) + ' a fix: ' + names.join(', ') + '.',
  sqlTitle: 'SQL Server',
  sqlOn: chip('collecting'),
  sqlGrant: chip('needs access'),
  sqlOff: chip('off'),
  sqlWaiting: chip('waiting'),
  sqlStopped: chip('stopped'),
  sqlTurnedOff: chip('turned itself off'),
  sqlRetrying: chip('retrying'),
  sqlNoteOn: 'The SQL reader had a good read.',
  sqlNoteGrant: "SQL Server refused the recorder's own Windows login. The SQL section below says what to do.",
  sqlNoteOff: 'The SQL service is not set up on this PC. Collect SQL data below turns it on.',
  sqlNoteStopped: 'The SQL service is set up and stopped. Collect SQL data below turns it on.',
  sqlNoteWaiting: 'The SQL service runs but has not had a good read yet.',
  sqlNoteGrantRemote: "SQL Server refused that recorder's Windows login. Allow it on that server.",
  sqlNoteOffRemote: 'This Blackbox reports SQL as off.',
  sqlNoteRunsOff: 'The SQL service runs but reports itself off. Collect SQL data below shows why.',
  sqlNoteTurnedOffRemote: 'The SQL reader turned itself off after repeated failures. Allow its Windows login on that server.',
  sqlNoteRetrying: (failures: number): string => 'Reads are failing' + (failures > 0 ? ' (' + failures + ' in a row)' : '') + '. It keeps trying.',
  sqlNoteTurnedOff: 'The SQL reader turned itself off after repeated failures. The SQL section below shows what is wrong.',
  sqlLastOk: (when: string): string => 'Last good read ' + when,
  // This PC, recorder state unknown (rc.90): what Unravis really knows, why, and what to press.
  noReport: chip('no report'),
  notSetUp: chip('not set up'),
  checkAgain: 'Check again',
  setUpButton: 'Set up',
  noReportNote: (name: string): string => `Unravis is set to record ${name}, but the recorder has sent nothing about it lately. Press Check again. If it stays like this, restart the recorder.`,
  noReportUnread: 'Unravis could not read this PC\u2019s recorder settings, so it cannot tell if this is set up. Press Check again.',
  notSetUpNote: 'Not set up on this PC. Set it up only if you use it.',
  redisTitle: 'Redis',
  redisSet: chip('set to record'),
  redisOff: chip('switched off'),
  redisSub: (port: number, set: string): string => 'Port ' + port + ', ' + set + ' set',
  redisLastOk: (when: string): string => 'Last good read ' + when,
  redisNote: 'It only sends read commands to Redis. Whether Redis answered is not shown here yet.',
  redisNoteOff: 'You switched Redis recording off in the settings.',
  mongoTitle: 'MongoDB',
  mongoSet: chip('set to record'),
  mongoSub: (port: number): string => 'Port ' + port,
  mongoLastOk: (when: string): string => 'Last good read ' + when,
  mongoNote: 'It only sends read commands to MongoDB. Whether MongoDB answered is not shown here yet.',
  sitesTitle: 'Sites and programs',
  sitesNone: chip('whole machine only'),
  sitesPicked: chip('watched closely'),
  sitesNoteNone: 'Nothing is picked for per-site detail. The whole server is recorded together.',
  sitesNotePicked: (pools: number, services: number): string => {
    const parts: string[] = [];
    if (pools) parts.push(pools === 1 ? '1 app pool' : pools + ' app pools');
    if (services) parts.push(services === 1 ? '1 service' : services + ' services');
    return parts.join(' and ') + ' get their own processor and memory figures.';
  }
};

/** One sample of every string, for the copy lint. */
export function blackboxStatusCopyEntries(): LintEntry[] {
  const entries: LintEntry[] = [];
  for (const [id, value] of Object.entries(BBS_TEXT)) {
    if (typeof value === 'string') { entries.push({ id: 'status.' + id, text: value }); continue; }
    const sample = id === 'sitesNotePicked' ? BBS_TEXT.sitesNotePicked(2, 1)
      : id === 'usedOf' ? BBS_TEXT.usedOf('412 MB', '5 GB')
      : id === 'usedOnly' ? BBS_TEXT.usedOnly('412 MB')
      : id === 'since' ? BBS_TEXT.since('26 Nov 18:55')
      : id === 'heldInRecording' ? BBS_TEXT.heldInRecording(3)
      : id === 'headFix' ? BBS_TEXT.headFix(2, 3, ['SQL Server', 'MongoDB'])
      : id === 'kept' ? BBS_TEXT.kept(14)
      : id === 'sqlLastOk' ? BBS_TEXT.sqlLastOk('18:55')
      : id === 'redisLastOk' ? BBS_TEXT.redisLastOk('18:55')
      : id === 'mongoLastOk' ? BBS_TEXT.mongoLastOk('18:55')
      : id === 'mongoSub' ? BBS_TEXT.mongoSub(27017)
      : id === 'noReportNote' ? BBS_TEXT.noReportNote('MongoDB')
      : id === 'sqlNoteRetrying' ? BBS_TEXT.sqlNoteRetrying(3)
      : BBS_TEXT.redisSub(6379, 'Standard');
    entries.push({ id: 'status.' + id, text: sample });
  }
  return entries;
}
