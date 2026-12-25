import type { LintEntry } from './copylint';

/**
 * Words for "Check connection": the one Check box used in the Blackbox status pop-up, the side-panel chips, the wizard SQL and
 * Redis steps and the MongoDB and Redis Connect pop-ups. The pair is "Check connection" first and "Check again" after a result.
 * The sentence about what happened is the one the app sends (internal/dbcheck/result.go); only the Fix lines, the stickers and
 * the help live here. Plain words, no causes named.
 */
export type CheckKind = 'sql' | 'redis' | 'mongo';
export type CheckState = 'idle' | 'run' | 'ok' | 'fail' | 'notset';

export const CHK_KIND: Record<CheckKind, string> = { sql: 'SQL Server', redis: 'Redis', mongo: 'MongoDB' };
export const CHK_SHORT: Record<CheckKind, string> = { sql: 'SQL', redis: 'Redis', mongo: 'MongoDB' };

export const CHK_TEXT = {
  /** The one pair of button words. The three older words (Check it works, Check again, Works / Failed) are gone. */
  check: 'Check connection',
  again: 'Check again',
  stop: 'Stop waiting',
  heading: 'Connections',
  setupHeading: 'Check connection',
  intro: 'Check connection tests the sign-in to each database. It only reads and never changes the server. Nothing is checked on its own.',
  setupSql: 'Optional. This PC asks the recorder\'s own Windows login to sign in to SQL Server now. Read-only. Nothing is saved. Nothing is checked on its own.',
  setupSqlLogin: 'Optional. This PC tries the SQL sign-in now, before you finish. Read-only. Nothing is saved. Nothing is checked on its own.',
  setupRedis: 'Optional. This PC tries the address and password now. Read-only. Nothing is saved. Nothing is checked on its own.',
  setupMongo: 'Optional. This PC tries the saved connection now. Read-only. Nothing is saved. Nothing is checked on its own.',
  checkAll: 'Check all three',
  checkAllRunning: 'Checking all three',
  lastChecked: (when: string): string => 'Last checked ' + when,
  never: 'Not checked yet',
  running: (n: number): string => 'Checking. ' + n + ' of 8 seconds used. Stopping only stops the waiting.',
  stopped: 'You stopped waiting. A late answer is not shown here, so check again to see the result. Nothing was changed.',
  lock: 'Checking again with the same sign-in can lock the account. Fix the sign-in first.',
  lockWait: 'Check again opens in a few seconds. This gives you time to fix the sign-in first.',
  notSet: 'This database is not set up yet, so there is nothing to check.',
  setIt: 'Set it up',
  help: 'What was checked',
  words: 'Words used here',
  glossary: [
    ['Port', 'The numbered door a database listens on.'],
    ['Firewall', 'A guard that can block that door.'],
    ['VPN', 'A private link to the company network.'],
    ['Sign-in', 'The user name and password of a database.']
  ] as ReadonlyArray<readonly [string, string]>,
  redisPasswordLabel: 'Redis password',
  redisPasswordNote: 'Used for this one check, then forgotten.',
  redisPasswordGo: 'Check with this password',
  redisHost: 'Server',
  redisPort: 'Port',
  redisAsk: 'Redis server name and port are not saved for this Blackbox. Type them here. They are used for this one check only.',
  redisNeedHost: 'Type the server name first.',
  redisNeedPort: 'The port is a number from 1 to 65535.',
  pickLabel: 'Saved connection to check',
  pickNone: 'Choose a saved connection',
  pickNote: (name: string): string => 'Chosen because its server matches ' + name + '. Pick another one here if it is wrong.',
  pickAny: 'No saved connection matches this server. Pick one to check, or set one up first.',
  sqlThisPc: "The recorder's own Windows login",
  mongoThisPc: "The recorder's own saved MongoDB login",
  chipsLabel: 'Connections:',
  chipsLegend: 'Connection marks:',
  chipsOpen: (name: string): string => 'Open connections of ' + name,
  /** Used when the check answer never arrived (the app was closed or the page lost it). Not a database answer. */
  noAnswer: 'The check could not be asked just now. Nothing was changed. Try again.',
  doneNote: 'A short fix text was copied. Send it to the server admin to run once.',
  copyFailed: 'The fix text could not be copied. Select it in the Blackbox pop-up and copy it yourself.',
  summaryNone: 'None of the three is set up yet.',
  checkAllEmpty: 'Nothing to check yet. Use "Set it up" under a database below, or type the Redis server name, then check again.',
  summaryRunning: (n: number): string => n + ' still checking.',
  /** All three set up and all passed: the prototype's own words (BL-AUD-078). */
  summaryAllThree: 'All three work. Nothing to fix.',
  summaryAll: (n: number): string => 'All ' + n + ' set up ' + (n === 1 ? 'database passed' : 'databases passed') + '. Nothing to fix.',
  summaryNonePassed: 'None passed. Fix them below.',
  summaryMixed: (ok: number, set: number, left: number): string => ok + ' of ' + set + ' passed.' + (left ? ' ' + left + ' not checked yet.' : ' Fix the others below.'),
  checkedDone: (seconds: string): string => 'Took ' + seconds + ' seconds.'
};

/** The sticker word for each state. The same four words in the status pop-up, the chips and the setup boxes. */
// The badge words of the approved check prototype (web/prototype/blackbox-check.html), chosen by the owner on 19 Dec 2026 (BL-1217).
export const CHK_STATE_WORD: Record<CheckState, string> = { idle: 'Not checked yet', run: 'Checking', ok: 'Works', fail: 'Failed', notset: 'Not set up' };
/** A failed check's badge says why when the prototype has a word for the reason; any other reason says Failed. */
export const CHK_FAIL_WORD: Record<string, string> = { login_refused: 'Login refused', cannot_reach: 'Cannot reach' };
export function chkStateWord(state: CheckState, reason?: string): string {
  return state === 'fail' && reason && CHK_FAIL_WORD[reason] ? CHK_FAIL_WORD[reason] : CHK_STATE_WORD[state];
}
/** A sign that is not the colour alone: a check, a cross, an open circle, a dash. */
export const CHK_GLYPH: Record<CheckState, string> = { idle: '○', run: '…', ok: '✓', fail: '✕', notset: '–' };
export const CHK_TONE: Record<CheckState, 'good' | 'bad' | 'idle'> = { idle: 'idle', run: 'idle', ok: 'good', fail: 'bad', notset: 'idle' };

/** The short head word for a failed check, by the app's reason code. Reasons without a word here say "Failed". */
export const CHK_LABEL: Record<string, string> = {
  login_refused: 'Wrong password', cannot_reach: 'Port closed', host_not_found: 'Server not found', timeout: 'Timed out',
  permission_missing: 'Access not granted', wrong_database: 'Wrong database', tls: 'Secure connection failed', certificate: 'Certificate not trusted',
  too_many_rights: 'Too many rights', windows_auth: 'Windows sign-in failed', driver_too_old: 'Version not supported', not_redis: 'Not Redis',
  blocked_address: 'Address not allowed', too_many: 'Too many checks', keeper_unavailable: 'Key keeper not running', busy: 'Already checking', unavailable: 'Could not read saved connections'
};

/** The one Fix line for a reason. Empty: the sentence already says it, or the sticker says Works. */
export function chkFix(reason: string, kind: CheckKind, inSetup: boolean): string {
  // A row has the fix button under the answer; a setup step has the boxes above it.
  const how = inSetup ? 'in the boxes above' : 'with the button below';
  switch (reason) {
    case 'login_refused': return inSetup ? 'Type the password above, then check.' : kind === 'redis' ? 'Type the Redis password again, then check.' : 'Enter the saved password again, then check.';
    case 'cannot_reach': return 'Ask the server admin which port is open, then change it ' + how + '.';
    case 'host_not_found': return 'Correct the server name ' + how + '.';
    case 'timeout': return 'Wait a minute, then check again.';
    case 'permission_missing': return 'Send the fix to the server admin. Check again after they have run it.';
    case 'wrong_database': return 'Correct the database name ' + how + ', or ask the server admin to allow this login to open it.';
    case 'tls': return 'Change the Encrypt setting ' + how + ' to the one the server expects, then check.';
    case 'certificate': return 'Ask the server admin for a trusted certificate, or review the certificate setting.';
    case 'too_many_rights': return 'Use a login that can only read, then check.';
    case 'windows_auth': return 'Ask the server admin to allow this PC, or use a SQL login instead.';
    case 'driver_too_old': return 'Ask the server admin which version this server runs.';
    case 'not_redis': return 'Check the port ' + how + '. Redis may also need a secure (TLS) connection.';
    case 'blocked_address': return 'Correct the server name ' + how + '.';
    case 'too_many': return 'Wait a minute, then check again.';
    case 'keeper_unavailable': return 'Restart Unravis, then check again.';
    case 'busy': return 'Wait for the other check to finish, then check again.';
    case 'unavailable': return 'Type the details again ' + how + '. A saved entry may be damaged.';
    case 'not_set_up': return inSetup ? 'Fill in the server and port above, then check.' : 'Add the connection details first.';
    case 'failed': return 'Check the server name, the port and the sign-in. You can change them ' + how + ', then check again.';
  }
  return '';
}

/** "What was checked", by reason. The OK lines depend on the kind. */
export const CHK_DONE: Record<CheckKind, string[]> = {
  sql: ['Connected to the server on the port above.', 'Asked for the server version only.', 'Checked that this login can read server health data. It changed nothing.'],
  redis: ['Connected to the server on the port above.', 'Sent PING and asked for the version line.', 'No key or value was read.'],
  mongo: ['Connected to the server on the port above.', 'Asked the server to say hello.', 'No data was read.']
};
export const CHK_DONE_SQL_THIS_PC: string[] = ["Asked the recorder for the result of its own Windows login.", 'Checked that this login can read server health data. It changed nothing.'];
export const CHK_DONE_BY_REASON: Record<string, string[]> = {
  not_set_up: ['No connection details are saved for this source.', 'Nothing was tried.'],
  login_refused: ['Connected to the server on the port above.', 'Tried the sign-in. The server refused it.', 'Nothing was read.'],
  cannot_reach: ['Tried to open a connection to the address and port above.', 'Nothing answered, so nothing else was tried.'],
  host_not_found: ['Looked up the server name.', 'No server was found, so nothing else was tried.'],
  timeout: ['Tried to connect and waited 8 seconds.', 'No answer came in time, so the check stopped. Nothing was changed.'],
  permission_missing: ['Connected to the server and signed in.', 'Checked that this login can read what the Blackbox needs.', 'A right is missing. Nothing was changed.'],
  wrong_database: ['Connected to the server and signed in.', 'Tried to open the database. It was refused or not found.', 'Nothing was read.'],
  tls: ['Reached the server.', 'Tried to set up the secure connection. It did not work.', 'Nothing was read.'],
  certificate: ['Reached the server.', 'Looked at its security certificate. This computer does not trust it.', 'Nothing was read.']
};

/**
 * "What was checked" for a row in the Not set up state. The saved-connection words are true only for a source that is set up by
 * picking a saved connection; a This PC row is set up by the recorder, and an answer from the app says its own reason.
 */
export const CHK_NOT_SET_THIS_PC: Record<CheckKind, string> = {
  sql: "The recorder's SQL service is not set up on this PC.",
  redis: 'The recorder on this PC reports no Redis server.',
  mongo: 'No connection details are saved for this source.'
};
export const CHK_NOT_SET_NOTHING = 'Nothing was tried.';
export const CHK_NOT_SET_NO_CONNECTION = 'No connection was tried.';
export function chkNotSetDone(kind: CheckKind, o: { thisPcRow?: boolean; sqlThisPc?: boolean; answer?: string }): string[] {
  const answer = (o.answer ?? '').trim();
  if (answer) return [answer, CHK_NOT_SET_NO_CONNECTION];
  if ((o.sqlThisPc || o.thisPcRow) && kind !== 'mongo') return [CHK_NOT_SET_THIS_PC[kind], CHK_NOT_SET_NOTHING];
  return CHK_DONE_BY_REASON.not_set_up;
}

/** The line under the help list: the app's short name for the result, how long it took, and the version when it was read. */
export function chkHelpFoot(reason: string, seconds: string, version?: string): string {
  return 'Short name for this result: ' + reason + '. Took ' + seconds + ' seconds.' + (version ? ' Version ' + version + '.' : '');
}

/** What a next-step button does, in words, shown after it is pressed. The buttons that change a database's details are the fix button of the row; they open the real form and need no note. */
export const CHK_DEST: Record<string, (kind: CheckKind, server: string) => string> = {
  'open-wizard-login': () => 'The password box below is open. Type the password there.',
  'copy-fix-script': () => 'A short fix text is copied to your clipboard, written for the server admin to run once',
  'ask-server-admin': () => 'Tell the server admin which version this check found'
};

/** The wording of the state of one source for a screen reader, and for the chip's hover text. */
export function chkChipLabel(kind: CheckKind, state: CheckState, when: string, box: string): string {
  return CHK_KIND[kind] + ': ' + CHK_STATE_WORD[state].toLowerCase() + (when ? ', last checked ' + when : '') + '. ' + CHK_TEXT.chipsOpen(box);
}

/** The words that the copy lint checks for this file (see web/tests/blackbox.check.test.cjs). */
export const CHK_LINT: LintEntry[] = [
  { id: 'check.intro', text: CHK_TEXT.intro },
  { id: 'check.lock', text: CHK_TEXT.lock },
  { id: 'check.stopped', text: CHK_TEXT.stopped },
  { id: 'check.notset', text: CHK_TEXT.notSet },
  ...Object.entries(CHK_DONE_BY_REASON).flatMap(([k, v]) => v.map((t, i) => ({ id: 'check.done.' + k + '.' + i, text: t }))),
  ...Object.entries(CHK_NOT_SET_THIS_PC).map(([k, t]) => ({ id: 'check.notset.thispc.' + k, text: t })),
  { id: 'check.notset.nothing', text: CHK_NOT_SET_NOTHING },
  { id: 'check.notset.noconnection', text: CHK_NOT_SET_NO_CONNECTION }
];

/** The short text copied for the server admin when the sign-in misses a right and the app has no script of its own for it. */
export function chkAdminNote(kind: CheckKind, where: string): string {
  return 'Hello. Unravis tried to read health data from ' + CHK_KIND[kind] + (where ? ' (' + where + ')' : '') + ' and the sign-in is missing a right to read it. ' +
    'Please give the read-only sign-in the rights it needs to read. Unravis only reads. It never changes data on the server.';
}
