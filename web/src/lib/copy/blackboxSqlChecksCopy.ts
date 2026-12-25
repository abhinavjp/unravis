// Words of the five SQL Server cards in Open charts (BL-1330), copied from the approved prototype
// web/prototype/blackbox-charts-sqlchecks-PROTOTYPE.html (owner 2026-12-24). The words marked "not in the prototype" cover states it does
// not draw; they are listed in docs/prototypes/contracts/blackbox-charts-sqlchecks.md.
const s = (n: number, one: string, many: string) => (n === 1 ? '1 ' + one : n + ' ' + many);

export type SqlCardId = 'cpu' | 'backups' | 'checks' | 'jobs' | 'queryStore';

export const SQL_CARDS: Array<{ id: SqlCardId; title: string; help: string; check: string }> = [
  { id: 'cpu', title: 'SQL Server processor share', help: 'Of all the processor time on this computer: how much SQL Server used, how much other programs used and how much was idle.', check: 'Processor split' },
  { id: 'backups', title: 'Backups', help: 'How long ago each database was last backed up. Databases are shown by their number, never by name.', check: 'Backup age' },
  { id: 'checks', title: 'Consistency checks and damaged pages', help: 'When each database last passed DBCC CHECKDB, and pages SQL Server has flagged as damaged.', check: 'Last consistency check, Damaged pages' },
  { id: 'jobs', title: 'Agent jobs', help: 'Jobs running now and runs that failed in the last day. A job is shown as the first 8 characters of its id.', check: 'Running Agent jobs, Failed Agent jobs' },
  { id: 'queryStore', title: 'Slowest query plans (Query Store)', help: 'The plans with the longest runs over about the last hour. No query text is ever stored: a query is shown as a fingerprint.', check: 'sql.queryStore' }
];

export const SQL_CHECKS_TEXT = {
  helpLabel: (title: string) => 'What is ' + title + '?',
  plot: 'Processor share over the time range',
  legendSql: 'SQL Server', legendOther: 'Other programs', legendIdle: 'Idle',

  offTitle: 'Not recorded',
  offText: (check: string) => 'Tick “' + check + '” under What to record to start.',
  offButton: 'Open What to record',
  storeOffTitle: 'Query Store reading is off',
  storeOffText: 'It is off unless you turn it on. Run this on the server: unravis-blackbox config set sql.queryStore on',

  rightsTitle: 'The recorder may not read this',
  rightsServer: 'The login is missing the right to view server state.',
  rightsJobs: 'The login needs read access to two msdb job tables. The grant script has the lines, commented out.',
  rightsStore: 'The login has no access to these databases, or more rights than the recorder accepts.',
  rightsButton: 'Show how to fix it',
  rightsHide: 'Hide how to fix it', // not in the prototype
  fixLabel: 'Script for the SQL Server administrator', // not in the prototype
  copy: 'Copy', copied: 'Copied', // not in the prototype

  emptyTitle: 'No reading yet',
  emptyHour: 'This is read once an hour. The first reading appears within an hour.',
  // Not in the prototype: a range shorter than the hour between two readings can be empty although the recording is fine.
  shortTitle: 'No reading in this range',
  shortHour: 'This is read once an hour. Choose a range of 2 hours or more to see the last reading.',
  emptyMinutes: 'The first reading appears within 5 minutes.',

  cpuHigh: (min: number) => 'SQL Server used 70% or more for ' + s(min, 'minute', 'minutes'),
  cpuFine: 'Processor use was normal',
  cpuPeak: (pct: number, at: string) => 'Highest ' + pct + '% at ' + at + '.',
  cpuOther: (pct: number) => 'Other programs stayed near ' + pct + '%.',
  cpuAvg: (pct: number) => 'SQL Server averaged ' + pct + '%.',
  cpuIdle: (pct: number) => 'Idle stayed above ' + pct + '%.',

  bkBad: (n: number) => (n === 1 ? '1 database has no recent backup' : n + ' databases have no recent backup'),
  bkFine: 'Every database has a recent backup',
  bkNoFullOne: (db: number) => 'Database ' + db + ' has no full backup in 35 days.',
  bkNoFullMany: (n: number) => n + ' databases have no full backup in 35 days.',
  bkLogOne: (db: number, age: string) => 'Database ' + db + ' has not had a log backup for ' + age + '.',
  bkNoLogOne: (db: number) => 'Database ' + db + ' has no log backup in 35 days.',
  bkLogMany: (n: number) => n + ' databases have not had a log backup for more than 24 hours.',
  bkOldest: (full: string, log: string) => 'Oldest full backup ' + full + (log ? ', oldest log backup ' + log : '') + '.',
  bkNone: 'No user database on this server', // not in the prototype
  kvDatabases: 'databases read', kvNoFull: 'with no full backup in 35 days', kvOldestLog: 'oldest log backup', kvOldestFull: 'oldest full backup', kvOldestFullFound: 'oldest full backup found',
  colDatabase: 'Database', colFull: 'Full', colDiff: 'Differential', colLog: 'Log',
  dbNumber: (db: number) => 'number ' + db,
  none35: 'none in 35 days', none: 'none',

  ckDamaged: (n: number) => 'SQL Server has flagged ' + s(n, 'damaged page', 'damaged pages'),
  ckNewest: (age: string) => 'The newest was flagged ' + age + ' ago.',
  ckRepair: 'Restore or repair needs your database administrator.',
  ckLate: (n: number) => (n === 1 ? '1 database has no recent consistency check' : n + ' databases have no recent consistency check'),
  ckNeverOne: (db: number) => 'Database ' + db + ' was never checked.',
  ckNeverMany: (n: number) => n + ' databases were never checked.',
  ckLateOne: (db: number, age: string) => 'Database ' + db + ' was last checked ' + age + ' ago.',
  ckLateMany: (n: number) => n + ' databases were last checked more than 14 days ago.',
  ckFine: 'No damaged pages, every database checked', ckFinePages: 'No damaged pages', ckFineDates: 'Every database checked',
  ckOldest: (age: string) => 'Oldest clean check ' + age + ' ago.',
  kvDamaged: 'damaged pages', kvRepaired: 'repaired pages', kvNever: (n: number) => (n === 1 ? 'database never checked' : 'databases never checked'), kvNeverNone: 'never checked', kvOldestCheck: 'oldest clean check',
  colCheck: 'Last clean check', never: 'never', ago: (age: string) => age + ' ago',

  jobFailed: (n: number) => (n === 1 ? '1 job run failed in the last day' : n + ' job runs failed in the last day'),
  jobLong: (age: string) => 'One job has been running for ' + age,
  jobFine: 'No job failed in the last day',
  jobIdle: 'Nothing is running now.',
  jobRunning: (n: number) => (n === 1 ? '1 job is running now.' : n + ' jobs are running now.'),
  jobRunOnly: 'Running jobs were read', // not in the prototype: the failed runs could not be read
  kvRunning: 'running now', kvLongest: 'longest running', kvFailed: 'failed in the last day',
  colJob: 'Job', colFailed: 'Failed in the last day', colRunning: 'Running now for',

  qsSlower: (n: number) => (n === 1 ? '1 query changed plan and became slower' : n + ' queries changed plan and became slower'),
  qsWhich: (q: string, plans: number, times: number, atLeast = false) => 'Fingerprint ' + q + ' has ' + plans + ' plans. One runs ' + (atLeast ? 'at least ' : '') + times.toLocaleString('en-US') + ' times longer than ' + (plans > 2 ? 'another.' : 'the other.'),
  qsFine: 'No query changed plan',
  qsFineMany: 'No query became much slower with another plan', // not in the prototype: a query has two plans of about the same speed
  qsLongest: (t: string) => 'The slowest run in the last hour took ' + t + '.',
  // not in the prototype: the recorder keeps the longest plans only, so a fast plan can be missing
  qsUncompared: (n: number) => (n === 1 ? '1 query has a faster plan' : n + ' queries have a faster plan') + ' that is not in the recorded list, so it was not compared.',
  qsNothing: 'No query ran in the last hour.', // not in the prototype
  qsUnread: (n: number) => (n === 1 ? '1 database could not be read.' : n + ' databases could not be read.'), // not in the prototype
  colPlan: 'Query plan', colLongest: 'Longest', colAverage: 'Average', colRuns: 'Runs', colPlans: 'Plans',
  plan: (db: number, plan: number) => 'database ' + db + ', plan ' + plan,

  // Not in the prototype: what a card says in a state the owner has not seen drawn. Each uses the prototype's own status box.
  refusedText: 'SQL Server refused the sign-in, or the login has more rights than the recorder accepts.',
  offFailTitle: 'The recorder stopped asking', offFailText: 'It failed 10 times in a row. It asks again when the Blackbox SQL service restarts.',
  failingTitle: 'The last tries failed', failingText: 'The recorder tries again by itself.',
  unsupportedTitle: 'Not available', unsupportedText: 'This SQL Server does not have what this check reads.',
  noStoreTitle: 'Query Store is off in every database', noStoreText: 'There is nothing to read until a database has Query Store on.',
  unknownText: 'This recorder does not say why. A newer recorder does.',
  lockedText: 'This PC may not open the SQL recordings. Open this Blackbox by its address to see them.',
  more: (n: number) => (n === 1 ? '1 more is not listed.' : n + ' more are not listed.'),
  cut: 'There were more than one reading can hold, so the real counts can be higher.',
  checkNames: { checkdb: 'Last consistency check', suspect: 'Damaged pages', jobsrunning: 'Running Agent jobs', jobfails: 'Failed Agent jobs' } as Record<string, string>,
  without: { notTicked: 'is not ticked under What to record.', noPermission: 'may not be read by the recorder.', refused: 'may not be read by the recorder.', off: 'stopped after 10 failures.', failing: 'could not be read the last time.', notSupported: 'is not available on this SQL Server.', noReading: 'has no reading yet.', unknown: 'has no reading in this time range.' } as Record<string, string>
};
