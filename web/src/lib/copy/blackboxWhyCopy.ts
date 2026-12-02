import type { LintEntry } from './copylint';
import { chip } from './chipWords';

/**
 * Words for three things that tell a first-time investigator why a Blackbox screen looks the way it does (BBFLOW-8, 12, 13):
 *   - the one "Why you see this" line of every Blackbox pop-up, and the rule table it links to;
 *   - "How to set it up" for a database on a Blackbox that runs on another server, with a "Copy the fix" button;
 *   - the "Change" entry of a database card, and the line that says MongoDB is set up after the Blackbox exists.
 * One file, so the status pop-up, the Connect pop-ups, the Change pop-up and the wizard cannot say different things.
 * The script texts themselves come from the recorder's own words (the Blackbox list answer, `helpScripts`), never from here.
 */
export type WhySurface = 'status' | 'connect' | 'change' | 'apply';
export type HelpDb = 'sql' | 'redis' | 'mongo';

export const BBY_TEXT = {
  whyLabel: 'Why you see this',
  // The pop-up of a Blackbox on this PC, and what that allows.
  whyPcStatus: 'This Blackbox runs on this PC, so Unravis can control it. You can start and stop it, change its settings and set up its databases from here.',
  whyRemoteStatus: 'This Blackbox runs on another server, so Unravis can only read what it wrote. There is no Start, Stop or settings here. An admin on that server sets up a database, and each card says how.',
  whyPcConnect: 'This Blackbox runs on this PC, so Unravis can save the sign-in for its recorder. A Blackbox on another server shows How to set it up instead.',
  whyRemoteConnect: 'This Blackbox runs on another server, so Unravis cannot save a sign-in for it. An admin on that server does that, and the card says how.',
  whyPcChange: 'This Blackbox runs on this PC, so you can change this here. On another server, only an admin there can change it.',
  whyRemoteChange: 'This Blackbox runs on another server, so Unravis cannot change it from here. An admin on that server changes it, and the card says how.',
  whyPcApply: 'This Blackbox runs on this PC, so you can apply settings here. A Blackbox on another server has none here.',
  whyRemoteApply: 'This Blackbox runs on another server. Unravis cannot apply settings to it.',
  ruleLink: 'See the rule table',
  ruleHide: 'Hide the rule table',
  ruleTitle: 'This PC or another server',
  ruleIntro: 'The pop-ups are the same screen. One question decides what they offer: does the recorder run on this PC? If yes, Unravis can control it. If no, Unravis can only read what it wrote.',
  ruleColThing: 'On the pop-up',
  ruleColPc: 'This PC',
  ruleColRemote: 'Another server',

  // "Not known from here": a database card for a Blackbox on another server when its own status page does not say.
  notKnown: chip('not known from here'),
  notKnownSql: 'This Blackbox did not report SQL Server on its status page, so Unravis cannot tell if it is set up.',
  notKnownRedis: 'A Blackbox on another server does not report Redis. Unravis cannot tell if it is set up.',
  notKnownMongo: 'A Blackbox on another server does not report MongoDB. Unravis cannot tell if it is set up.',
  // How to set it up: the plain steps an admin on that server does. The scripts are shown under the steps, as the recorder words them.
  howOpen: 'How to set it up',
  howHide: 'Hide how to set it up',
  howIntro: 'Unravis cannot set this up on another server. An admin on that server does these steps, then you press Check again here.',
  howStepsLabel: 'Steps for the admin',
  howScriptLabel: 'The text to run',
  howNoScript: 'The recorder prints this text on that server, so nothing is missing here.',
  copyFix: 'Copy the fix',
  copied: 'Copied. Send it to the admin of that server.',
  copyFailed: 'This browser did not allow copying. Select the text below and copy it yourself.',
  // The steps, one list per database. `unravis-blackbox` is the recorder program that sits next to the service on that server.
  howSql: [
    'On that server, open a command prompt as an administrator and run `unravis-blackbox install-sql`. It installs the SQL reader stopped and prints the grant.',
    'In SSMS, as a SQL Server admin, run the grant below. It lets the reader\'s own Windows login read SQL Server. It never changes your data.',
    'Back at the prompt, run `unravis-blackbox enable-sql`. Then run `unravis-blackbox sql-status`. It shows where things stand.',
    'Press Check again here. This card changes once the Blackbox reports SQL Server.'
  ],
  howRedis: [
    'If Redis has no password, there is nothing to set up. The Blackbox reads it as it is. Run `unravis-blackbox redis-status` on that server to see where it stands.',
    'If Redis needs a password, open redis-cli as an administrator and run the lines below. They make a read-only user. Replace PASTE_A_PASSWORD with a password of your own.',
    'As an administrator on that server, run `unravis-blackbox set-redis-password` and give it that password on standard input. It tests it and saves it sealed. It is never printed.',
    'Press Check again here.'
  ],
  howMongo: [
    'On that server, open mongosh as an administrator and run the lines below. They make a read-only role and user. mongosh asks for the new user\'s password.',
    'On that server, as an administrator, run `unravis-blackbox set-mongo-credentials --mongo-address host:port --credential-stdin`. Give it the user and password as JSON on standard input. It tests them and saves them sealed. They are never printed.',
    'Run `unravis-blackbox mongo-status` to see where it stands. Then press Check again here.'
  ],

  // Change: one entry per database card, opening the same step the wizard uses with today\'s values filled in.
  change: 'Change',
  changeTitleSql: 'Change SQL Server',
  changeTitleRedis: 'Change Redis',
  changeSub: (name: string): string => name + ' (this PC)',
  changeIntro: 'This is the same step you saw when the Blackbox was placed, with today\'s values filled in. Nothing changes until you press Save.',
  changeSave: 'Save the change',
  changeSaving: 'Saving. The recorder restarts to use it.',
  changeSaved: 'Saved. The recorder restarted and uses the new choice.',
  changeNoChange: 'Nothing is different from what the recorder runs now.',
  changeUnreadable: 'The recorder\'s settings could not be read, so nothing can be changed here yet. Check again, then try once more.',
  changeCancel: 'Close',
  changeCloseLabel: 'Close without saving',
  changeLeaveTitle: 'Close without saving?',
  changeLeaveBody: 'The change you made here is not saved.',
  changeKeepGoing: 'Keep editing',
  changeLeave: 'Close without saving',
  changeBusy: 'Wait until the saving is done.',
  changeLockedHead: 'Cannot be changed here',
  changeLockedPort: 'Port',
  changeLockedBind: 'Address',
  changeMongoTitle: 'MongoDB',
  changeMongoNote: 'MongoDB has no setup step in the wizard. Its sign-in and checks are in the Connect pop-up, which opens next.',
  // The wizard: MongoDB comes after the Blackbox exists (BBFLOW-12, owner default: later).
  mongoLater: 'MongoDB is set up after the Blackbox exists.',
  mongoLaterWhere: 'Open the Blackbox\'s status screen and use its MongoDB card.',
  mongoLaterOpen: 'Open the MongoDB card',
  mongoLaterOpenHint: 'Opens the status screen of the Blackbox you just placed.'
};

/** The rule table: what a pop-up offers for a Blackbox on this PC and for one on another server. Same rows as docs/ui/blackbox-flows.md, updated for BBFLOW-8. */
export const BBY_RULES: ReadonlyArray<readonly [string, string, string]> = [
  ['The "This PC" tag next to the name', 'Shown', 'Not shown'],
  ['Start, Stop, Snapshot, Update', 'Shown, only the ones that make sense now', 'Never'],
  ['Check again', 'Shown', 'Shown, the main button'],
  ['Apply settings', 'Shown when the recorder has readable settings', 'Never'],
  ['Type a new read key', 'Folder or address with no key saved', 'Address only'],
  ['SQL Server card', "From Windows services and the recorder's status. Change opens the SQL step.", "From the recorder's status only. How to set it up when it is not working."],
  ['Redis card', "From the recorder's own report. Change opens the Redis step.", 'Not known from here, with How to set it up'],
  ['MongoDB card', "From the recorder's own report. Change opens the Connect pop-up.", 'Not known from here, with How to set it up'],
  ['Collect SQL data', 'Shown when the recorder is installed', 'Never. The SQL Server card says how to set it up on that server.'],
  ['Use in this case', 'Shown when a case is open', 'Shown when a case is open'],
  ['Remove', 'Forget this place. Recordings stay.', 'Forget this place. Recordings stay.']
];

/** One sample of every string, for the copy lint. The code names in backticks are checked as written. */
export function blackboxWhyCopyEntries(): LintEntry[] {
  const entries: LintEntry[] = [];
  for (const [id, value] of Object.entries(BBY_TEXT)) {
    if (typeof value === 'string') { entries.push({ id: 'why.' + id, text: value }); continue; }
    if (Array.isArray(value)) { value.forEach((line, i) => entries.push({ id: 'why.' + id + '.' + i, text: line })); continue; }
    entries.push({ id: 'why.' + id, text: BBY_TEXT.changeSub('web-a') });
  }
  BBY_RULES.forEach((row, i) => entries.push({ id: 'why.rule.' + i, text: row.join('. ') }));
  return entries;
}
