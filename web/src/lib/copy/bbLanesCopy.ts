import type { LintEntry } from './copylint';

/**
 * Fixed copy for the Blackbox lanes of the Investigation timeline and the Choose lanes picker. Lane names and meanings
 * are plain words for a beginner. Nothing here names a cause: a lane shows what the recorder read, nothing more.
 */
export const BBL_TEXT = {
  heading: 'Blackbox lanes',
  intro: 'The Blackbox is a small recorder installed on the server. It writes down many figures at regular intervals. Each lane below is one figure on the same clock as your API calls. Times are in your chosen time zone.',
  summary: (shown: number, max: number): string => shown + (shown === 1 ? ' lane' : ' lanes') + ' shown, ' + max + ' at most',
  choose: 'Choose lanes',
  reset: 'Reset to the starting lanes',
  hide: (name: string): string => 'Hide the lane ' + name,
  hideTitle: 'Hide this lane',
  undo: 'Undo',
  undid: (name: string): string => 'Hid the lane "' + name + '".',
  empty: 'Nothing to show. Choose lanes to add some.',
  noFile: 'This case holds no Blackbox recording yet. Add the recording files to see these lanes.',
  loading: 'Reading the Blackbox recording.',
  failed: 'The Blackbox recording could not be read. Check that the recorder is reachable, then',
  retry: 'Try again',
  partial: 'The read reached its limit, so some lanes may be incomplete.',
  noData: 'The recording has no figure for this lane in this window.',
  unitChanged: 'Not drawn: its unit changed during this window, so the figures cannot share one scale. Choose a shorter window to see it.',
  more: (n: number): string => 'and ' + n + ' more.',
  gapKey: 'The recorder was not running here, so there are no figures. This is not zero.',
  eventKey: 'A mark is an event, such as a restart, a deadlock or a dump file. The list below says what each one is.',
  scaleKey: 'Every lane starts at zero and ends at its own highest value, so shapes compare by when they change, not by height. A lane where low is the worry shows its lowest value instead.',
  scale: (top: string): string => 'scale 0 to ' + top,
  scaleZero: 'always 0 in this window',
  scaleLow: (low: string, top: string): string => 'lowest ' + low + ', scale 0 to ' + top,
  notRecorded: 'not recorded',
  apiLane: 'From the audit database',
  eventsHeading: 'Events in this window',
  eventsNone: 'The recorder wrote no events in this window.',
  firstHeading: 'Which lane moved first?',
  firstHelp: 'The shown lanes that left their own normal range, earliest first. This is a clue and not proof.',
  firstNone: 'No shown lane left its own normal range in this window.',
  pickerTitle: 'Choose lanes',
  searchLabel: 'Search lanes',
  searchHint: 'Search: cpu, deadlock, redis, queue',
  pickerAvail: (n: number): string => n + ' lanes are available.',
  pickerRule: (max: number): string => 'You can show ' + max + ' at once so each stays readable. Changes apply right away.',
  pickerFoot: (n: number, max: number): string => n + ' of ' + max + ' lanes shown',
  pickerFull: (max: number): string => max + ' lanes are shown. Hide one to show this.',
  pickerDone: 'Done',
  pickerNoMatch: 'Nothing matches that. Try cpu, queue or deadlock.',
  groupCount: (on: number, all: number): string => on + ' of ' + all + ' shown',
  counterLabel: (text: string): string => 'Counter: ' + text,
  groupHost: 'The server itself',
  groupSql: 'SQL Server',
  groupIis: 'IIS, HTTP and ASP.NET',
  groupIisLog: 'IIS request logs',
  siteLabel: 'Site',
  siteNote: 'Numbers come from the import of this recording, not from the charts.',
  siteNone: 'No IIS request log numbers were read in this time window.',
  groupRedis: 'Redis',
  groupMongo: 'MongoDB',
  groupMem: 'Memory pressure',
  groupNet: 'Network (TCP)',
  groupLog: 'Error log and crash dumps',
  evRecorderStart: 'The recorder started again (new run)',
  evGap: 'The recorder was not running',
  evWin: 'Windows wrote an entry to its event log',
  evDump: 'A new crash dump file appeared',
  evDeadlock: 'SQL Server ended one query in a deadlock',
  evNonYield: 'SQL Server reported a scheduler that stopped yielding',
  evIoStall: 'SQL Server reported a slow disk',
  evSqlStart: 'SQL Server started',
  evSqlStop: 'SQL Server stopped',
  evSqlError: 'SQL Server wrote an error to its log',
  evSqlWait: 'SQL Server reported a long wait',
  evSlowCommand: 'Redis ran a command that took a long time',
  evLatencySpike: 'Redis answered slowly for a moment',
  evRedisStart: 'Redis started',
  evInflightOp: 'MongoDB was running an operation at this time',
  evServiceState: "The recorder's access to Redis or MongoDB changed here. The lanes may have a gap.",
  laneHost: 'The server itself',
  poolNote: (pool: string): string => 'Pool ' + pool + ' (a label of this case, never the pool name)'
} as const;

const GAP = ' The lanes may have a gap here.';

/**
 * Sentences for a service-state event: one per group of the recorder's state words (see servicestate.go), for Redis and for
 * MongoDB. They say what the recorder saw, never why. The word itself is never shown.
 */
export const BBL_STATE_TEXT: Record<'redis' | 'mongo', Record<string, string>> = {
  redis: {
    ok: 'The recorder could read Redis again.',
    'password-needed': 'The recorder saw that Redis wants a password it does not have.' + GAP,
    'password-refused': 'The recorder saw Redis turn down its saved password.' + GAP,
    down: 'The recorder could not reach Redis.' + GAP,
    'not-trusted': 'The recorder did not trust its link to Redis. It read no figures.' + GAP,
    denied: 'The recorder was not allowed to read Redis.' + GAP
  },
  mongo: {
    ok: 'The recorder could read MongoDB again.',
    'password-needed': 'The recorder saw that MongoDB wants a login it does not have.' + GAP,
    'credential-needed': 'The recorder saw that MongoDB wants a login it does not have.' + GAP,
    'password-refused': 'The recorder saw MongoDB turn down its saved login.' + GAP,
    'auth-refused': 'The recorder saw MongoDB turn down its saved login.' + GAP,
    wide: 'The recorder held back from MongoDB. Its saved account can do more than read.' + GAP,
    down: 'The recorder could not reach MongoDB.' + GAP,
    'not-trusted': 'The recorder did not trust its link to MongoDB. It read no figures.' + GAP,
    denied: 'The recorder was not allowed to read MongoDB.' + GAP
  }
};

/** Lane names and meanings, one plain pair per lane. Kept apart from the chrome copy so the lane table stays one place. */
export const BBL_LANE_TEXT: Record<string, { name: string; what: string }> = {
  cpu: { name: 'Host CPU busy', what: 'How busy the processors are, all together.' },
  mem: { name: 'Memory available', what: 'Memory nobody is using. Low is the worry.' },
  disk: { name: 'Disk time per transfer', what: 'How long one read or write to disk takes.' },
  dq: { name: 'Disk queue length', what: 'Reads and writes lined up for the disk.' },
  free: { name: 'Free space (recordings drive)', what: 'Free space on the drive the Blackbox saves to. Low is the worry.' },
  blk: { name: 'SQL queries held up', what: 'Queries stopped by another query that holds a lock. First SQL Server instance.' },
  lwt: { name: 'SQL lock wait time', what: 'How long queries sit and wait on locks.' },
  dl: { name: 'SQL deadlocks', what: 'Two queries stuck on each other. SQL Server ended one.' },
  gp: { name: 'SQL memory grants pending', what: 'Queries that cannot start until memory is free.' },
  ple: { name: 'SQL page life expectancy', what: 'How long data stays in memory before it is pushed out. Low is the worry. First SQL Server instance.' },
  bat: { name: 'SQL batch requests', what: 'How many requests SQL Server gets each second. First SQL Server instance.' },
  uc: { name: 'SQL user connections', what: 'How many connections are open to SQL Server. First SQL Server instance.' },
  lw: { name: 'SQL lock waits', what: 'How many lock waits start each second. First SQL Server instance.' },
  comp: { name: 'SQL compilations', what: 'How many query plans SQL Server builds each second. First SQL Server instance.' },
  recomp: { name: 'SQL re-compilations', what: 'How many query plans SQL Server builds again each second. First SQL Server instance.' },
  ilreq: { name: 'IIS log: requests', what: 'Requests the IIS log of the chosen site counted in one reading.' },
  il5xx: { name: 'IIS log: server errors (5xx)', what: 'Requests of the chosen site that failed with a 5xx answer.' },
  ilp95: { name: 'IIS log: slowest 5%', what: '95 of 100 requests of the chosen site finished within this time (an upper bound).' },
  il5s: { name: 'IIS log: slower than 5 seconds', what: 'Requests of the chosen site that took more than 5 seconds.' },
  hq: { name: 'Web requests queued', what: 'Requests held in the HTTP.sys queue before IIS picks them up. Shows the busiest pool.' },
  rej: { name: 'Web requests turned away (total)', what: 'Running total of requests refused when a queue was full. Shows the pool that turned away the most.' },
  wr: { name: 'Website requests running', what: 'Requests a website process is working on right now. Shows the busiest process.' },
  ping: { name: 'Website response check', what: 'How long a website process takes to answer a ping from the Blackbox. Shows the slowest process.' },
  aq: { name: 'ASP.NET requests queued', what: 'Requests held inside the ASP.NET application.' },
  rmem: { name: 'Redis memory used', what: 'Memory the Redis cache holds.' },
  rcl: { name: 'Redis blocked clients', what: 'Clients stuck on a blocking Redis command.' },
  rops: { name: 'Redis commands per second', what: 'How many commands Redis runs each second.' },
  rcn: { name: 'Redis clients', what: 'How many programs are connected to Redis.' },
  rcs: { name: 'Redis CPU (system)', what: 'Processor time Redis uses inside the system. 100 is one full core.' },
  rcu: { name: 'Redis CPU (user)', what: 'Processor time Redis uses for its own work. 100 is one full core.' },
  rup: { name: 'Redis uptime', what: 'How long Redis has run since it last started. A drop means it started again. Low is the worry.' },
  rfr: { name: 'Redis memory fragmentation', what: 'Memory Redis holds from the system, compared with the memory it uses for data. 1 is even.' },
  rev: { name: 'Redis keys pushed out per second', what: 'How many keys Redis pushed out of memory each second.' },
  rrj: { name: 'Redis connections turned away per second', what: 'How many connections Redis refused each second.' },
  rex: { name: 'Redis keys timed out per second', what: 'How many keys reached their time limit and went away each second.' },
  masr: { name: 'MongoDB asserts per second', what: 'How many times MongoDB logged an assert each second. An assert is an internal check that did not pass.' },
  mcon: { name: 'MongoDB connections used', what: 'How many connections are open to MongoDB.' },
  mcu: { name: 'MongoDB cache used', what: 'Share of the MongoDB cache that is full.' },
  mcd: { name: 'MongoDB cache not yet saved', what: 'Share of the MongoDB cache that holds changes not yet written to disk.' },
  mqry: { name: 'MongoDB queries per second', what: 'How many queries MongoDB runs each second.' },
  mins: { name: 'MongoDB inserts per second', what: 'How many inserts MongoDB runs each second.' },
  mupd: { name: 'MongoDB updates per second', what: 'How many updates MongoDB runs each second.' },
  mdel: { name: 'MongoDB deletes per second', what: 'How many deletes MongoDB runs each second.' },
  mgm: { name: 'MongoDB cursor reads per second', what: 'How many follow-up reads of an open result MongoDB runs each second.' },
  mcmd: { name: 'MongoDB commands per second', what: 'How many commands MongoDB runs each second.' },
  mqr: { name: 'MongoDB readers lined up', what: 'Read requests lined up in MongoDB.' },
  mqw: { name: 'MongoDB writers lined up', what: 'Write requests lined up in MongoDB.' },
  mops: { name: 'MongoDB operations running', what: 'How many operations MongoDB is running right now.' },
  mlag: { name: 'MongoDB replica lag', what: 'How far a copy of the data runs behind the main MongoDB server. Shows the largest lag.' },
  mhl: { name: 'MongoDB replica members up', what: 'One for a copy that is up, zero for a copy that is down. Shows the lowest. Low is the worry.' },
  mup: { name: 'MongoDB uptime', what: 'How long MongoDB has run since it last started. A drop means it started again. Low is the worry.' },
  pgs: { name: 'Paging traffic', what: 'Data moved between memory and disk. High means memory is short.' },
  pp: { name: 'Windows kernel memory', what: 'Memory the Windows kernel itself holds (paged pool).' },
  tcpr: { name: 'TCP packets resent', what: 'Network packets that had to be sent again.' },
  evt: { name: 'Windows error log entries', what: 'Entries Windows wrote to its System or Application log.' },
  dmp: { name: 'New crash dump files', what: 'A program crashed and Windows saved a memory dump.' }
};

/** Every fixed string and a sample of each built string, for the copy lint. */
export function bbLanesCopyEntries(): LintEntry[] {
  const samples: Record<string, string> = {
    summary: BBL_TEXT.summary(8, 10),
    more: BBL_TEXT.more(12),
    hide: BBL_TEXT.hide('Host CPU busy'),
    undid: BBL_TEXT.undid('Host CPU busy'),
    scale: BBL_TEXT.scale('83 %'),
    scaleLow: BBL_TEXT.scaleLow('1.09 GB', '6.91 GB'),
    pickerAvail: BBL_TEXT.pickerAvail(24),
    pickerRule: BBL_TEXT.pickerRule(10),
    pickerFoot: BBL_TEXT.pickerFoot(8, 10),
    pickerFull: BBL_TEXT.pickerFull(10),
    groupCount: BBL_TEXT.groupCount(2, 5),
    counterLabel: BBL_TEXT.counterLabel('Memory\\Available Bytes'),
    poolNote: BBL_TEXT.poolNote('pool-1a2b3c4d')
  };
  const out: LintEntry[] = [];
  for (const [id, value] of Object.entries(BBL_TEXT)) out.push({ id: 'bbLanes.' + id, text: typeof value === 'function' ? samples[id] : value });
  for (const [service, words] of Object.entries(BBL_STATE_TEXT)) {
    for (const [word, text] of Object.entries(words)) out.push({ id: 'bbLanes.state.' + service + '.' + word, text });
  }
  for (const [id, v] of Object.entries(BBL_LANE_TEXT)) {
    out.push({ id: 'bbLanes.lane.' + id + '.name', text: v.name }, { id: 'bbLanes.lane.' + id + '.what', text: v.what });
  }
  return out;
}
