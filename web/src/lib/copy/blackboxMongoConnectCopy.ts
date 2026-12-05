import { REDISX_TEXT } from './blackboxRedisConnectCopy';

/**
 * Every word of the "Connect MongoDB to the recorder" popup (this PC). Plain words, no causes named.
 * Shared words (buttons, step labels, leave box) come from the Redis popup; only what differs is written here.
 * Text between backticks is shown in code style by the popup; only `mongosh` may sit there.
 */
export const MONGOX_TEXT = {
  ...REDISX_TEXT,
  title: 'Connect MongoDB to the recorder',
  manageTitle: 'MongoDB and the recorder',
  note: 'MongoDB is a database program. The recorder is Unravis’s part that writes down readings from it.',
  introLocal: 'Use a read-only user. Unravis only reads. The user name and password you type here are sent to the recorder on this PC, sealed, and not shown again.',
  address: (port: number): string => 'Address: MongoDB on this PC, port ' + port,
  userLabel: 'User name',
  userHint: 'The read-only user the recorder signs in with. If you already have one, type its name.',
  userPlaceholder: 'unravis-bb',
  passwordLabel: 'Password',
  recordingChip: 'MongoDB: recording',
  readsEvery: 'The recorder reads MongoDB every 15 seconds. It only reads.',
  chartsRow: 'Blackbox charts: MongoDB row',
  hasPassword: 'A user name and password are saved for the recorder.',
  noPassword: 'MongoDB needs no sign-in here.',
  replace: 'Replace sign-in',
  remove: 'Remove saved sign-in',
  removeAsk: 'Remove the saved sign-in? Recording will stop until you add a new one.',
  replacingNote: 'Replacing the saved sign-in. Nothing changes until you press Test and list databases.',
  addressHasLogin: 'Type the user name and password in their own boxes, not in the address.',
  removeLabel: 'Remove the saved sign-in',
  removedNoCheck: 'The saved sign-in was removed. The test did not run. Press “Check again”.',
  removed: 'Removed. The recorder has no saved sign-in now. The user on the server is still there; the undo script removes it.',
  badInput: 'That user name or password cannot be used. Both are needed. Neither may have line breaks.',
  saveFailed: 'The sign-in could not be saved. Try again.',
  acceptFirst: 'Test again unlocks after you tick “I accept this”.',
  acceptSend: 'Tick “I accept this” before a sign-in is sent.',
  wide: 'This MongoDB user can do more than read. The recorder would only read, but the user could change data. Only continue if you accept that.',

  nextLocked: 'Next unlocks after a successful test. Press “Test and list databases” first.',
  scriptMissing: 'There is no script to offer for this server. Ask the owner of the MongoDB server to give this user read rights, then press “Test and list databases”.',

  // Step 2
  leadLocal: 'On the computer that runs MongoDB, open a command window. ',
  tool: 'Type `mongosh` (a command window program that comes with MongoDB) and press Enter. Then paste the script.',
  scriptNote: '(If MongoDB asks you to sign in, use a user who can add users.)',
  passwordPromptHint: 'The script asks you for the new password inside the window. Type it there. This screen never sees it.',
  newPasswordLabel: 'Choose a password for the new user',
  needPassword: 'Run the script first. Then test again.',
  stillRefused: 'The server did not accept the sign-in. Check that the script ran without an error and that you typed the same password.',

  // Test result
  databases: (n: number): string => '(' + n + (n === 1 ? ' database)' : ' databases)')
};
