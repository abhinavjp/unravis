import type { LintEntry } from './copylint';

/** Words for "Change the whole connection" (BBCK-11), the next step after a save (BBCK-10) and the saved-connection list (BBST-8). */
export const BBW_TEXT = {
  button: 'Change the whole connection',
  buttonAria: (name: string): string => 'Change the whole connection for ' + name,
  title: (name: string): string => 'Change the whole connection: ' + name,
  intro: 'Fill in every part of the connection. Unravis checks it first and saves it only when it works.',
  wrongAddress: 'This could also be the wrong address or port. Change the whole connection to fix it.',
  wrongPort: 'This could also be the wrong server name or port.',
  savedLabel: 'Use a saved connection',
  savedNew: 'Type a new connection',
  savedNone: (what: string): string => 'No saved ' + what + ' connections yet.',
  savedFilled: (name: string): string => 'Replaced what you typed with ' + name + '.',
  savedPassword: ' (password saved)',
  savedRedisPassword: 'The saved password is never shown or sent to this page. Type it again to check the connection.',
  sqlServer: 'Server name',
  sqlServerHint: 'For example 192.168.4.2,1655 (the port after a comma), or db1 if it uses the usual port.',
  sqlAuth: 'Authentication',
  sqlWindows: 'Windows Authentication',
  sqlLogin: 'SQL Server login',
  sqlWindowsHint: 'The recorder signs in with its own Windows login. There is no password to keep.',
  sqlUser: 'User name',
  sqlPassword: 'Password',
  sqlRemember: 'Remember password',
  sqlRememberHint: 'Off: the password is not kept at all. On: it is kept on this computer, sealed to your Windows account, and never shown again.',
  sqlDatabase: 'Database (optional)',
  sqlDatabaseHint: 'The login’s default database',
  sqlEncrypt: 'Encrypt',
  sqlTrust: 'Trust server certificate',
  connectionName: 'Connection name (optional)',
  connectionNameHint: 'A short name to find it by. Without one the server name is used.',
  redisServer: 'Server',
  redisPort: 'Port',
  redisPortHint: 'Redis usually listens on port 6379.',
  redisUser: 'User name (optional)',
  redisUserHint: 'Leave it empty to use the default user. Needs Redis 6 or newer.',
  redisPassword: 'Password (optional)',
  redisPasswordHint: 'Leave it empty if Redis has no password. Ask whoever runs Redis if you are not sure.',
  mongoAddress: 'Connection address',
  mongoAddressHint: 'For example: mongodb://host:27017. If you type the user name and password below, leave them out of the address.',
  mongoUser: 'User name (optional)',
  mongoPassword: 'Password (optional)',
  mongoAuthDb: 'Login database (optional)',
  mongoSavedLoginWarning: 'If this check fails, the MongoDB login saved now is removed.',
  refusedPasswordHint: (name: string): string => name + ' refused the saved login. Type the new password.',
  save: 'Save and check',
  checking: 'Checking...',
  saveAnyway: 'Save anyway',
  back: 'Back',
  closeLabel: 'Close',
  leaveTitle: 'Leave?',
  leaveBody: 'Nothing is lost. The password is not kept on this screen.',
  keepGoing: 'Keep going',
  leave: 'Leave',
  busyNote: 'One moment. The check is still running.',
  showPassword: 'Show',
  hidePassword: 'Hide',
  // Shape checks, before anything is sent.
  typeServer: 'Type the server name first.',
  serverIsScript: 'That looks like a script, not a server name.',
  serverIsLink: 'Use the server name, not a link.',
  serverBad: 'That does not look like a server name. Use a name like sql01 or sql01\\SQLEXPRESS.',
  typeUser: 'Type the user name, or choose Windows Authentication.',
  typePassword: 'Type the password first, or choose Windows Authentication.',
  typeAddress: 'Type the connection address first.',
  addressIsScript: 'That looks like a script, not an address.',
  addressBad: 'The address looks like mongodb://host:27017.',
  portBad: 'The port is a number from 1 to 65535.',
  userNoPassword: 'You gave a user name but no password. Add the password or clear the user name.',
  stillRefused: (name: string): string => name + ' still refuses the saved password. Type the new password.',
  tooLong: 'A value is longer than 120 characters.',
  // HOTFIX-TRUST (BL-1208): what a failed certificate check says, by what was really sent. Never asks for a tick that is already there, and never offers
  // a tick for a server on another computer (BBC-06: skipping the certificate check is for SQL Server on this PC only).
  certRemote: 'This PC does not trust the server\u2019s certificate. The Trust server certificate setting works only for SQL Server on this PC. For this server, install its certificate on this PC, then try again.',
  certTick: 'The server\u2019s certificate is not trusted by this PC. Tick "Trust server certificate" under More settings, then try again.',
  certStillOn: 'The secure connection still failed with "Trust server certificate" on. Check that SQL Server is running on this PC under that name and port, then try again.',
  certStrict: 'Strict always checks the certificate, so Trust server certificate cannot skip it. Pick Mandatory under Encrypt, or install the server\u2019s certificate on this PC. Then try again.',
  /** MongoDB and Redis: the server\u2019s fixed sentence asks for a CA file or an Encryption choice. When the form already has it, say what is true instead. */
  tlsUntrustedCa: 'The certificate was still not accepted with the CA file you chose. Check that the file is the one that issued this server\u2019s certificate (ca.pem) and that the server name matches the certificate.',
  tlsNeededChosen: 'This server needs an encrypted connection, and the Encryption choice made here did not work for it. Check the choice, the port and the CA file.',
  tlsRefusedOff: 'The server answered but refused an encrypted connection. Check the port.',
  tried: (at: string, user: string, password: string): string => 'Tried ' + at + ' with ' + user + ' and ' + password + '.',
  triedUser: (u: string): string => 'user ' + u,
  triedNoUser: 'no user name',
  triedTyped: 'the password you typed',
  triedNone: 'no password',
  // The answers.
  reached: (name: string): string => 'Could not reach ' + name + '. It may be switched off, or the address is wrong.',
  reachedRedis: (at: string): string => 'Could not reach Redis at ' + at + '. It may be switched off, or it uses a different port.',
  notSaved: 'Not saved.',
  mongoStillSaved: 'The login could not be taken back out, so it is still saved. Check it again, or clear the user name and save.',
  redisPortOnly: 'The port was saved, but the password could not be saved. Try again.',
  passed: 'Passed.',
  unreachableOffer: 'Nothing was saved yet. Save anyway keeps these details without a test, and recording does not start until a check passes.',
  checkFailed: 'The check could not be run. Nothing was saved. Try again.',
  saveFailed: 'The details could not be saved. Nothing was changed.',
  // The banner of the next step.
  bannerFixed: 'Fixed.',
  bannerSaved: 'Saved.',
  bannerStillNoAccess: 'Saved, but still no access.',
  nextChoose: 'Next: check What to record, below.',
  nextFirst: 'The Recommended set is ticked. Press Done to keep it, or change it below.',
  nextChange: 'This is what is recorded now. Press Done to keep it, or change it below.',
  nextAccess: 'Next: give the login access. Recording stays off until the login can read the numbers. Use the guided steps on the card.',
  nextUntested: 'Next: press Check connection. Recording starts only after a check passes.',
  selectionTitle: 'What is recorded',
  selectionFirst: 'Recommended',
  selectionSaved: 'Saved choice',
  selectionChange: 'Change',
  selectionDone: 'Done',
  // Another server: view only.
  viewOnly: 'This Blackbox runs on another server. Unravis can only show it here. Ask whoever runs that server to make the change.',
  copyNote: 'Copy a note for the server admin',
  copiedNote: 'Copied. Paste it into a message to the person who runs that server.',
  copyNoteFailed: 'Could not copy. Select the note text and copy it yourself.',
  noteGreeting: 'Hello,',
  noteIntro: (server: string): string => 'Unravis Blackbox on the server "' + server + '" needs help with:',
  noteLine: (area: string, say: string): string => '- ' + area + ': ' + say,
  noteThanks: 'Thank you.',
  // How the admin finds the cause on that server: the recorder's own read-only check (owner, 25 Dec 2026, cmsg_01DwkXosespyiK2P96Piv7XHJiFEh9xUoYPyXztNwcjZCi: "Add the check command").
  noteCheckLead: (server: string): string => 'To find out what is wrong, open PowerShell as administrator on ' + server + ' and run:',
  noteCheckCommand: '    unravis-blackbox doctor',
  noteCheckSend: 'It only reads and changes nothing. Please send me what it prints.',
  // "Copy a Redis security note" (Redis on another server): prototype `redisNote`.
  redisNoteIntro: (server: string, host: string, port: string): string => 'Unravis Blackbox on the server "' + server + '" wants to read Redis on ' + host + ', port ' + port + '. It only reads.',
  /** Said in place of the server name when the typed Server box did not hold a plain host name (BL-1205). */
  redisNoteNoHost: 'your Redis server',
  redisNoteAsk: (server: string): string => 'Please allow that connection from "' + server + '" only, turn on TLS, and give it a read-only user (safe to run twice):',
  // The request for something that is off by choice (DEV-12): nothing is broken, the admin decides.
  requestIntro: (server: string, area: string): string => 'Unravis Blackbox on the server "' + server + '" is not recording ' + area + '. It is turned off. Nothing is broken.',
  requestAsk: 'If you want it recorded, please turn it on. If you do not use it, ignore this note.'
};

/** One sample of every string, for the copy lint. */
export function blackboxWholeCopyEntries(): LintEntry[] {
  const T = BBW_TEXT;
  return Object.entries(T).map(([id, value]) => {
    let text: string;
    if (typeof value === 'string') text = value;
    else {
      const fn = value as (...a: never[]) => string;
      text = id === 'tried' ? T.tried('127.0.0.1:6379', 'no user name', 'no password')
        : id === 'noteLine' ? T.noteLine('Redis', 'The saved password is refused.')
        : id === 'redisNoteIntro' ? T.redisNoteIntro('web', 'redis.example.test', '6379')
        : id === 'redisNoteAsk' ? T.redisNoteAsk('web')
        : id === 'requestIntro' ? T.requestIntro('web', 'SQL Server')
        : id === 'noteCheckLead' ? T.noteCheckLead('web-e')
        : (fn as (a: string) => string)('Redis');
    }
    return { id: 'whole.' + id, text };
  });
}
