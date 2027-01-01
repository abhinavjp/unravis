// Words of the "Top statements" panel and the deadlock marks in Open charts (BL-1004 REQ-040 to REQ-045). The same words as the
// command line (internal/clicore/cmdtree/blackbox_reads.go). A statement is only ever its code and its numbers, never its text.
export const SQL_TOP_TEXT = {
  title: 'Top statements',
  intro: 'The statements that used the most SQL Server time in this range, CPU time in this range first.',
  statement: 'Statement',
  statementHelp: "SQL Server's short code for this kind of statement. It is not the statement's text.",
  cpu: 'CPU time', total: 'Total time', reads: 'Disk reads', runs: 'Times run', plans: 'Plans seen', newPlan: 'New plan',
  newPlanSeen: 'New plan seen',
  newPlanHelp: 'A plan for this statement was seen that was not there earlier in this range.',
  none: 'No statement was heavy in this range. SQL Server was read.',
  notRecorded: 'SQL statements are not recorded for this range. Open status (the SQL card) says why, for example the Deep setting is off or the SQL reader is not running.',
  partly: 'Part of this range has no SQL statements recorded.',
  cut: 'Some readings were cut, so these totals are lower than the real ones.',
  joined: 'This range was read in parts. A statement that was not among the heaviest 20 of a part is missing that part\'s figures.',
  noText: 'Statement text is never shown; procedure and function names are not recorded yet.',
  deadlocks: 'Deadlocks',
  deadlockRows: (exact: number, seen: number) => exact + ' with an exact time, ' + (seen > 0 ? 'about ' : '') + seen + ' counted by SQL Server in a reading (time approximate). What happened lists them.',
  deadlockNone: 'No deadlock in this range. SQL Server was read.',
  deadlockCounterOnly: "No deadlock counted in this range; only SQL Server's counter is read on this setting, so exact times are not recorded.",
  deadlockNotRecorded: 'Deadlocks are not recorded for this range.',
  deadlockPartly: 'Part of this range has no deadlock readings.',
  deadlockNewest: (shown: number, total: number) => 'Showing the newest ' + shown + ' of ' + total + ' deadlocks.',
  deadlockSome: (shown: number, total: number) => 'Showing ' + shown + ' of ' + total + ' deadlocks.',
  markTitle: 'Deadlock',
  markSeenTitle: 'Deadlock counted',
  markDetail: 'A deadlock happened here: SQL Server stopped one of two sessions that were waiting on each other.',
  markSeenDetail: 'SQL Server counted a deadlock in this reading (time is approximate).',
  /** BL-1004 D-2: a counter marker that says roughly how many deadlocks it stands for, beyond those with an exact time. */
  markSeenDetailAbout: (n: number) => 'SQL Server counted about ' + n + (n === 1 ? ' deadlock' : ' deadlocks') + ' in this reading with no exact time (time is approximate).',
  lane: 'Deadlocks'
};
