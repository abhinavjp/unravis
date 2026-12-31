import type { BatchOutcome, CaseApiError, CaseInfo, ImportRecord, ImportReport, SuppliedProblem, SuppliedSpec } from '../cases';
import { formatTimeRange } from '../time';
import type { LintEntry } from './copylint';
import { popupCopyEntries } from './importPopupCopy';

/**
 * Every fixed sentence on the import screen, and the small helpers that build the rest.
 * They live here, not in the components, so the copy lint and the tests can read them (roadmap 6.6 and 8.14).
 * Rule: say what was read and what is missing. Never name a cause, and never call imported rows proof.
 */

/** The notice that is always on screen. Verbatim from the importer wave plan (UI card); do not reword it here. */
export const GATING_BANNER = 'Parsers are built and tested on synthetic files only. Importing real client exports needs: the original export preserved, a content review before output is shared, client approval for any AI tool near case data, a DBA dry run (SQL files), Mongo access (MongoDB logs), and an agreed retention period.';

/** The checkbox that must be ticked for each import. The banner above is what gets sent as ackText (see ackTextFor). */
export const ACK_LABEL = 'I confirm this file meets the conditions in the notice above.';

/** The same confirmation when more than one file is chosen (CASES-03). */
export const ACK_LABEL_MANY = 'I confirm these files meet the conditions in the notice above.';

export const ackLabelFor = (files: number): string => (files > 1 ? ACK_LABEL_MANY : ACK_LABEL);

/** The only sentence shown after an erase (storage decision, "What the UI says, and only this"). */
export const ERASE_DONE = 'Case data deleted and its encryption key destroyed. Remaining fragments on disk are unreadable.';

/** The text sent as `ackText`: the exact notice the person acknowledged, so the case manifest records what they saw. */
export const ackTextFor = (): string => GATING_BANNER;

export const IMPORT_TEXT = {
  title: 'Import files',
  intro: 'Bring in files exported from your servers. They are read on this computer only and kept in an encrypted case.',
  closeLabel: 'Close import',
  noticeLabel: 'Notice',

  caseHeading: 'Case',
  noCases: 'No cases yet. Create one to import files into it.',
  loadingCases: 'Loading cases…',
  newCaseLabel: 'New case title',
  newCasePlaceholder: 'For example: Slow week',
  createCase: 'Create case',
  creating: 'Creating…',
  useCase: 'Use this case',
  inUse: 'In use',
  closedBadge: 'Closed',
  closeCase: 'Close case',
  closeNote: 'A closed case is erased 30 days after it was closed.',
  reopenCase: 'Reopen case',
  reopening: 'Reopening…',
  reloadCase: 'Reload',
  closedCase: 'This case is closed. Choose or create another case to import files.',
  eraseCase: 'Erase case',
  eraseWarning: 'Erasing deletes every import in this case and destroys its encryption key. Any live recording for it stops. This cannot be undone.',
  eraseConfirmButton: 'Erase this case',
  erasing: 'Erasing…',
  eraseCancel: 'Keep this case',
  titleMissing: 'Give the case a title first.',

  fileHeading: 'File',
  fileLabel: 'Choose a file',
  fileHelp: 'Text and CSV exports only. For a .zip, or for many files, use Many files at once below.',
  pickerLabel: 'File type',
  pickerTie: 'More than one file type fits this file. Choose the right one.',
  pickerPlaceholder: 'Choose a file type',
  pickerRefused: 'The file type was not found. If you know it, choose it to add the settings the owner gave you.',
  hostLabel: 'Host',
  hostNone: 'The file names its own hosts',
  // The name is read from the file, so the pick only stands in for a name the list does not hold (a sql-xe export may name none at all).
  hostNote: 'The computer is read from the log. Pick one from the list only if the name in the file is not in the list.',
  // For the kinds whose file carries no computer name (HTTPERR, Query Store, the app log importers): a pick is needed.
  hostPickNote: 'Pick the host this file came from. A host that is not in the host list is refused.',
  noHosts: 'The computer list is empty. Files that name a computer need it added first.',
  unknownHostBadge: 'needs a computer',

  previewHeading: 'Preview',
  previewing: 'Reading the file…',
  previewNote: 'Nothing is saved until you press Import file.',
  rowsRead: 'Rows read',
  rowsKept: 'Rows kept',
  rowsRejected: 'Rows rejected',
  timeCovered: 'Time covered',
  timeZoneRule: 'Time zone rule',
  noTimeCovered: 'No times were read',
  gapsHeading: 'Known gaps',
  noGaps: 'None recorded',
  reasonsHeading: 'Why rows were rejected',
  reasonsSample: 'These counts come from the first 100 rejected rows.',
  noRejected: 'No rows were rejected.',
  detailsHeading: 'Source details',
  detailLabels: { sourceVersion: 'Source version', threshold: 'Threshold', sampling: 'Row selection', timezoneRule: 'Time zone rule' },
  readOnlyNote: 'Imported rows are symptoms or correlations. They are never proof of a cause.',

  importButton: 'Import file',
  importing: 'Importing…',
  jobQueued: 'Waiting to start…',
  jobReading: 'Reading file…',
  jobFinishing: 'Finishing up…',
  jobCancel: 'Cancel',
  jobCancelling: 'Cancelling…',
  jobCancelNote: 'Cancelling stops the import. Nothing is kept.',
  jobResumed: 'An import you started is still running.',
  jobCloseNote: 'You can close this screen. The import keeps running while this page stays open.',
  blocked: {
    closed: 'This case is closed, so nothing can be imported into it.',
    busy: 'Working…',
    'no-preview': 'Choose a file and let the preview finish first.',
    stale: 'The file or its settings changed. A new preview is loading.',
    'unknown-host': 'This file needs a computer. Add it to the list, then try again.',
    // A file that named no computer gets its own entry (ImportPanel picks between them), so the two can be worded apart later.
    'unknown-host-none': 'This file needs a computer. Add it to the list, then try again.',
    nothing: 'The preview kept no rows, so there is nothing to import.',
    settings: 'A setting you typed is not valid. Fix it first.',
    ack: 'Tick the box to confirm the notice first.'
  },

  historyHeading: 'Imports in this case',
  noImports: 'Nothing imported yet.',
  historyColumns: { file: 'File', type: 'Type', host: 'Host', rows: 'Rows', rejected: 'Rejected', status: 'Status' },
  noHost: 'Not set',

  suppliedHeading: 'Settings the owner told you',
  suppliedIntro: 'Fill in only what the server owner told you. A blank box is not sent. The file is read again when you leave a box.',
  suppliedNotSet: 'Not set',
  suppliedNeedsFix: 'needs fixing',
  suppliedHistory: 'Settings',
  statusLabels: { ok: 'Imported', quarantined: 'Refused', duplicate: 'Duplicate' } as Record<string, string>,

  fileEmpty: 'This file is empty.',
  fileCancelled: 'The file was not read. Choose it again.',

  hostsHeading: 'Host list',
  hostsIntro: 'Name each server once. A file that names a host that is not on this list is refused.',
  hostsOpen: 'Edit host list',
  hostsClose: 'Hide host list',
  hostsLoading: 'Loading the host list…',
  hostsNone: 'No hosts yet.',
  hostAdd: 'Add host',
  hostRemove: 'Remove',
  hostSave: 'Save host list',
  hostSaving: 'Saving…',
  hostSaved: 'The host list was saved.',
  hostFields: { label: 'Label', aliases: 'Other names, separated by commas', role: 'Role', tz: 'Time zone', cores: 'Logical cores', runtime: 'Runtime' },
  hostRoleNone: 'Not set',
  hostRoles: { iis: 'IIS web server', sql: 'SQL Server', mongo: 'MongoDB', app: 'Application server' } as Record<string, string>,
  hostTzNote: 'A zone name such as Europe/London. Files with no zone of their own use it.',
  hostCoresBad: 'Logical cores must be a whole number from 1 to 1024.',
  hostLabelMissing: 'Every host needs a label.',

  timelineHeading: 'Timeline',
  timelineNote: 'Lines up the audit window on screen with the events imported into this case. Each line is a clue to look at, not an answer.',
  timelineBuild: 'Build timeline',
  timelineBuilding: 'Building the timeline…',
  timelineNoSource: 'Choose at least one source first, so the audit window is set.',

  collectHeading: 'What to collect next',
  collectNote: 'Logs that this case does not hold yet, best first. Each one is a file you can ask the server owner for.',
  collectLoading: 'Reading the list…',
  collectRetry: 'Try again',
  collectEmpty: 'Nothing more to suggest from these files.',
  collectWhy: 'What it shows',
  collectHow: 'How to get it',
  collectFileType: 'File type',
  collectOnHost: 'Host',

  exportHeading: 'Export this case',
  exportNote: 'Builds a file of what this case holds, with private values hidden. You see all of it before anything is saved.',
  exportPreview: 'Preview export',
  exportPreviewing: 'Building the preview…',
  exportCancel: 'Cancel',
  exportEmpty: 'This case holds no events, so there is nothing to export.',
  exportMasking: 'What is hidden',
  exportHash: 'SHA-256 of the JSON file',
  exportSave: 'Save files',
  exportSaving: 'Saving…',
  exportSaveNote: 'Saving downloads two files: the case as JSON, and its events as a spreadsheet file.',
  exportMismatch: 'A file did not match the SHA-256 the server sent, so nothing was saved. Preview it again.',
  exportChanged: 'The case changed after the preview, so nothing was saved. Preview it again.',
  exportShowFile: 'Show the JSON file content',
  exportEventsHeading: 'Events in the file'
} as const;

/** What each refusal reason means, in plain words. Reasons come from the importer enum and the case routes. */
export const REASON_TEXT: Record<string, string> = {
  'field-count': 'A row had the wrong number of fields.',
  'bad-time': 'A time value could not be read.',
  'needs-year': 'This log does not say which year it was written in. Go back and give the year.',
  'tz-unlabelled': 'A time had no time zone. Pick the host so its zone can be used.',
  'dst-ambiguous': 'A local time fell in a clock change and could mean two moments.',
  'dst-nonexistent': 'A local time fell in a clock change gap, so it never happened.',
  'bad-number': 'A number could not be read.',
  'line-too-long': 'A line was longer than the limit.',
  encoding: 'The text encoding could not be read.',
  'unknown-host': 'This file needs a computer. Add it to the list, then try again.',
  // Kept as its own key for a file that named no computer at all (screenReasonText picks between them).
  'unknown-host-none': 'This file needs a computer. Add it to the list, then try again.',
  'unscrubbed-column': 'The file has a column that may hold private text, so it was refused. Export it again without that column.',
  'unsupported-format': 'This file format is not supported.',
  'archive-extract-first': 'This is a compressed file. Extract it first, then choose the extracted file.',
  // Binary exports that are never read. Each one names the exact step that makes a file this app can read.
  'binary-blg': 'This is a binary performance log. Convert it with: relog file.blg -f csv -o file.csv. Then import the CSV as Windows performance counters.',
  'binary-etl': 'This is a Windows trace file. It is not read. Convert it with: tracerpt file.etl -of CSV. Or export it to text. Then choose that file.',
  'binary-nettrace': 'This is a dotnet-trace file. It is not read, and a Speedscope copy is not read either. Use the dotnet-counters CSV or JSON file for metrics.',
  'binary-evtx': 'This is a raw Windows event log. It is not read. Export the events as CSV, for example with Get-WinEvent and Export-Csv. Then choose the CSV.',
  'binary-bson': 'This is a binary MongoDB dump. It is not read. Export the data as JSON with mongoexport, or use the profiler export.',
  'binary-xel': 'This is a SQL Server extended events file. It is not read. Export its events to CSV or XML with sys.fn_xe_file_target_read_file. Then choose the export.',
  'binary-rdb': 'This is a Redis snapshot. It is never read. Use the SLOWLOG GET or INFO output saved from redis-cli instead.',
  'tz-mismatch': 'The time zone in the file does not match the host you picked.',
  'reject-fraction': 'Too many rows were rejected, so the whole file was refused.',
  limit: 'The file is over the size limit for its type.',
  'cap-exceeded': 'There is not enough room for this file. Erase a closed case and try again.',
  // 413 split: one file is too big, or the case itself is full. The server names the cap that was hit.
  'file-cap': 'This file is larger than one import allows. Split it or import a shorter period.',
  'case-cap': 'This case is full. Free space by removing older imports or archive it.',
  // 409 from every writer (import, workspace save, close case, discovery pull) while an import is running on the case.
  'case-import-running': 'An import is running on this case. Try again when it finishes.',
  'ack-required': 'Tick the box to confirm the notice before importing.',
  // A lost session during a batch: the Result column has no server message to show, so this stands in for it.
  no_session: 'The session ended. Open Unravis again from the link it printed when it started, or restart it.',
  'not-found': 'That case was not found.',
  'bad-case-id': 'That is not a valid case id.',
  unreachable: 'The server could not be reached. Try again.',
  unreadable: 'The server sent an answer that could not be read.',
  'cases-unavailable': 'Imported cases are not available in this session.',
  'cases-folder-missing': 'The folder that holds the cases is missing. Put it back, then try again.',
  'case-not-found': 'That case was not found. It may have been erased.',
  'case-closed': 'This case is closed, so nothing can be imported into it.',
  'case-changed': 'This case changed in another tab. The list now shows how it is.',
  // 500 from Reopen: the reopen was saved, but the case could not be opened straight after (same words as the server's own message).
  'reopened-not-opened': 'This case is open again, but it could not be loaded just now. Go back to All cases and open it from the list.',
  'archive-running': 'An archive is already running.',
  'cancel-archive-first': 'An archive is running. Cancel it first.',
  'case-erasing': 'This case is being erased.',
  'case-in-use': 'The case is in use. Close its other tabs, then try again.',
  'case-locked': 'This case has its own key. Enter it to open the case.',
  'wrong-case-key': 'The case key is not right: nothing changed. Try again.',
  throttled: 'Too many tries. Wait a little, then try again.',
  'untrusted-case': 'This case was made by an older version and cannot be opened.',
  'case-freeing': 'This case is being freed. Try again in a moment.',
  'case-already-made': 'This case was already made. Find it on the start screen.',
  'bad-request-id': 'The case could not be made safely. Try again.',
  'retry-not-found': 'That item is no longer on the list.',
  'bad-title': 'The title is empty, too long, or holds a control character.',
  'confirm-mismatch': 'The code typed does not match this case.',
  'ledger-not-stripped': 'The case was erased, but your ledger still points at it. Erase it again to finish.',
  'unknown-importer': 'That file type is not available.',
  'importer-required': 'Choose a file type before importing.',
  'request-too-large': 'The upload is larger than the limit.',
  'not-multipart': 'The upload was not sent as a file.',
  'bad-form': 'The upload could not be read.',
  'file-missing': 'No file was sent.',
  'import-failed': 'The import could not be completed. Nothing was kept.',
  'no-rows': 'No rows could be read from this file, so nothing was kept.',
  'duplicate-event': 'The file repeats an event this case already holds.',
  'invalid-event': 'A row of the file made an event that failed its checks, so the file was refused.',
  'store-error': 'The case could not be read or written. Try again.',
  timeout: 'The request took too long. Try again.',
  canceled: 'The request was cancelled.',
  'timeline-failed': 'The timeline could not be built. Try again.',
  'hosts-readonly': 'The host list cannot be saved in this session.',
  'hosts-error': 'The host list could not be read. Try again.',
  'hosts-not-saved': 'The host list could not be saved. The earlier list is unchanged.',
  'invalid-hosts': 'The host list was refused. Check for a repeated label or name, an unknown time zone, or a bad number.',
  'host-name-taken': 'Two computers in the list use the same name. Give one of them a different name, or keep just one.',
  'bad-supplied': 'A setting you typed is not one this file type accepts, or its value is not valid.',
  'ack-mismatch': 'The notice you confirmed is not the one this version shows. Reload the page and try again.',
  'ack-too-long': 'The confirmation text is too long.',
  'import-busy': 'Other imports are running. Try again in a moment.',
  'job-not-found': 'The server no longer has this import. Check the import history below to see if it was kept.',
  'bad-job-id': 'That is not a valid import id.',
  'bad-bucket': 'The step size for the lines was not usable. Zoom out and try again.',
  'bad-selector': 'A line could not be asked for. Reload the page and try again.',
  'too-many-series': 'Too many lines were asked for at once. Reload the page and try again.',
  'too-many-buckets': 'This window is too long to draw in small steps. Zoom out and try again.',
  'bad-episode': 'A stall period could not be read. Reload the page and try again.'
};

const GENERIC_ERROR = 'The server refused this request. Try again.';

/** Plain words for a reason, or null when the reason is not one this screen knows. */
export function reasonText(reason: string): string | null {
  // The server names the limit that was hit ("limit-bytes", "limit-rows", ...); every one reads the same here.
  if (reason.startsWith('limit-')) return REASON_TEXT.limit;
  return Object.prototype.hasOwnProperty.call(REASON_TEXT, reason) ? REASON_TEXT[reason] : null;
}

/**
 * The sentence for a refused request. A duplicate names the earlier import. A refused column is named by its header only.
 * The server's own message is shown only for a missing session, because that text is written for the screen.
 */
export function errorText(error: Pick<CaseApiError, 'status' | 'reason' | 'column' | 'importId' | 'message'>): string {
  if (error.reason === 'no_session' || (error.status === 401 && error.reason !== 'wrong-case-key')) return error.message !== '' ? error.message : REASON_TEXT.no_session;
  if (error.reason === 'duplicate') return error.importId ? 'This file was already imported (import #' + error.importId + ').' : 'This file was already imported.';
  const base = reasonText(error.reason) ?? GENERIC_ERROR;
  return error.column ? base + ' Column: ' + error.column + '.' : base;
}

/**
 * The sentence for a refused case export. A 409 from the confirm route means the case (or the scrub choice) is no longer what the
 * preview showed; the generic refusal text would hide that, so it gets its own words. Anything else uses errorText.
 */
export function exportErrorText(error: Pick<CaseApiError, 'status' | 'reason' | 'column' | 'importId' | 'message'>): string {
  if (error.status === 409 && error.reason !== 'duplicate') return IMPORT_TEXT.exportChanged;
  return errorText(error);
}

/**
 * The note under the host select for one importer. The self-naming importers (IIS W3C, IIS FREB and the sql-xe export) read the computer's
 * own name from the file, so their note says the pick only stands in for a name the list does not hold; a sql-xe export may name none, and
 * there the pick gives the file its name. Every other importer reads a file with no computer in it, so there the pick is the ask itself.
 */
export function hostNoteText(importer: string): string {
  return importer === 'iis-w3c' || importer === 'iis-freb' || importer === 'sql-xe' ? IMPORT_TEXT.hostNote : IMPORT_TEXT.hostPickNote;
}

/**
 * The sentence for a refusal shown on this screen. An unknown-host refusal calls out the computer name in the file, so it is only used when
 * the preview saw at least one computer name; a file that named no computer gets words that ask for a pick instead. `namedComputer` says what
 * the file's own preview saw (true keeps the words right when nothing has been read yet).
 */
export function screenErrorText(error: Pick<CaseApiError, 'status' | 'reason' | 'column' | 'importId' | 'message'>, namedComputer: boolean): string {
  if (error.reason === 'unknown-host' && !namedComputer) return errorText({ ...error, reason: 'unknown-host-none' });
  return errorText(error);
}

/** The line for one rejected-row reason, with the unknown-host rule of screenErrorText: the "not in your list" words need a name in the file. */
export function screenReasonText(reason: string, namedComputer: boolean): string | null {
  if (reason === 'unknown-host' && !namedComputer) return REASON_TEXT['unknown-host-none'];
  return reasonText(reason);
}

/**
 * The note that holds Import file back. For 'unknown-host' the file must have shown a computer name for the "not in your list" words to fit;
 * a file that named no computer gets the plain ask instead. Any other block code keeps its own wording.
 */
export function blockedNoteText(code: string, namedComputer: boolean): string {
  if (code === 'unknown-host' && !namedComputer) return IMPORT_TEXT.blocked['unknown-host-none'];
  return (IMPORT_TEXT.blocked as Record<string, string>)[code] ?? '';
}

/**
 * The line shown while a background import runs. `percent` is how much of the file has been read (null until the size is known).
 * The last byte read shows "Finishing up", so a number is never shown as 100 before the job is done.
 */
export function jobProgressText(jobState: string, percent: number | null): string {
  if (jobState === 'queued') return IMPORT_TEXT.jobQueued;
  if (percent === null) return IMPORT_TEXT.jobReading;
  if (percent >= 100) return IMPORT_TEXT.jobFinishing;
  return IMPORT_TEXT.jobReading + ' ' + Math.max(0, Math.floor(percent)) + '%';
}

/** True when a refusal means the file names a host the host list does not hold. */
export const isUnknownHost = (error: Pick<CaseApiError, 'reason'>): boolean => error.reason === 'unknown-host';

/** Friendly names for the importers in the plan. A name the screen does not know is shown as the server sent it. */
export const IMPORTER_LABELS: Record<string, string> = {
  'iis-w3c': 'IIS web log',
  'iis-httperr': 'HTTP.sys error log',
  'iis-freb': 'IIS failed request trace',
  'mongod-json': 'MongoDB server log',
  'win-counters': 'Windows performance counters',
  'win-events': 'Windows event log',
  'schedule-hangfire': 'Hangfire job schedule',
  'schedule-agent': 'SQL Server Agent job schedule',
  'schedule-quartz': 'Quartz.NET scheduler log',
  'sql-querystore': 'SQL Server Query Store export',
  appinsights: 'App Insights query',
  'sql-xe': 'SQL Server extended events',
  'sql-errorlog': 'SQL Server error log',
  'sql-pdh': 'SQL Server performance counters',
  'log4net-text': 'log4net text log',
  'log4net-xml': 'log4net XML log',
  'log4net-blocks': 'Application log (log4net text blocks)',
  'serilog-clef': 'Serilog JSON log',
  'serilog-text': 'Serilog text log',
  'nlog-text': 'NLog text log',
  'nginx-access': 'nginx access log',
  'apache-combined': 'Apache access log',
  'mel-console': 'ASP.NET Core console log',
  'mel-json': 'ASP.NET Core JSON log',
  'ancm-stdout': 'ASP.NET Core stdout log',
  'node-jsonl': 'Node Redis proxy log',
  'dotnet-counters': '.NET runtime counters',
  'win-procsnap': 'Process snapshots',
  'redis-slowlog': 'Redis slow command log',
  'redis-latency': 'Redis latency history',
  'redis-info': 'Redis INFO samples',
  'redis-log': 'Redis server log',
  'mongo-profile': 'MongoDB profiler export',
  'mongo-currentop': 'MongoDB current operations',
  'mongo-serverstatus': 'MongoDB serverStatus samples',
  'mongostat-json': 'mongostat samples',
  'linux-sadf': 'Linux sar samples',
  'linux-pidstat': 'Linux pidstat samples',
  'linux-vmstat': 'Linux vmstat samples',
  'win-live': 'Live recording of this computer'
};

/** One short line per importer saying what file it reads. A name the screen does not know has no help line. */
export const IMPORTER_HELP: Record<string, string> = {
  'iis-w3c': 'The W3C log file that IIS writes for each site.',
  'iis-httperr': 'The error log that HTTP.sys writes for requests IIS never saw.',
  'iis-freb': 'XML trace files such as fr000001.xml. IIS writes one for each request that matches a tracing rule.',
  'mongod-json': 'The JSON log file that the MongoDB server writes.',
  'win-counters': 'A CSV file of Windows counters saved by typeperf or relog.',
  'win-events': 'A CSV export of Windows event log entries.',
  'schedule-hangfire': 'A CSV export of the Hangfire recurring jobs.',
  'schedule-agent': 'A CSV export of the SQL Server Agent jobs and their schedules.',
  'schedule-quartz': 'A log4net text log of an app that runs Quartz.NET, with the scheduler lines in it.',
  'sql-querystore': 'A CSV or JSON export of the Query Store runtime statistics.',
  appinsights: 'A CSV or JSON result of an App Insights query.',
  'sql-xe': 'An XML or CSV export of the system_health session.',
  'sql-errorlog': 'The SQL Server error log file.',
  'sql-pdh': 'A CSV file of SQL Server counters saved by typeperf or relog.',
  'log4net-text': 'A text log written by log4net, with its layout pattern.',
  'log4net-xml': 'An XML log written by log4net.',
  'log4net-blocks': 'A text log where each entry is a few labelled lines (Logger name, Type, Server Time). It is usually in the logs folder of the app.',
  'serilog-clef': 'A JSON log written by Serilog, one event per line.',
  'serilog-text': 'A text log file written by Serilog.',
  'nlog-text': 'A text log written by NLog in its default pipe-separated layout.',
  'nginx-access': 'The nginx access log in its default combined format, with or without the request time at the end.',
  'apache-combined': 'The Apache access log in its common or combined format, with or without a time at the end.',
  'mel-console': 'Console output of an ASP.NET Core app, with time stamps.',
  'mel-json': 'JSON console output of an ASP.NET Core app, with time stamps.',
  'ancm-stdout': 'The stdout log file that IIS keeps for an ASP.NET Core app.',
  'node-jsonl': 'A JSON log written by the Node Redis proxy, one entry per line.',
  'dotnet-counters': 'A CSV or JSON file saved by dotnet-counters.',
  'win-procsnap': 'A CSV of process snapshots saved by the Get-Process steps.',
  'redis-slowlog': 'The output of SLOWLOG GET saved from redis-cli.',
  'redis-latency': 'The Redis latency log you saved with redis-cli.',
  'redis-info': 'INFO samples saved from redis-cli by the sample loop.',
  'redis-log': 'The log file that the Redis server writes.',
  'mongo-profile': 'The profiler collection saved by mongoexport.',
  'mongo-currentop': 'Current operation samples saved by the mongosh loop.',
  'mongo-serverstatus': 'serverStatus samples saved by the mongosh loop.',
  'mongostat-json': 'The JSON output of mongostat.',
  'linux-sadf': 'CPU and memory samples from the Linux sadf tool. Run it with the -d flag.',
  'linux-pidstat': 'Process CPU and memory samples from the Linux pidstat tool.',
  'linux-vmstat': 'CPU samples from the Linux vmstat tool. Run it with the -t flag.'
};

export const importerHelp = (name: string): string => (Object.prototype.hasOwnProperty.call(IMPORTER_HELP, name) ? IMPORTER_HELP[name] : '');

export const importerLabel = (name: string): string => (Object.prototype.hasOwnProperty.call(IMPORTER_LABELS, name) ? IMPORTER_LABELS[name] : name);

/** "12.4 MB" style size with binary units named plainly. */
export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB'];
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) { value /= 1024; unit++; }
  return (unit === 0 || value >= 100 ? Math.round(value) : Math.round(value * 10) / 10) + ' ' + units[unit];
}

/** The sentence for a file that is too big or empty, before anything is sent. */
export function sizeProblemText(problem: { kind: 'empty' } | { kind: 'too-big'; cap: number }, bytes: number): string {
  return problem.kind === 'empty' ? IMPORT_TEXT.fileEmpty : 'This file is ' + formatBytes(bytes) + '. The limit for this file type is ' + formatBytes(problem.cap) + '.';
}

/** "Looks like: IIS web log" */
export const detectedText = (importer: string): string => 'Looks like: ' + importerLabel(importer) + '.';

/** One line for a case in the list. */
export function caseStats(info: Pick<CaseInfo, 'imports' | 'bytes'>): string {
  return info.imports + (info.imports === 1 ? ' import, ' : ' imports, ') + formatBytes(info.bytes);
}

/** The prompt for the typed erase confirmation. The code is the first 8 characters of the case id. */
export const erasePrompt = (code: string): string => 'Type ' + code + ' to confirm.';

/** First and last time the file held, in UTC, or a plain line when none were read. */
export function coverageText(report: Pick<ImportReport, 'first' | 'last'>): string {
  if (!report.first || !report.last) return IMPORT_TEXT.noTimeCovered;
  return formatTimeRange(report.first, report.last, { zone: 'UTC', year: true });
}

/** The facts under "Source details" that the report holds, with labels. Empty facts are left out, never guessed. */
export function qualityDetails(quality: ImportReport['quality'] | undefined): { label: string; value: string }[] {
  if (!quality) return [];
  const keys = ['sourceVersion', 'threshold', 'sampling', 'timezoneRule'] as const;
  return keys.flatMap((key) => (quality[key] ? [{ label: IMPORT_TEXT.detailLabels[key], value: String(quality[key]) }] : []));
}

/* ------------------------------------------------------------------ settings the owner told you (card U3) */

/** Plain names for the supplied keys. A key the screen does not know is shown as the server sent it. */
export const SUPPLIED_LABELS: Record<string, string> = {
  slowms: 'Slow operation limit (ms)',
  'app-request-min-ms': 'Shortest request to count (ms)',
  pattern: 'log4net layout pattern',
  'log-time': 'Log times are in',
  'slowlog-log-slower-than': 'Slow command limit (microseconds)',
  'slowlog-max-len': 'Slow log length (entries)',
  'exported-at': 'Time the slow log was read',
  'latency-monitor-threshold': 'Latency monitor limit (ms)',
  year: 'Year the log was written',
  date: 'Day the samples were taken',
  pid: 'Process id',
  'date-order': 'Order of day and month in dates',
  'duration-unit': 'Unit of the trailing time field'
};

/** One short line per supplied key saying where the owner finds the value. */
export const SUPPLIED_HINTS: Record<string, string> = {
  slowms: 'The slowms value from the MongoDB profiler settings. Slower operations were logged.',
  'app-request-min-ms': 'The shortest request time, in milliseconds, that counts as an app request. Blank uses 1000.',
  pattern: 'The pattern line from the log4net config file.',
  'log-time': 'Choose UTC if the app wrote its times in UTC and the file does not say so.',
  'slowlog-log-slower-than': 'The slowlog-log-slower-than value from CONFIG GET.',
  'slowlog-max-len': 'The slowlog-max-len value from CONFIG GET.',
  'exported-at': 'When you ran SLOWLOG GET, for example 2001-02-03T04:05:06Z.',
  'latency-monitor-threshold': 'The latency-monitor-threshold value from CONFIG GET.',
  year: 'Redis log lines have no year. Type the year they were written.',
  date: 'mongostat rows hold a time of day only. Type the day, for example 2001-02-03.',
  pid: 'The process id that dotnet-counters was watching.',
  'date-order': 'Dates like 05/03/2001 are ambiguous. Choose which comes first. Blank reads them from the file.',
  'duration-unit': 'The number at the end of each line is a time. Say if the server wrote it in microseconds or in seconds. Blank skips it.'
};

/** Words shown for the fixed values of a key. A value with no entry is shown as sent. */
export const SUPPLIED_VALUE_LABELS: Record<string, Record<string, string>> = {
  'log-time': { utc: 'UTC' },
  'date-order': { mdy: 'Month first (05/03 is May 3)', dmy: 'Day first (05/03 is 5 March)' },
  'duration-unit': { microseconds: 'Microseconds', seconds: 'Seconds' }
};

const has = (table: object, key: string): boolean => Object.prototype.hasOwnProperty.call(table, key);

export const suppliedLabel = (key: string): string => (has(SUPPLIED_LABELS, key) ? SUPPLIED_LABELS[key] : key);
export const suppliedHint = (key: string): string => (has(SUPPLIED_HINTS, key) ? SUPPLIED_HINTS[key] : '');
export const suppliedValueLabel = (key: string, value: string): string => (has(SUPPLIED_VALUE_LABELS, key) && has(SUPPLIED_VALUE_LABELS[key], value) ? SUPPLIED_VALUE_LABELS[key][value] : value);

const plainNumber = (n: number): string => String(n);

/** What a number or text key accepts, as one short line under the box. Words for a fixed set are the options themselves. */
export function suppliedRangeText(spec: SuppliedSpec): string {
  if (spec.kind === 'number') return (spec.integer ? 'A whole number' : 'A number') + ' from ' + plainNumber(spec.min) + ' to ' + plainNumber(spec.max) + '.';
  if (spec.kind === 'text') return 'Up to ' + spec.maxLen + ' bytes of plain text.';
  return '';
}

/** The sentence under a box whose value the screen will not send. */
export function suppliedProblemText(problem: SuppliedProblem, spec: SuppliedSpec): string {
  switch (problem) {
    case 'not-a-number': return 'Type a plain number, such as 250.';
    case 'not-whole': return 'Use a whole number, with no decimal point.';
    case 'too-low': return 'The smallest value is ' + (spec.kind === 'number' ? plainNumber(spec.min) : '0') + '.';
    case 'too-high': return 'The largest value is ' + (spec.kind === 'number' ? plainNumber(spec.max) : '0') + '.';
    case 'not-in-set': return 'Choose one of the listed values.';
    case 'too-long': return 'This is too long. The limit is ' + (spec.kind === 'text' ? spec.maxLen : 0) + ' bytes.';
    default: return 'Remove line breaks and other hidden characters.';
  }
}

/** The end of the group's summary line: how many settings are set, or that one needs fixing. */
export const suppliedSummaryNote = (set: number, problems: number): string =>
  problems > 0 ? ' (' + IMPORT_TEXT.suppliedNeedsFix + ')' : set > 0 ? ' (' + set + ' set)' : '';

/** The settings kept with an import, as label and value pairs in key order, for the imported-file list. */
export function suppliedPairs(supplied: Record<string, string> | undefined): { key: string; label: string; value: string }[] {
  return Object.keys(supplied ?? {}).sort().map((key) => ({ key, label: suppliedLabel(key), value: suppliedValueLabel(key, (supplied ?? {})[key]) }));
}

/** The line shown after a successful import. */
export function importedText(record: Pick<ImportRecord, 'id' | 'rows' | 'rejected' | 'fileName'>): string {
  return 'Imported ' + record.rows + ' rows from ' + record.fileName + '. ' + record.rejected + ' rejected. This is import #' + record.id + '.';
}

export const statusLabel = (status: string): string => IMPORT_TEXT.statusLabels[status] ?? status;

/** The line shown after both case export files were saved. */
export const caseExportSavedText = (jsonSha256: string): string => 'Saved two files. SHA-256 of the JSON file: ' + jsonSha256;

/** The word for a host role, or the role as sent when it is not one the screen knows. */
export const hostRoleLabel = (role: string): string => (Object.prototype.hasOwnProperty.call(IMPORT_TEXT.hostRoles, role) ? IMPORT_TEXT.hostRoles[role] : role);

/* ------------------------------------------------------------------ many files at once */

/** The words of the "Many files at once" part of the import drawer: the list, the result of each file, and the summary. */
export const BATCH_TEXT = {
  heading: 'Many files at once',
  intro: 'Choose several files, a folder, or a .zip of logs. You can also drag and drop them here. Unravis suggests what each one is. Files go in one after the other, and a file that fails does not stop the rest.',
  listHelp: 'Change the type if it is wrong, or choose “Don’t use this file”. Nothing is kept until you tick the box and press Import.',
  zipReading: 'Opening the zip…',
  zipEmpty: 'This zip holds no files.',
  zipNotZip: 'This does not look like a zip file, so it was left out.',
  zipDamaged: 'This zip is damaged, or is one that Unravis cannot open. It was left out.',
  zipTooBig: 'The files in this zip are too big to open here. Extract it and choose the files.',
  zipTruncated: 'The zip holds more than 1000 files. Only the first 1000 were listed.',
  colResult: 'Result',
  waiting: 'Waiting',
  sending: 'Importing…',
  used: 'Used',
  partly: 'Partly used',
  rejected: 'Rejected',
  tryAgain: 'Try again',
  importNone: 'Import files',
  importing: 'Importing…',
  stop: 'Stop after this file',
  stopping: 'Stopping…',
  stopped: 'Stopped. The files that were not started are still on the list.',
  ackFirst: 'Tick the box to confirm the notice, then import.',
  ack: 'I confirm these files meet the conditions in the notice above.',
  noCase: 'Choose a case first.',
  supported: 'Text and CSV exports. A .zip of them is opened here.'
} as const;

export const batchImportText = (count: number): string => (count > 0 ? 'Import ' + count + (count === 1 ? ' file' : ' files') : BATCH_TEXT.importNone);

export const batchHostWarnText = (count: number): string =>
  count + (count === 1 ? ' file needs' : ' files need') + ' a computer named. Pick one in the list. Without it the file is rejected.';

export const batchProgressText = (index: number, total: number): string => 'Importing file ' + index + ' of ' + total + '…';

export const zipSkippedText = (count: number): string => (count === 1 ? '1 file in the zip could not be opened and was left out.' : count + ' files in the zip could not be opened and were left out.');

export const verdictLabel = (verdict: BatchOutcome['verdict']): string => BATCH_TEXT[verdict];

/** "Finished: 3 used, 1 partly used, 1 rejected." Only the parts that are not zero. */
export function batchSummaryText(tally: Record<BatchOutcome['verdict'], number>): string {
  const parts: string[] = [];
  if (tally.used > 0) parts.push(tally.used + ' used');
  if (tally.partly > 0) parts.push(tally.partly + ' partly used');
  if (tally.rejected > 0) parts.push(tally.rejected + ' rejected');
  return parts.length === 0 ? '' : 'Finished: ' + parts.join(', ') + '.';
}

const rowsWord = (count: number): string => count + (count === 1 ? ' row' : ' rows');

/** The plain reason shown with a file's verdict. */
export function batchReasonText(outcome: Pick<BatchOutcome, 'verdict' | 'reason' | 'rowReason' | 'rows' | 'rejected' | 'importId' | 'column'>): string {
  if (outcome.verdict === 'used') return 'Kept ' + rowsWord(outcome.rows) + '.';
  if (outcome.verdict === 'partly') {
    const why = outcome.rowReason ? reasonText(outcome.rowReason) : null;
    return 'Kept ' + rowsWord(outcome.rows) + '. ' + rowsWord(outcome.rejected) + (outcome.rejected === 1 ? ' was' : ' were') + ' left out.' + (why ? ' ' + why : '');
  }
  return errorText({ status: 0, reason: outcome.reason, column: outcome.column, importId: outcome.importId, message: '' });
}

/**
 * Every fixed sentence, plus one sample of each built sentence, for the copy lint. A new string added above must reach this list
 * (the test checks that every string in IMPORT_TEXT and REASON_TEXT is linted).
 */
// GATING_BANNER and ERASE_DONE are mandated word for word (plan card and storage decision), so tests check their exact text instead of linting reading grade.
export function importCopyEntries(): LintEntry[] {
  const entries: LintEntry[] = [
    { id: 'import.ack', text: ACK_LABEL },
    { id: 'import.sample.detected', text: detectedText('iis-w3c') },
    { id: 'import.sample.caseStats', text: caseStats({ imports: 2, bytes: 4096 }) },
    { id: 'import.sample.erasePrompt', text: erasePrompt('abcd2345') },
    { id: 'import.sample.size', text: sizeProblemText({ kind: 'too-big', cap: 64 * 1024 * 1024 }, 200 * 1024 * 1024) },
    { id: 'import.sample.imported', text: importedText({ id: 3, rows: 120, rejected: 2, fileName: 'web-a.log' }) },
    { id: 'import.sample.duplicate', text: errorText({ status: 409, reason: 'duplicate', importId: 3, message: '' }) },
    { id: 'import.sample.column', text: errorText({ status: 422, reason: 'unscrubbed-column', column: 'sql_text', message: '' }) },
    { id: 'import.sample.generic', text: errorText({ status: 500, reason: '', message: '' }) },
    { id: 'import.sample.limit', text: errorText({ status: 413, reason: 'limit-bytes', message: '' }) },
    { id: 'import.sample.caseExportSaved', text: caseExportSavedText('0'.repeat(64)) },
    { id: 'import.sample.progress.queued', text: jobProgressText('queued', null) },
    { id: 'import.sample.progress.unknown', text: jobProgressText('running', null) },
    { id: 'import.sample.progress.percent', text: jobProgressText('running', 40) },
    { id: 'import.sample.progress.last', text: jobProgressText('running', 100) },
    { id: 'import.sample.batch.import', text: batchImportText(3) },
    { id: 'import.sample.batch.import1', text: batchImportText(1) },
    { id: 'import.sample.batch.host', text: batchHostWarnText(2) },
    { id: 'import.sample.batch.host1', text: batchHostWarnText(1) },
    { id: 'import.sample.batch.progress', text: batchProgressText(2, 5) },
    { id: 'import.sample.batch.zip', text: zipSkippedText(2) },
    { id: 'import.sample.batch.summary', text: batchSummaryText({ used: 3, partly: 1, rejected: 2 }) },
    { id: 'import.sample.batch.used', text: batchReasonText({ verdict: 'used', reason: '', rowReason: '', rows: 120, rejected: 0 }) },
    { id: 'import.sample.batch.partly', text: batchReasonText({ verdict: 'partly', reason: '', rowReason: 'bad-time', rows: 118, rejected: 2 }) },
    { id: 'import.sample.batch.partly1', text: batchReasonText({ verdict: 'partly', reason: '', rowReason: '', rows: 1, rejected: 1 }) },
    { id: 'import.sample.batch.rejected', text: batchReasonText({ verdict: 'rejected', reason: 'unknown-host', rowReason: '', rows: 0, rejected: 0 }) },
    { id: 'import.sample.batch.duplicate', text: batchReasonText({ verdict: 'rejected', reason: 'duplicate', rowReason: '', rows: 0, rejected: 0, importId: 4 }) }
  ];
  const walk = (prefix: string, value: unknown) => {
    if (typeof value === 'string') entries.push({ id: prefix, text: value });
    else if (value && typeof value === 'object') for (const [key, inner] of Object.entries(value)) walk(prefix + '.' + key, inner);
  };
  walk('import.text', IMPORT_TEXT);
  walk('import.batch', BATCH_TEXT);
  walk('import.reason', REASON_TEXT);
  walk('import.importer', IMPORTER_LABELS);
  walk('import.help', IMPORTER_HELP);
  walk('import.supplied.label', SUPPLIED_LABELS);
  walk('import.supplied.hint', SUPPLIED_HINTS);
  walk('import.supplied.value', SUPPLIED_VALUE_LABELS);
  const number: SuppliedSpec = { key: 'x', kind: 'number', min: 0, max: 600000, integer: true };
  const text: SuppliedSpec = { key: 'y', kind: 'text', maxLen: 64 };
  entries.push({ id: 'import.sample.supplied.range', text: suppliedRangeText(number) }, { id: 'import.sample.supplied.text', text: suppliedRangeText(text) });
  for (const problem of ['not-a-number', 'not-whole', 'too-low', 'too-high', 'not-in-set', 'too-long', 'bad-characters'] as const) {
    entries.push({ id: 'import.sample.supplied.' + problem, text: suppliedProblemText(problem, problem === 'too-long' ? text : number) });
  }
  entries.push(...popupCopyEntries());
  return entries;
}
