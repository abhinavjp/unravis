/**
 * Words of the "IIS request logs" group in Open charts, its Timeline lanes entry and its What to record row (BL-1002, BL-AUD-076).
 * Same words as the approved prototype web/prototype/blackbox-charts-iislog-PROTOTYPE.html. Plain words first; log field names
 * (time-taken, HTTPERR) only in the help.
 */
export const IIS_LOG_TEXT = {
  group: 'IIS request logs',
  sitesRead: (n: number) => n + ' ' + (n === 1 ? 'site read' : 'sites read'),
  sitesReadOf: (read: number, total: number) => read + ' of ' + total + ' ' + (total === 1 ? 'site' : 'sites') + ' read',
  whichMissing: 'Which sites are missing?',
  every: (lo: number, hi: number) => (lo === hi ? 'Every ' + lo + ' s.' : 'Every ' + lo + ' to ' + hi + ' s.'),
  siteTitle: (no: string) => 'Site ' + no,
  showMore: (n: number) => 'Show ' + n + ' ' + (n === 1 ? 'more site' : 'more sites'),
  fewerLines: 'Fewer lines',
  sum: (req: string, errs: number | null) => req + ' requests' + (errs == null ? '' : ', ' + errs + ' ' + (errs === 1 ? 'server error' : 'server errors')),

  chipUnreadable: 'Not readable',
  chipCountsOnly: 'Counts only',
  chipBehind: 'Catching up',
  chipNoReading: 'No reading',
  chipOk: 'Log read OK',
  spikeAt: (t: string) => 'Spike at ' + t,

  failures: (v: string, t: string) => 'Failures: ' + v + ' at ' + t + '.',
  slow5: (v: string, t: string) => 'Slow: ' + v + ' over 5 s at ' + t + '.',
  slow1: (v: string, t: string) => 'Slow: ' + v + ' over 1 s at ' + t + '.',
  okSlowest: (v: string, t: string) => 'No failures. Slowest request ' + v + ' at ' + t + '.',
  okP95: (v: string, t: string) => 'No failures. Slowest 5% ' + v + ' at ' + t + '.',
  okNoTimes: 'No failures. Times not recorded.',

  whatToCheck: 'What to check',
  check1: "The recorder account can read the site's log folder.",
  check2: 'The log file still exists.',
  check3: 'Wait one reading, then look again.',
  noneTicked: 'No lines are ticked for this site.',
  showUsual: 'Show the usual lines',
  moreLines: 'More lines',
  plotLabel: (strip: string, site: string) => strip + ', ' + site + '. Use the left and right arrow keys to read each reading.',
  pinned: 'Pinned. Click again to release.',
  noReading: 'no reading',
  peak: (t: string) => 'Peak ' + t,
  peakAt: (t: string) => 'Peak at ' + t,

  noted: 'Noted in this log',
  notedAt: (name: string, t: string) => name + ' at ' + t + '.',
  notedSince: (name: string, t: string) => name + ' since ' + t + '.',
  stillUnread: (size: string) => ' About ' + size + ' is still unread.',

  leftOutPrefix: 'Not read: ',
  leftOutNotDaily: (n: number) => n + ' ' + (n === 1 ? 'site has' : 'sites have') + ' no log file for today',
  leftOutOff: (n: number) => n + ' ' + (n === 1 ? 'site has' : 'sites have') + ' logging is turned off',
  leftOutCentral: (n: number) => n + ' ' + (n === 1 ? 'site uses' : 'sites use') + ' one central log',
  howToLog: 'How to turn logging on',
  howLog1: 'Open IIS Manager on the server.',
  howLog2: 'Select the missing site in the left list.',
  howLog3: 'Open Logging, choose daily log files, and click Enable.',

  capTitle: 'More lines were recorded than this answer carries.',
  capHint: 'Pick one site to see all its lines.',
  zeroNote: (n: number) => n + ' zero readings are not drawn.',

  emptyTitle: 'No IIS websites were found on this server.',
  emptyHint: 'Check What to record to confirm IIS log collection.',
  openRecord: 'Open What to record',
  switchedOff: 'The reading is switched off on this server. Turn it on under What to record.',
  notReadTitle: 'Not read in this range',
  notReadNone: (n: number) => 'IIS request logs: none of the ' + n + ' readings had it.',

  quick: 'Only slow-or-failing lines',
  quickHint: 'Shows requests, 5xx failures, 95th percentile time and requests over 5 s for the busiest website.',
  quickShowing: (site: string) => 'Showing: ' + site + ' (requests, server errors, slowest 5%, over 5 s)',
  usualLines: 'Usual lines',
  clear: 'Clear',

  doors: 'Ask an AI helper',
  needs: 'Needs:',
  needsText: 'An AI helper with Unravis connected.',
  returns: 'Returns:',
  returnsText: 'The same numbers as this screen.',
  window: 'Window:',
  copy: 'Copy',
  copied: 'Copied',
  oneSite: (title: string, id: string) => 'For ' + title + ' only, use id iisLog.' + id + '.',
  cli: 'unravis blackbox series --group iisLog',
  mcp: 'blackbox_get_series',
  code: 'unravis.blackbox_get_series',

  helpLabel: (what: string) => 'Help: ' + what,
  helpGroup: 'IIS is the Windows web server that runs websites. 5xx means the server answered with an error. Tab to a chart, then use the arrow keys to read each reading.',
  help5xx: "A 503 sent because the website's queue was full is logged in the HTTP.sys error log (HTTPERR). So this number can be lower than what visitors saw.",
  helpTime: "Each time is the log's time-taken column. It includes time spent sending the reply to a slow visitor. A line shows the top of a time bucket, so the real time is at most this.",
  helpFlags: 'A mark means this happened in that reading. No mark means it did not happen.',
  helpW3c: 'A log file for today starts fresh each day. Turn logging on in IIS Manager under Logging for that site.',
  helpCap: 'To read one site only in the AI helper, add its id to the group, for example iisLog.W3SVC1.',
  helpScale: 'The log scale makes small numbers easier to see. A zero cannot be drawn on it.',
  missingSites: 'missing sites',
  moreLinesHelp: 'more lines',

  // Timeline lanes (Investigation timeline, Choose lanes).
  lanesSite: 'Site',
  lanesAdd: 'Add to timeline',

  // What to record.
  recRow: 'IIS request logs (numbers only)',
  recRowText: 'Counts and times of web requests for each website.',
  recRowNeeds: 'Light on the server. The recorder account must read the IIS log folders.',
  recOn: (sec: number) => 'On. The recorder reads the logs about every ' + sec + ' seconds.',
  recOff: 'Off. Earlier recordings are kept; no new IIS log numbers are recorded.'
} as const;
