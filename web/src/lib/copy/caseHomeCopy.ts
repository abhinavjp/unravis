import type { LintEntry } from './copylint';
import { REASON_TEXT } from './importCopy';

/**
 * Words for the case home page: one page per case that holds its story, its theories, its health checks, the analysis and its files.
 * The story lists only what the case has saved, in the order it happened.
 */
export const CASE_HOME_TEXT = {
  heading: 'Your case',
  intro: 'Everything about this case is here. See what happened, your theories, the health checks, the analysis and the files.',
  back: 'All cases',
  backLabel: 'All cases: back to the start screen',
  navButton: 'This case',
  navLabel: 'Back to the home page of this case',
  loading: 'Opening the case…',
  gone: 'This case could not be found. It may have been erased.',
  failed: 'The case could not be opened. Try again.',
  retry: 'Try again',
  created: 'Started',
  filesCount: 'Files',
  jumpLabel: 'Jump to',
  theoriesCount: 'Theories',
  checksCount: 'Health checks',
  untrusted: 'This case came from another place, so it is read-only here.',
  preparing: 'Preparing this case so its charts open quickly. This can take a few minutes for a large case.',
  preparingStalled: 'Unravis could not check whether this case has finished preparing. Its charts still work, but may open slowly until it has. Reload this page to check again.',
  closedNote: 'This case is closed. You can read it, but nothing can be added.',
  closeButton: 'Close this case',
  closing: 'Closing…',
  closeHint: 'Closing keeps the case to read, but nothing can be added. A closed case is erased 30 days after it was closed, unless you reopen it.',
  reopenButton: 'Reopen this case',
  reopening: 'Reopening…',
  reopenHint: 'Reopening makes the case open again, so you can add to it. Nothing starts until you start it.',
  changedElsewhere: 'This case changed in another tab.',
  reload: 'Reload',

  retryHeading: 'Needs another try',
  retryIntro: 'These did not go through. The case is kept as it is. Try each one again when you are ready.',
  retryCount: 'Needs another try',
  retryClosed: 'This case is closed. Reopen it to try again.',
  retryButton: 'Try again',
  retrying: 'Trying…',
  retryAddFile: 'Add the file again',
  retryAddFileNote: 'The case does not keep a copy of a file it refused, so you choose the file once more.',
  retryWhyFallback: 'It did not go through.',
  retryDrop: 'Remove from list',
  retryInPage: 'This one needs details only the wizard holds. Remove it, then add it again from Connections or Add data.',
  retryFailed: 'It did not go through again. It stays on the list.',
  retryEnvironments: 'Environments not saved',
  retryTag: 'Source not saved',
  retryAuditSource: 'Not added to analysis',
  retryImport: 'Import failed',
  retryOther: 'Needs another try',

  analysisHeading: 'Analysis',
  analysisText: 'Open the charts and the ranked list of operations for this case.',
  analysisButton: 'Open the analysis',
  analysisHint: 'Nearby activity, in the slowest list, shows one call beside what SQL, Mongo, Redis and IIS did.',

  storyHeading: 'Story so far',
  storyIntro: 'One list, oldest first. It shows only what this case has saved.',
  storyNone: 'Nothing has happened in this case yet. Add files or run a health check and it will show here.',
  storyGap: 'Analysis runs and connection tests are not saved in the case yet, so they are not in this list. Health checks stand in for them.',

  theoriesHeading: 'Theories',
  theoriesIntro: 'What you think may have happened. Each theory stays in this case and is tested against the evidence.',
  theoriesNone: 'No theories in this case yet. Write the first one when you have a guess to test.',
  theoriesOpen: 'Open the Ledger',
  theoriesAdd: 'Add a theory',
  theoriesFailed: 'The theories could not be read. Try again.',
  copyHeading: 'Earlier theories found',
  copyText: 'Theories written before cases kept their own are still saved on this computer. You can copy them into this case once.',
  copyButton: 'Copy them into this case',
  copying: 'Copying…',
  copyDone: 'Copied. They are now part of this case.',
  copyFailed: 'The earlier theories could not be copied. Try again.',

  healthHeading: 'Health checks',
  healthText: 'Read-only looks at the SQL Server or MongoDB your logs depend on.',

  filesHeading: 'Files',
  filesNone: 'No files have been added to this case yet.',
  filesAdd: 'Add files',
  filesRows: 'rows',
  filesSkipped: 'skipped',

  kindCase: 'Case',
  kindFile: 'File',
  kindHealth: 'Health check',
  kindTheory: 'Theory',

  eventCase: 'Case started',
  eventClosed: 'Case closed',
  eventReopened: 'Case reopened',
  eventFile: 'File added',
  eventFileKept: 'File read, not kept',
  eventHealthSql: 'Health check on SQL Server',
  eventHealthMongo: 'Health check on MongoDB',
  eventTheoryAdded: 'Theory added',
  eventTheoryChanged: 'Theory updated'
} as const;

/** The sentence a closed case shows about its erase date. `when` is the formatted time. */
export const closedEraseText = (when: string): string => 'It will be erased on ' + when + ' unless you reopen it. Save a case file to keep it.';

/** "1,204 rows from IIS log, 3 skipped." */
export function fileDetail(fileName: string, rows: number, source: string, skipped: number): string {
  const head = `${fileName || 'A file'}: ${rows} ${rows === 1 ? 'row' : 'rows'}${source ? ' from ' + source : ''}`;
  return skipped > 0 ? `${head}, ${skipped} skipped.` : head + '.';
}

/** Why an item of the list did not go through, in plain words. An import names its reason from the import list; any other item says only that it did not go through. */
export function retryWhyText(item: { kind: string; reason: string }): string {
  if (item.kind === 'import' && item.reason !== '') return REASON_TEXT[item.reason] ?? CASE_HOME_TEXT.retryWhyFallback;
  return '';
}

/** The sticker for one item of the list. "Not added to analysis" and "import failed" stay different words (C19). */
export function retryKindLabel(kind: string): string {
  switch (kind) {
    case 'environments': return CASE_HOME_TEXT.retryEnvironments;
    case 'tag': return CASE_HOME_TEXT.retryTag;
    case 'audit-source': return CASE_HOME_TEXT.retryAuditSource;
    case 'import': return CASE_HOME_TEXT.retryImport;
    default: return CASE_HOME_TEXT.retryOther;
  }
}

export function theoryChangedDetail(stateText: string): string {
  return `Now marked: ${stateText}.`;
}

export const caseHomeCopyEntries = (): LintEntry[] => [
  ...Object.entries(CASE_HOME_TEXT).map(([id, text]) => ({ id: 'caseHome.' + id, text })),
  { id: 'caseHome.sample.erase', text: closedEraseText('19 Nov 2026 10:00 GMT+1') },
  { id: 'caseHome.sample.file', text: fileDetail('web-2026-10-24.log', 1204, 'IIS log', 3) },
  { id: 'caseHome.sample.theory', text: theoryChangedDetail('Supported by correlation') }
];
