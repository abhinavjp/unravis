export const FORM = {
  showPassword: 'Show password',
  savedLabel: 'Use a saved connection',
  newConnection: 'Type a new connection',
  remote: ' (not this PC)',
  hasPassword: ' (password saved)',
  emptySaved: (name: string) => `No saved ${name} connections yet.`,
  replaced: (name: string) => `Replaced what you typed with ${name}.`,
  fresh: 'This is now a new connection.',
  defaultAddress: 'mongodb://localhost:27017',
  server: 'Server name',
  serverHint: 'For example db1 or 192.168.4.2,1655 (port after the comma).',
  /** Prototype sqlForm: the example is this PC's own computer name (the prototype's "web"). */
  serverHintPc: (pcName: string): string => `This PC: its name or a dot (.). A port goes after a comma: ${pcName || 'name'},1433.`,
  auth: 'Authentication',
  auths: [['windows', 'Windows account of the recorder (suggested)'], ['sql', 'My own SQL login']] as const,
  ownLoginHint: 'Use this only if you do not want the recorder’s own account.',
  // BL-1089: the recorder's own Windows account, shown when it is chosen. Words copied from the approved prototype.
  recorderLogin: 'NT SERVICE\\UnravisBlackboxSql',
  acctBefore: 'Signs in as ',
  acctAfter: ', the recorder’s own Windows account. No password.',
  acctMore: 'What can it do?',
  acctMoreText: 'It reads SQL Server’s health numbers and database names. It cannot read your tables or change anything.',
  winOtherServer: 'The recorder on that server signs in as NT SERVICE\\UnravisBlackboxSql there. Run the script in that server’s SQL Server.',
  scriptSummary: 'If the test fails, copy this script',
  scriptHint: 'SSMS (SQL Server Management Studio) is Microsoft’s free tool for running commands on a SQL Server. Run the script in a new query window, as an admin.',
  scriptNone: 'The script is shown here once the recorder has been asked about this PC. Choose Test only to ask it.',
  copyScript: 'Copy script',
  copiedScript: 'Copied.',
  testAgain: 'Test again',
  ownPcNote: 'That is this PC, so the recorder’s own Windows account is used.',
  moreSettings: 'More settings',
  /** The step under a SQL test that could not reach the server (prototype NEXT_UN). */
  nextUnreachableSql: 'Check the server name and port, and that SQL Server is switched on and accepts connections.',
  windows: 'The recorder signs in with its own Windows login. There is no password to keep.',
  encrypt: 'Encrypt',
  encryption: [['mandatory', 'Mandatory'], ['optional', 'Optional'], ['strict', 'Strict']] as const,
  trust: 'Trust server certificate (this PC only)',
  trustHint: 'Skips the certificate check. Off unless this PC is the server. If ticked, it is written to the audit log.',
  /** HOTFIX-TRUST (BL-1208): in the place of the tick while the server is another computer (BBC-06). */
  trustRemote: 'Trust server certificate works only for SQL Server on this PC. For this server, its certificate must be trusted by this PC: install the server\u2019s certificate (or the authority that issued it) on this PC, then press Test only.',
  encryptHint: 'Mandatory is safest. Use Optional only if the server has no certificate.',
  user: 'User name',
  userOptional: 'User name (optional)',
  password: 'Password',
  passwordOptional: 'Password (optional)',
  keepPassword: 'Saved password kept',
  keptPassword: 'The saved password is used. It is never shown.',
  retypePassword: 'The saved password is never shown. Type it again to check the connection.',
  notUsed: 'The saved password is not used. Type one if it is needed.',
  remember: 'Also keep the password',
  rememberHint: 'Kept on this PC, sealed to your Windows account, never shown. Off: you type it each time.',
  // BL-1089 (BBC-03): "Save this connection", ticked at the start. Words copied from the approved prototype.
  keepLabel: 'Save this connection',
  keepHint: 'Not ticked: used now, not kept.',
  keepOn: 'It will be in your saved list next time.',
  keepDone: 'Already saved.',
  keptLine: 'Kept in your saved list.',
  notKeptLine: 'Not added to your saved list.',
  thisPcLabel: 'This PC',
  redisLabel: (address: string): string => `Redis on ${address}`,
  keepFailed: 'The connection works, but it could not be added to your saved list.',
  // BL-1089 (BBC-06): the choice that skips the certificate check is written to the audit log.
  insecureAudit: 'This choice is written to the audit log.',
  database: 'Database (optional)',
  databaseHint: 'Leave empty to use the login’s default database.',
  name: 'Connection name (optional)',
  nameHint: 'A short name to find it by. Without one the server name is used.',
  startHint: 'Recording starts with the Standard set. Once it runs, change it under What to record.',
  address: 'Connection address',
  addressHint: 'For example: mongodb://host:27017. If you type the user name and password below, leave them out of the address.',
  loginDb: 'Login database (optional)',
  loginDbHint: 'The database that holds this user. If you are not sure, leave it as admin.',
  mongoRefused: 'MongoDB refused the saved login. Type the new password.',
  redisRefused: 'Redis refused the saved password. Type the new password. Ask whoever runs Redis if you are not sure.',
  redisServer: 'Server',
  redisServerHint: 'The name or address of the computer that runs Redis.',
  // The other-server warning under the Redis server field (prototype `farHtml`). "this PC" becomes "this server" on the another-server view.
  farHead: (here: string) => `This Redis is not on ${here}. Your password and the data cross the network. `,
  farTlsOff: 'Turn on TLS (encryption).',
  farTlsInsecure: 'TLS is on, but without checking the certificate, so it may be the wrong server.',
  farTlsOn: 'TLS is on, so they are encrypted on the way.',
  farChoose: 'Choose encryption',
  farNote: 'Copy a Redis security note',
  typedServerName: 'Type the server name first.',
  serverNameNoSpaces: 'Type the server name, with no spaces.',
  redisHostScript: 'That looks like a script, not an address.',
  port: 'Port',
  portHint: 'Redis usually listens on port 6379.',
  redisUser: 'unravis-bb',
  redisUserHint: 'Leave it empty to use the default user. Needs Redis 6 or newer.',
  redisPasswordHint: 'Leave it empty if Redis has no password. Ask whoever runs Redis if you are not sure.',
  partial: (kind: string) => `Not only the ${kind}?`,
  wholeShown: 'Showing the whole connection.',
  test: 'Test only',
  save: 'Save and check',
  anyway: 'Save (still no access)',
  anywayHint: 'Saves it as not tested. Recording stays off until a check passes.',
  sqlScript: 'That looks like a script, not a server name.',
  mongoScript: 'That looks like a script, not an address.',
  typedServer: 'Type the server name.',
  typedAddress: 'Type the connection address.',
  typedUser: 'Type the user name.',
  typedPassword: 'Type the password.',
  /** BL-1195: the recorder saves a Redis on another computer only with its password. */
  farNeedsPassword: 'A Redis on another computer needs its password. Type it.',
  typedBoth: 'Type the user name and password.',
  typedPort: 'Type a port from 1 to 65535.',
  notSaved: 'Not saved.',
  // Prototype WIN_REFUSED: the recorder's own Windows login signed in but cannot read yet (a Windows form is never saved without access).
  winRefused: 'The recorder’s account NT SERVICE\\UnravisBlackboxSql signed in but cannot read the health numbers. Next: open “If the test fails” below, copy the script and run it in SSMS as an admin.',
  typedWithoutPassword: 'You gave a user name but no password. Add the password or clear the user name.',
  sqlTypedUser: 'Type the user name, or choose Windows Authentication.',
  sqlTypedPassword: 'Type the password first, or choose Windows Authentication.',
  sqlTypedServer: 'Type the server name first.',
  testWindows: 'Connected as the recorder’s Windows login. Read the server version only. Nothing was changed.',
  testSql: (user: string) => 'Connected and signed in as ' + user + '. Read the server version only. Nothing was changed.',
  testUser: (user: string) => 'Connected and signed in as ' + user + '.',
  testPassword: 'Connected and signed in with the password.',
  testNoPassword: 'Connected without a password.',
  caseUse: 'Use it for recording',
  caseNext: 'Next: use it for recording.',
  caseHint: 'You will pick it, check it, then choose what to record.',
  // BL-1040: Encryption choices, copied from the approved prototype (blackbox-status-charts-PROTOTYPE.html).
  encryptionLegend: 'Encryption',
  encryptionHint: 'Encryption protects the password on the way to the server.',
  encryptionOff: 'Off (this server does not use TLS)',
  encryptionOffHint: 'Ask whoever runs the database if you are not sure.',
  encryptionSystem: 'On, checked with this PC\'s trust list (use this when the server needs TLS)',
  encryptionCustom: 'On, with my company\'s certificate file (CA file)',
  encryptionInsecure: 'On, without checking the certificate (advanced)',
  caPath: 'Path of ca.pem on this PC',
  caPathPlaceholder: 'C:\\certs\\ca.pem',
  caPathHint: 'Use the CA file (ca.pem) from a local disk of this PC, never the server\'s key file.',
  caPathNeeded: 'Type the path of the CA file (ca.pem) on this PC.',
  insecureNote: 'The connection is still encrypted but Unravis cannot tell whether it reached the right server.',
  // What a saved or tested connection says about its Encryption choice.
  encWords: {
    off: 'Encryption off',
    system: 'Encryption on, checked with this PC\u2019s trust list',
    custom: 'Encryption on, with my company\u2019s certificate file (CA file)',
    insecure: 'Encryption on, certificate not checked'
  } as Record<string, string>,
  testedMongo: (address: string, encryption: string): string => `Connected to ${address} with ${encryption}. Nothing was saved.`,
  savedMongo: (address: string, encryption: string): string => `MongoDB saved. This PC now reads ${address} with ${encryption}.`,
  savedRedis: (address: string, encryption: string): string => `Redis saved. This PC now reads ${address} with ${encryption}.`,
  // Redis only: shown after the CA file box. The server asks for it with both On choices that check a certificate (the prototype said optional: a deviation, fixed here).
  serverName: 'Server name on its certificate',
  serverNameHint: 'The name on the certificate of the Redis server. Ask whoever runs Redis if you are not sure.',
  // NOT in the prototype: the app's own check has no Encryption fields, so Test only cannot try an On choice for Redis.
  redisTestNeedsSave: 'Test only cannot check Encryption yet. Choose Save and check: it tests the connection before it saves anything.',
  nothingSaved: 'Nothing was saved.',
  keepsRecording: (address: string): string => `Recording continues with the connection you had (${address}).`,
  auditFailed: 'Saved, but the audit entry could not be written.',
  // The other-server warning box. The server's own sentences win; these are only the fallback.
  otherServerLabel: 'Another server',
  otherServerMain: 'This address is another server. Readings of this PC (processor, disks) will not describe that server; the database figures come from that server over the network. To record that server\u2019s own processor and disks, install the Blackbox on it.',
  otherServerPlain: 'The connection would not be encrypted: the password could be read on the way.',
  otherServerInsecure: 'The certificate is NOT checked, so Unravis cannot tell whether it reached the right server.',
  otherServerChecked: 'The certificate is still checked and the password stays protected on this PC. Unravis will keep reading it over the network.',
  warnSavePlain: 'Save without encryption',
  warnTestPlain: 'Test without encryption',
  warnChoose: 'Choose Encryption',
  warnSave: 'Save anyway',
  warnTest: 'Test only',
  warnCancel: 'Cancel'
};

/**
 * The failed-stage sentences of the prototype, by the server's reason. The server's own sentence (`what`) is shown when it has one;
 * these are only the fallback when it sends none.
 */
export const MONGO_STAGE_FALLBACK: Record<string, string> = {
  'mongo-tls-needed': 'This server needs an encrypted connection and Encryption is Off. Choose one of the On choices and try again.',
  'mongo-tls-untrusted': 'The certificate comes from a company this PC does not know. Choose On, with my company\'s certificate file (CA file), and give the path of ca.pem.',
  'mongo-tls-invalid': 'The certificate has run out, or is not valid yet. Ask whoever runs MongoDB to renew it, and check the date on this PC.',
  'mongo-tls-refused': 'The server answered but refused an encrypted connection. Check the port, or choose Off if this server does not use TLS.',
  'mongo-ca-file': 'The CA file could not be read, or it is not a certificate. Check the path of ca.pem and try again.',
  'mongo-ca-key': 'This file contains a private key. Use the CA file (ca.pem), never the server\'s key file.'
};

/**
 * BL-1195: the reasons of a Redis on another server, in the server's own sentences (internal/blackbox/redispassword_words.go). The server's `what`
 * is shown first; these are only the fallback when it sends none. They are the server's words, so they are not part of the plain-words lint.
 */
export const REDIS_REMOTE_FALLBACK: Record<string, string> = {
  'redis-address-invalid': 'The Redis address is not valid. Use host:port, without a user name or password. Nothing was saved.',
  'redis-remote-warning': 'This Redis is on another server, so make sure the connection to it is secured (a private network or firewall, and encryption). Run the command again with --accept-remote to go on. Nothing was saved.',
  'redis-remote-encryption-needed': 'Choose the encryption for a Redis on another server: --redis-tls system, custom or insecure, or off typed on purpose. Nothing was saved.',
  'redis-remote-unreachable': 'The Redis on the other server did not answer. Check the address, that Redis is running and that its port is open to this machine. Nothing was saved.',
  'redis-tls-remote': 'This Redis is on another server, so its encryption is saved together with its password. Run set-redis-password again with --redis-address and --redis-tls. Nothing was changed.'
};

/** SQL Server form only (prototype sqlWinBlock / gInfo): the version choice above the script in "If the test fails, copy this script". */
export const SQL_FORM = {
  version: 'Your SQL Server version',
  versions: [['2022', 'SQL Server 2022 or newer'], ['2019', 'SQL Server 2019 or older']] as const,
  versionHelp: 'Not sure? Run SELECT @@VERSION in SSMS. The year is on the first line.'
};
