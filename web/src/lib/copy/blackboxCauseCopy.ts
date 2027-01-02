/**
 * Every word of "Find the cause" in the Blackbox charts (BL-1178), as approved in docs/prototypes/blackbox-investigate (layout A).
 * The answer is the engine's (POST /api/blackbox/{id}/suspects): the page gives each check a plain name and a plain reason, and never
 * ranks, scores or upgrades a finding. The maps below are keyed by the engine's check id and reason code; a check or a code that is
 * not here is shown with the engine's own words.
 */
const ASK_DBA = 'Ask your database admin.';
const ASK_APP = 'Ask the team that owns the app.';
const WORDS = ['', 'one', 'two', 'three'];

export const CAUSE_TEXT = {
  tab: 'Find the cause',
  tabHint: 'Choose a slow time. Unravis checks the usual causes in what was recorded then.',
  from: 'From',
  to: 'To',
  check: 'Check this time',
  checkAgain: 'Check again',
  firstTitle: 'When was it slow?',
  firstDrag: 'Drag across the slow part of a chart, or change the times.',
  firstTouch: 'Change the times.',
  thenChecks: (n: number) => 'Unravis then checks ' + n + ' usual causes.',
  checking: (n: number) => 'Checking ' + n + ' usual causes…',
  stop: 'Stop',
  failed: 'The recording could not be read.',
  failedHint: 'If it fails again, check that the server is on.',
  retry: 'Try again',
  tooLong: 'This time is too long to check. Choose 24 hours or less.',
  last24: 'Use the last 24 hours',
  errors: {
    order: 'From must be before To.',
    missing: 'Enter both From and To.',
    bad: 'Write a time like 14:05.',
    outside: 'That time is not on the chart. Choose a longer time range first.'
  },
  swap: 'Swap them',
  cleared: (from: string, to: string) => from + ' to ' + to + ' is outside this range, so its answer was cleared.',
  standOut: (n: number) => n === 1 ? '1 thing stands out' : n + ' things stand out',
  nothing: 'Nothing stands out',
  nothingRecorded: 'Nothing was recorded then',
  span: (from: string, to: string) => from + ' to ' + to,
  // Said to a screen reader when a result came and the focus stayed where it was.
  resultFor: (title: string, from: string, to: string) => title + ', ' + from + ' to ' + to + '.',
  notProof: 'Places to look, not proof.',
  startWith: (n: number) => 'Start with ' + (n === 1 ? 'this one' : 'these ' + (WORDS[n] ?? n)) + '.',
  earliestFirst: 'Earliest first.',
  showMore: (n: number) => 'Show ' + n + ' more',
  showFewer: 'Show fewer',
  alsoStoodOut: 'Also stood out, earliest first:',
  compareLabel: 'What this was compared with',
  compared: (from: string, to: string) => 'Compared with ' + from + ' to ' + to + ', the same length just before.',
  pickSlowPart: 'Pick only the slow part: a long time mixes separate problems.',
  // Owner decisions of 26 Dec 2026 (contract DEV-1 and DEV-2): what was really checked, and the crash file's name.
  coverage: (first: string, from: string, to: string) => 'The recording starts at ' + first + ', so this check covers ' + from + ' to ' + to + '.',
  crashFile: (names: string[], more: number) => (names.length === 1 && !more ? 'Crash file: ' : 'Crash files: ') + names.join(', ') + (more ? ' and ' + more + ' more' : ''),
  fromTime: (t: string) => 'from ' + t,
  next: 'Next:',
  chart: 'Chart',
  clearMarks: 'Clear marks',
  details: 'Details',
  hideDetails: 'Hide details',
  actionFor: (action: string, name: string) => action + ': ' + name,
  whereLogs: 'Where are the logs?',
  openServerDetails: 'Open Server details',
  backToCharts: 'Back to Charts',
  openPrograms: 'Open Busiest programs',
  backToCause: 'Back to Find the cause',
  seeEvents: 'See Windows events',
  queryCode: 'Query code:',
  // The tooltip of a bar: the reading as recorded (the bar's own number is rounded, as approved).
  exact: (value: number, unit: string) => value + ' ' + unit,
  cutReadings: (n: number, total: number) => 'The first and the highest, ' + n + ' of ' + total + ' readings.',
  cannotTell: (n: number) => 'Cannot tell (' + n + ')',
  ruledOut: (n: number) => 'Ruled out (' + n + ')',
  allChecks: (n: number) => 'All ' + n + ' checks',
  notRunning: 'The recorder was not running.',
  readInFull: (out: number, all: number, cannot: number) => out + ' of ' + all + ' checks were read in full and showed nothing. ' + cannot + ' cannot tell.',
  wholeRange: 'Use the whole range shown',
  longerRange: 'You can choose a longer time range above.',
  sqlOff: 'SQL Server not recorded.',
  sqlWasNotRecorded: 'SQL Server was not recorded.',
  whatToRecord: 'What to record',
  sqlLocked: 'SQL: ask an administrator.',
  partial: 'Part was unreadable.',
  stopped: (last: string) => last ? 'The recorder was stopped. Last reading: ' + last + '.' : 'The recorder was stopped.',
  goLast: 'Go to the last reading',
  startAgain: 'To record again, press Start recording in Blackbox status.',
  startAgainRemote: 'Start it from Services on that server. Unravis does not start another server.',
  openStatus: 'Open Blackbox status',
  marked: (n: number) => 'Marked: ' + n + (n === 1 ? ' reading.' : ' readings.'),
  markedCut: (n: number, total: number) => 'Marked: ' + n + ' of ' + total + ', first and highest.',
  markLabel: 'Reading',
  windowLabel: 'Checked time',
  dragHint: 'Drag across the slow part to check it.',
  badAnswer: 'Unravis answered in a shape this page does not know. Reload the page; if it stays, the app and page are out of step.',
  before: (d: string) => d + ' before the processor got busy.',
  after: (d: string) => d + ' after the processor got busy.',
  costTiming: 'At its worst, at least twice what it used before.',
  seconds: (n: number) => n + ' s',
  minutes: (n: number) => n + ' min',
  windowsEvent: (id: string, source: string, n: number) => 'Windows event ' + id + ' (' + source + '), ' + n + (n === 1 ? ' time.' : ' times.')
} as const;

/** One plain name per check, used on the cards and the marks. */
export const CAUSE_PLAIN: Record<string, string> = {
  hostCpu: 'The processor was too busy', hostMemory: 'Memory ran short', hostDisk: 'The disks were slow', network: 'Network data was lost',
  appPool: 'A website worker failed or restarted', crashDump: 'A crash file was saved', serverChange: 'Something changed on the server',
  sqlBlocking: 'Database work was held up', sqlPlanChange: 'A query began running differently', sqlQueryCost: 'One query used far more processor',
  sqlDeadlock: 'Queries blocked each other for good', sqlLogin: 'Many database sign-ins failed', sqlErrors: 'The database logged serious errors',
  redis: 'Redis was slow', mongo: 'MongoDB was slow', webRequests: 'Web requests were slow',
  webRoutes: 'One page or call was slow or failing', dotnetGC: 'An app spent its time tidying memory', sqlMemory: 'Database work waited for memory',
  dbLogs: 'Redis or MongoDB reported trouble'
};

/** The short name of a check in the Cannot tell and Ruled out folds. */
export const CAUSE_AREA: Record<string, string> = {
  hostCpu: 'Processor', hostMemory: 'Memory', hostDisk: 'Disks', network: 'Network', appPool: 'Website workers', crashDump: 'Crash files',
  serverChange: 'Server changes', sqlBlocking: 'Held-up database work', sqlPlanChange: 'Changed queries', sqlQueryCost: 'Costly queries',
  sqlDeadlock: 'Deadlocks', sqlLogin: 'Failed database sign-ins', sqlErrors: 'Database error log', redis: 'Redis', mongo: 'MongoDB', webRequests: 'Web speed',
  webRoutes: 'Web pages and calls', dotnetGC: '.NET memory', sqlMemory: 'Database memory', dbLogs: 'Redis and MongoDB logs'
};

/** What to do next, one action per check. An empty text means the doorway (CAUSE_DOOR) is the next step. */
export const CAUSE_NEXT: Record<string, string> = {
  hostCpu: 'Open Busiest programs.', hostMemory: 'Look at the program named in Details.', hostDisk: 'Check backups and scans.', network: 'Ask your network team.',
  appPool: 'Check for a crash or deploy.', crashDump: 'Give the crash file to the program’s owner.', serverChange: 'See what changed.',
  sqlBlocking: ASK_DBA, sqlPlanChange: ASK_DBA, sqlQueryCost: ASK_DBA, sqlDeadlock: 'Ask your database admin for the deadlock report.',
  sqlLogin: 'Check for a wrong password in an app.', sqlErrors: 'Look up the number in the SQL error log.', redis: ASK_APP, mongo: ASK_APP, webRequests: '',
  webRoutes: ASK_APP, dotnetGC: ASK_APP, sqlMemory: ASK_DBA, dbLogs: 'Read that log on the server.'
};

/** The doorway from a finding to Server details: 'logs' opens it with the files list open, 'details' as it opens today. */
export const CAUSE_DOOR: Record<string, 'logs' | 'details'> = { webRequests: 'logs', webRoutes: 'logs', dbLogs: 'logs', appPool: 'logs', crashDump: 'logs', serverChange: 'details' };

/** Why a check was ruled out, in a few words. The engine's full reason is the tooltip. */
export const CAUSE_OUT: Record<string, string> = {
  hostCpu: 'It stayed well below busy.', hostMemory: 'It stayed well under the limit.', hostDisk: 'Reads and writes stayed quick.', network: 'Little data was sent again.',
  appPool: 'No failure or restart was counted.', serverChange: 'The hourly readings show no change.', sqlBlocking: 'No task waited 5 seconds or more.',
  sqlPlanChange: 'No query began running differently.', sqlQueryCost: 'None used far more than before.', sqlDeadlock: 'None were recorded.',
  webRequests: 'Requests were answered quickly.',
  webRoutes: 'No page or call was often slow or failing.', dotnetGC: 'Apps spent little time on it.', sqlMemory: 'No request waited for memory.',
  dbLogs: 'The logs showed none of that.'
};

/** Why a check cannot tell, by the engine's reason code. An unknown code shows the engine's own words. */
export const CAUSE_REASON: Record<string, string> = {
  no_data: 'Not recorded: off, or not on this server.',
  disabled: 'Switched off.',
  insufficient_permissions: 'Needs an administrator.',
  service_unavailable: 'That server did not answer.',
  stale: 'The recording stops before the end.',
  partial: 'Not fully read.',
  inconclusive: 'Raised a little, not clearly.',
  no_comparison: 'No earlier recording to compare with.',
  no_new_lines: 'Nothing new was written.',
  log_missing: 'The log was not found.'
};

/** Checks whose missing reading has a more exact plain reason than the code's. Used only for "not recorded" and "not clear". */
export const CAUSE_QUIET: Record<string, string> = {
  crashDump: 'No crash file was recorded. There may be one.',
  sqlLogin: 'No new log line. Check the log on the server.',
  sqlErrors: 'No new log line. Check the log on the server.',
  redis: 'Nothing slow recorded, but maybe not fully read.'
};

/** The one number on a card, and what it is (the tooltip). */
export const CAUSE_FACT: Record<string, { say: (peak: number) => string; hint: string }> = {
  hostCpu: { say: (p) => Math.round(p) + '% busy', hint: 'The highest reading.' },
  hostDisk: { say: (p) => Math.round(p) + ' ms per transfer', hint: 'The slowest minute, on average. Over 25 ms is slow.' },
  webRequests: { say: (p) => '5 in 100 took ' + p.toFixed(1) + ' s', hint: 'In the slowest minute, 5 in 100 requests took this long or longer.' },
  sqlQueryCost: { say: (p) => Math.round(p) + ' s of processor in 5 min', hint: 'Processor time used between two readings.' },
  sqlBlocking: { say: (p) => 'one task waited ' + Math.round(p) + ' s', hint: 'One task waited this long behind another.' }
};
export const CAUSE_FACT_POOL_HINT = 'The group of websites whose worker failed or restarted.';
export const CAUSE_DISK_STALLS = 'Windows recorded stalls';

/** A known program, by the name Windows gives it. Any other name is printed as recorded. */
export const CAUSE_PROGRAM: Record<string, string> = { sqlservr: 'SQL Server', w3wp: 'The web server', MsMpEng: 'Windows antivirus' };

/** One more sentence in Details. `key` is the engine's key for the finding, already made safe to print. */
export const CAUSE_MORE: Record<string, (key: string) => string> = {
  sqlBlocking: () => 'Give them this query code. It held the others up.',
  sqlPlanChange: () => 'Give them this query code. SQL Server runs it a new way (a new “execution plan”).',
  sqlQueryCost: () => 'Give them this query code.',
  webRequests: (k) => k ? 'Slowest website: ' + k + '.' : '',
  hostDisk: (k) => k ? k + ' moved the most data then.' : '',
  hostCpu: (k) => k ? k + ' was the busiest program.' : '',
  hostMemory: (k) => k ? k + ' grew the most.' : '',
  appPool: () => 'It is the group of websites named above.',
  webRoutes: (k) => k ? 'Page or call: ' + k + '.' : '',
  dotnetGC: (k) => k ? 'It was ' + k + '.' : ''
};

/** The engine's sentences that have a plainer form on screen. */
export const CAUSE_SAY: Record<string, string> = { 'The same query got a new execution plan.': 'The same query began running a new way.' };
