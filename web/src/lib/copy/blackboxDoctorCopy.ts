import type { LintEntry } from './copylint';

/**
 * Words for the Blackbox "Check this PC" screen (the doctor), inside the status pop-up. Approved prototype: docs/prototypes/blackbox-doctor-journey.
 * Every message says what happened, why, and what to do. The sentences of the checks themselves come from the recorder (its closed list).
 */
export const DOC = {
  /** Entry points (six places in the prototype; the status pop-up has these four). */
  checkPc: 'Check this PC',
  findWhy: 'Find out why',
  notSureRecorder: 'Not sure why it stopped? Check this PC',
  notSureSql: 'Not sure why? Check this PC',
  screenTitle: 'Check this PC',

  /** The check is running. */
  runningTitle: 'Checking this PC',
  runningSub: (host: string) => `Asking the recorder program on ${host}. Usually a few seconds, at most 15.`,
  runningSlow: 'Taking longer than usual.',
  runningLooking: (list: string) => `Looking at: ${list}.`,
  runningReadOnly: 'Reading only. Nothing on this PC is changed. If you go back, the check just stops.',
  seconds: (n: number) => `${n} s`,

  /** The check itself could not be done (not a verdict on the recorder). */
  failedTitle: 'The check could not be done',
  failedAbout: 'This is about the check, not about your recorder.',
  failedNothing: 'Nothing was checked, so nothing here says your recorder is fine or broken.',
  failedRetry: 'Try again',
  failedOpenRecorder: 'Open the recorder card',
  failedKeep: 'Could not re-check just now. This list is from the last check.',
  failedStepsFromLast: 'Your steps from the last check',
  fail: {
    unavailable: { say: 'The check is not available in this build.', next: 'Check that unravis-blackbox is next to this program, then try again.' },
    unsupported: { say: 'The Blackbox on this PC is too old to run the check.', next: 'Update it from the Blackbox screen.' },
    blocked: { say: 'The Blackbox program on this PC could not be verified, so the check was not run.', next: 'Reinstall the Blackbox from the Blackbox screen.' },
    timeout: { say: 'The check did not finish in time.', next: 'Wait a minute and try again. If it keeps happening, let Unravis run the full check with Windows approval.' },
    unreadable: { say: 'The check did not answer in a form this app understands.', next: 'Update the Blackbox on this PC from the Blackbox screen and try again.' },
    rate: { say: 'Too many tries in a minute.', next: 'Wait a minute and try again.' },
    network: { say: 'Unravis could not be reached, so the check did not run.', next: 'Check that Unravis is still running on this PC, then try again.' },
    session: { say: 'This page lost its link to Unravis.', next: 'Open Unravis again from the link it printed when it started.' },
    other: { say: 'The check could not be done.', next: 'Try again in a minute. If it keeps happening, let Unravis run the full check with Windows approval.' }
  },

  /** The verdict headline. */
  titleFixed: 'Fixed. Nothing wrong found on this PC',
  titleFixedPartial: 'Fixed. Everything that could be checked is fine',
  titleClean: 'Nothing wrong found on this PC',
  titleCleanSkipped: 'No problems found in what could be checked',
  titleWarn: 'The recorder is working. One thing to know.',
  subFine: (n: number) => `${n} checks fine.`,
  subSkipped: (n: number) => ` ${n} could not run without administrator rights.`,
  subWarnSkipped: (n: number) => `${n} checks could not run without administrator rights.`,
  subSteps: (n: number) => `${n} things need fixing. Do them in this order.`,
  subAlsoStops: (list: string) => `This also stops: ${list}.`,
  subSame1: 'Nothing changed since the last check. If a step reported an error, read it first.',
  subSame3: 'Still the same after three checks. That happens. Checking again changes nothing on your PC.',
  done: 'Done',
  continueSql: 'Back to SQL Server',
  checkNow: 'Check now',
  checkedJust: 'Checked just now',
  checkedAt: 'Checked',
  checkedOn: 'on',
  thisPc: '(this PC)',
  checkNumber: (n: number) => `check ${n}`,
  doneSince: 'Done since the last check:',
  checking: 'Checking...',
  checkingSlow: 'Checking, taking longer than usual...',
  autoNote: 'Re-checks by itself every 10 s while this is open.',
  autoPaused: 'Not re-checking while this tab is hidden.',
  autoBackoff: 'Too many checks in a minute. Re-checking slower for a short while.',
  stale: (min: number) => `This result is ${min} minutes old. The PC may have changed.`,
  partialBanner: (what: string) => `${what} ran and made its change, but the check still finds a problem. Nothing was undone. The steps below are updated.`,
  warnTitle: (what: string) => `${what}: a warning, not a problem`,
  warnNote: 'You do not have to do anything. The recorder works and nothing is blocked.',

  /** The steps. */
  nextHeading: 'Do this next',
  nextHeadingThen: 'Then',
  nextSub: 'Unravis does each step for you after Windows approves it, then checks the result by itself.',
  sqlHeading: 'SQL recording',
  sqlLeft: (left: number, n: number) => `${left} of ${n} left. This list ticks itself when the check sees a step done.`,
  thenCount: (n: number) => `${n} step${n === 1 ? '' : 's'}`,
  thenLeft: (n: number) => `${n} to do`,
  later: (i: number, prev: number) => `Step ${i}. Do this after step ${prev}.`,
  stepDone: 'Done. The check saw it.',
  stepOutput: 'Done.',

  /** Consent block. */
  consentPc: 'Unravis will ask Windows for your approval, then do this for you and check the result by itself.',
  runIt: 'Ask Windows, then run it',
  askAgain: 'Ask again',
  tryAgain: 'Try again',
  copyHeading: "Can't run it here? Copy the command",
  copyAdminHow: 'Right-click the Start button, then choose Windows PowerShell (Admin) or Terminal (Admin). Windows asks you to approve it.',
  copy: 'Copy',
  copied: 'Copied',
  copyLabel: (text: string) => `Copy command: ${text}`,
  copyByHand: 'Select the text below and copy it by hand.',
  /** What a screen reader hears after Copy: the prototype's two announcements. */
  copiedSay: 'Copied.',
  copyFailed: 'Could not copy. The text is selected. Copy it by hand.',
  whenItWorked: 'When it worked:',
  noPressNeeded: 'Unravis checks by itself, so you do not need to press anything.',
  notYet: 'Unravis cannot do this step for you in this version yet. Use the command below on this PC. Unravis then checks the result by itself.',
  manualWhere: { admin: 'Windows PowerShell, Run as administrator', ssms: 'SQL Server Management Studio, on the SQL Server', cm: 'SQL Server Configuration Manager' },

  /** Waiting for the Windows box. The server gives Windows 3 minutes. */
  waitLead: 'Waiting for Windows approval',
  waitText: 'Windows is asking for your approval. Choose Yes in the Windows box on this PC. Nothing changes until you do. If nobody answers in 3 minutes, nothing changes.',
  waitCounter: (time: string) => `Waiting ${time}`,
  waitCancel: 'Cancel',
  waitCancelled: 'You stopped waiting. If you still choose Yes in the Windows box, the change happens anyway. This screen then checks and shows the result.',
  waitRunning: 'Windows approved. Running the change...',
  waitVerify: 'Done. Checking the result...',

  /** What happened when the change ran. The recorder's own sentence is shown first when it gave one. */
  out: {
    done: 'Done. Unravis is checking the result by itself.',
    cancelled: 'You did not approve it, so nothing ran and nothing changed.',
    cancelledNext: 'Press the button again and choose Yes when Windows asks.',
    notPermitted: 'Windows cannot ask for approval here. This account is not an administrator, so Unravis cannot make this change. Nothing changed.',
    notPermittedNext: 'Ask an administrator to sign in, or give them the command below.',
    failed: 'The change did not work. Nothing was left half done.',
    failedNext: 'Press Try again. If it fails again, use the command below.',
    timedOut: 'The change did not finish in time. It may or may not have happened. The check below shows which.',
    timedOutNext: 'Press Check now to find out before you try again.',
    refused: 'Windows ran it, but the change was refused (for example by security software). Nothing changed.',
    refusedNext: 'Or open the copy option below.',
    busy: 'Another change to the Blackbox on this PC is still running. Nothing was started.',
    busyNext: 'Let it finish, then press the button again.',
    network: 'Unravis could not be reached. It is not known if the change ran.',
    networkNext: 'Check that Unravis is still running, then press Check now.',
    session: 'This page lost its link to Unravis. It is not known if the change ran.',
    sessionNext: 'Open Unravis again from the link it printed when it started.',
    stopped: 'You stopped waiting. Nothing is known about the change yet.',
    stoppedNext: 'The check below shows if it happened.',
    partial: 'The change was made, but the check still finds a problem. Nothing was undone.',
    partialNext: 'The steps below are updated. Do the next one.'
  },
  checkNowAfter: 'Check now',

  /** The SQL port step. */
  portTitle: 'Tell the recorder which port SQL Server uses',
  portDoes: 'It saves this one number in the recorder\u2019s settings. It does not touch SQL Server.',
  portLabelFound: (port: number) => `Found ${port} (read from this PC)`,
  portLabelOther: (port: number) => `Port to use (Unravis found ${port} on this PC)`,
  portLabelNone: 'SQL Server port',
  portDifferent: 'Use a different port',
  portUseFound: (port: number) => `Use the one found (${port})`,
  portNone: 'Unravis could not read the port from this PC, so type it. It is the TCP port number of your SQL Server, such as 1433 or 1655. Not sure? Ask whoever runs SQL Server.',
  portBad: 'A port is a number from 1 to 65535.',
  portNeed: 'Type a port from 1 to 65535 first.',
  portReading: 'Reading the port from this PC...',
  portNotListening: 'SQL Server is set to this port, but nothing answers on it right now. Start SQL Server, then use this port.',

  /** The SQL grant step: copy only, never run by Unravis. */
  grantTitle: 'Run the grant in SQL Server Management Studio',
  grantWho: 'This step is for whoever looks after your SQL Server (your IT person). It lets the recorder read SQL performance numbers. Until it is done, SQL is not recorded; everything else is.',
  grantOpen: 'Open a new query window on the SQL Server, paste the script, run it.',
  grantWorked: 'SSMS says Commands completed successfully. It is safe to run twice. Your data is not changed.',
  grantCannot: 'Unravis cannot run this one for you. The Blackbox only prints it and never signs in to SQL Server as an administrator. A SQL administrator runs it, or you do in SSMS.',
  grantCopyNote: 'Copy a note for the SQL administrator',
  grantCopiedNote: 'Copied the note',
  grantAck: 'I ran it. Go on to the next step',
  grantAckHint: 'The check cannot see the grant until SQL is on (the next step confirms it).',
  grantAcked: 'You marked this as done. The check cannot confirm it until SQL is on. It will tell you then if SQL still refuses.',
  grantUndo: 'Undo',
  grantRefused: 'SQL Server still refuses the recorder. Run the grant again, or ask your SQL administrator.',
  grantOther: 'Rather use a SQL Server login of your own?',
  grantChange: 'Change the sign-in',
  grantScriptLabel: 'Copy the grant script',
  grantNoScript: 'Unravis does not have the grant script ready for this SQL Server. The guided steps for SQL Server print it.',
  grantOpenGuide: 'Open the guided SQL steps',
  grantScriptHead: 'Copy the grant script',
  grantNote: (script: string) => 'Hello,\n\nPlease run this script on the SQL Server as an administrator (in SQL Server Management Studio). It lets the Unravis Blackbox recorder read SQL Server activity. It only grants read rights and is safe to run twice. It changes no data.\n\n' + script + '\n\nThank you.',

  /** Skipped, optional and fine rows. */
  skippedHead: (n: number, names: string) => `${n} check${n === 1 ? ' was' : 's were'} skipped: ${names}. A skipped check is not a pass.`,
  fullConsent: 'Unravis will ask Windows for administrator approval, then run the full health check with administrator rights, so the two checks that were skipped can run. The check only reads; nothing is changed.',
  fullButton: 'Run the full check with approval',
  failedFull: 'Let Unravis run the full check with Windows approval.',
  /** "Still stuck?" after the same result twice: the support bundle, saved after Windows approval (approved design, 11 Dec). */
  bundleTitle: 'Still stuck? Send the recorder\u2019s own notes to support.',
  bundleNote: 'This saves what the recorder recorded in the last 2 hours into one zip. It changes nothing.',
  bundleConsent: 'Unravis will ask Windows for your approval, then do this for you.',
  bundleStoppedNext: 'If the Windows box is still open, you can still choose Yes. The zip then shows here.',
  bundleButton: 'Ask Windows, then save the bundle',
  /** The approved result, on two lines: where the zip is, then what to do with it. */
  bundleWrote: (path: string) => `Wrote ${path}`,
  bundleSend: 'Send that file to support.',
  bundleManifest: 'Send the .manifest.json file beside it too. Support uses it to check that the zip arrived whole.',
  bundleAdmin: 'If a server admin runs this PC, send them the saved zip.',
  fullRunning: 'Running the full check as administrator...',
  fullNotBuilt: 'Unravis cannot run the full check for you in this version yet. Use the command below instead.',
  fullDone: 'The full check finished. The skipped checks now have results.',
  couldNotCheck: 'Could not check',
  needsAdmin: 'Needs administrator rights, so it was not checked.',
  notSetUp: 'Not set up. Optional.',
  notInUse: 'Not in use, optional',
  notInUseRow: 'Not set up. Nothing is broken.',
  fine: 'Fine',
  fineAdmin: 'Fine. Checked as administrator.',
  fineRow: 'Fine',
  coverNote: (host: string) => `This check reads ${host} only. It cannot see other servers.`,
  coverHelp: 'What this check does not cover',
  coverHelpText: 'Not covered: other servers, whether SQL Server itself is healthy, and anything that needs administrator rights unless you approve the full check. It reads and never changes.',

  /** The doctor on another server. */
  ranClosed: 'The command ran. Open the check to confirm.',
  remoteTitle: (name: string) => `The check has to run on ${name}`,
  remoteNote: (name: string) => `Unravis can only check the PC it runs on. ${name} is another server, so a person there has to run it. Nothing here changes ${name}.`
};

/** Plain titles of the twelve checks. */
export const CHECK_TITLE: Record<string, string> = {
  'elevation': 'Administrator rights', 'host-service': 'Recorder service', 'recording': 'Recording', 'settings': 'Settings file',
  'sql-service': 'SQL service', 'sql-reader': 'SQL reader', 'sql-port': 'SQL Server port', 'sql-install-record': 'SQL install record',
  'mongo': 'MongoDB', 'redis': 'Redis', 'program-folder-rights': 'Program folder rights', 'leftovers': 'Leftover files'
};

/** The headline of one failing check (check id + "." + reason). A reason with no line of its own uses the title of the check. */
export const CHECK_HEAD: Record<string, string> = {
  'host-service.not-installed': 'The recorder is not installed on this PC',
  'host-service.stopped': 'The recorder is not running',
  'host-service.stopped-by-person': 'The recorder was stopped on purpose',
  'host-service.start-disabled': 'The recorder is switched off in Windows',
  'recording.folder-missing': 'The recordings folder is missing',
  'recording.no-samples': 'Nothing is being recorded yet',
  'recording.late': 'The recorder has stopped recording',
  'settings.invalid': "The recorder's settings file is damaged",
  'sql-service.not-installed': 'SQL recording is not set up on this PC',
  'sql-service.stopped': 'SQL recording is switched off',
  'sql-reader.login': 'SQL Server refused the recorder',
  'sql-reader.denied': 'SQL Server refused the recorder',
  'sql-reader.rights': 'SQL Server refused the recorder',
  'sql-port.port-not-set': 'The recorder cannot find SQL Server',
  'sql-port.nothing-listening': 'The recorder cannot find SQL Server'
};

/** What a step is, in plain words, by the recorder command it runs. Used when the step has no consent text from the recorder. */
export const STEP_WORDS: Record<string, { title: string; does: string; worked: string }> = {
  'bundle': { title: 'Save a bundle for support', does: 'It saves the last 2 hours of the recorder\u2019s own notes into one zip. It changes no settings.', worked: 'It writes one zip into the recordings folder, under snapshots.' },
  'start': { title: 'Start the recorder', does: 'It only starts the recorder service.', worked: 'The command finishes without an error. Recording resumes within about 15 seconds.' },
  'install': { title: 'Install the recorder on this PC', does: 'It adds the recorder service and starts it. It prints a read key once.', worked: 'It prints a read key once. Keep it. Then the service is running.' },
  'install-sql': { title: 'Add the SQL recording service', does: 'It only adds the recorder’s own SQL service. It changes nothing in SQL Server.', worked: 'It says the SQL service is installed and prints the grant script for the next step.' },
  'enable-sql': { title: 'Turn SQL recording on', does: 'It starts the SQL reader with the recorder’s own Windows login.', worked: 'It says SQL collection is on. The first samples show in a minute.' },
  'apply': { title: 'Rewrite the settings file', does: 'It writes the recorder’s settings file again and restarts the recorder. Your recordings are not touched.', worked: 'It says the settings were saved and the recorder restarted.' },
  'update': { title: 'Update the recorder', does: 'It replaces the recorder program with the newer one that came with Unravis.', worked: 'It says the recorder was updated and is running.' },
  'sc.exe': { title: 'Let Windows start the recorder', does: 'It switches the recorder service from disabled to automatic start. It changes nothing else.', worked: 'It prints [SC] ChangeServiceConfig SUCCESS.' },
  'config': { title: 'Change one recorder setting', does: 'It saves one setting in the recorder’s settings file. It does not touch SQL Server.', worked: 'It says the setting was saved.' },
  'sql-fetch-cert': { title: 'Trust the SQL Server certificate', does: 'It reads the certificate SQL Server shows and saves its fingerprint for the recorder.', worked: 'It says the certificate was saved.' },
  'remove-sql': { title: 'Remove the old SQL service record', does: 'It removes the recorder’s own SQL service. It changes nothing in SQL Server.', worked: 'It says the SQL service was removed.' },
  'doctor': { title: 'Run the full check', does: 'It runs the same read-only check again with administrator rights, so the skipped checks can run. It changes nothing.', worked: 'It prints one line per check and the steps for anything not fine.' }
};

/** Every approved text, for the copy lint test. */
export function doctorLintEntries(): LintEntry[] {
  const out: LintEntry[] = [];
  const add = (id: string, text: string) => out.push({ id: 'doctor.' + id, text });
  const walk = (prefix: string, value: unknown) => {
    if (typeof value === 'string') add(prefix, value);
    else if (value && typeof value === 'object') for (const [k, v] of Object.entries(value)) walk(prefix + '.' + k, v);
  };
  walk('DOC', DOC);
  // The words with a number or a name in them, built with sample arguments.
  add('runningSub', DOC.runningSub('WEB-A'));
  add('runningLooking', DOC.runningLooking('recorder service, recording'));
  add('subFine', DOC.subFine(7));
  add('subSkipped', DOC.subSkipped(2));
  add('subWarnSkipped', DOC.subWarnSkipped(2));
  add('subSteps', DOC.subSteps(2));
  add('subAlsoStops', DOC.subAlsoStops('Recording'));
  add('stale', DOC.stale(12));
  add('partialBanner', DOC.partialBanner('Start the recorder'));
  add('warnTitle', DOC.warnTitle('Program folder rights'));
  add('sqlLeft', DOC.sqlLeft(3, 4));
  add('thenCount', DOC.thenCount(2));
  add('thenLeft', DOC.thenLeft(3));
  add('later', DOC.later(2, 1));
  add('copyLabel', DOC.copyLabel('unravis-blackbox start'));
  add('waitCounter', DOC.waitCounter('2:59'));
  add('portLabelFound', DOC.portLabelFound(1433));
  add('portLabelOther', DOC.portLabelOther(1433));
  add('portUseFound', DOC.portUseFound(1433));
  add('skippedHead', DOC.skippedHead(2, 'SQL install record and Program folder rights'));
  add('coverNote', DOC.coverNote('WEB-A'));
  add('bundleWrote', DOC.bundleWrote('C:\\ProgramData\\UnravisBlackbox\\snapshots\\bundle-2h-0905.zip'));
  add('ranClosed', DOC.ranClosed);
  add('remoteTitle', DOC.remoteTitle('web-b'));
  add('remoteNote', DOC.remoteNote('web-b'));
  for (const [k, v] of Object.entries(CHECK_HEAD)) add('head.' + k, v);
  for (const [k, v] of Object.entries(CHECK_TITLE)) add('title.' + k, v);
  for (const [k, v] of Object.entries(STEP_WORDS)) { add('step.' + k + '.title', v.title); add('step.' + k + '.does', v.does); add('step.' + k + '.worked', v.worked); }
  return out;
}

/** "What this PC records" under the doctor's verdict (BL-1177). Prototype: docs/prototypes/blackbox-doctor-collections. */
export const COLLECT = {
  heading: 'What this PC records',
  counts: (on: number, off: number, broken: number) => `${on} on · ${off} off · ${broken} broken`,
  byArea: 'By area',
  markWord: { ok: 'Recording', part: 'Partly recorded', bad: 'Not recording', quiet: 'Not in use' } as Record<string, string>,
  reasonWord: { off: 'Off', absent: 'Not on this PC', 'not-set-up': 'Not set up', 'no-data': 'Nothing seen', partial: 'Partly recorded' } as Record<string, string>,
  /** Shorter sentences than the recorder's own, only where the screen's card needs one. */
  say: {
    'source-failed': 'No answer, or the sign-in is refused.',
    partial: 'Part of it could not be read.',
    'iisLog:partial': 'A log folder is unreadable or lacks time-taken.',
    'recorder-down': 'The recorder is not writing.'
  } as Record<string, string>,
  areas: [
    ['host-counters', 'Processor and memory'], ['process', 'Watched programs'], ['windows-events', 'Windows events'],
    ['host-files-config', 'Facts and files'], ['iis-web', 'IIS'], ['sql-host', 'SQL in Windows'], ['sql-service', 'SQL checks'],
    ['redis', 'Redis'], ['mongo', 'MongoDB']
  ] as [string, string][],
  names: {
    extraCounters: 'Extra counters', diskCpu: 'Processor, disk, network', dumps: 'Crash dumps', events: 'Windows events', facts: 'Server facts',
    memPressure: 'Memory pressure', tcp: 'TCP connections', vm: 'Virtual machine', mongoOps: 'MongoDB operations', mongo: 'MongoDB figures',
    paths: 'Log and settings files', procIO: 'Program disk and memory', proc10: 'Program processor and memory', redis: 'Redis figures',
    sqlLog: 'SQL Server error log', sqlHost: 'SQL Server counters', aspnet: 'ASP.NET requests', clr: '.NET memory and threads',
    http: 'Request queues', iis: 'IIS sites and pools', iisLog: 'IIS request logs'
  } as Record<string, string>,
  sqlCheck: (kind: string) => `SQL check: ${kind}`,
  stopped: (n: number) => `Recorder is not writing: ${n} collections stopped`,
  stoppedSay: 'Nothing new is recorded until the recorder runs again.',
  openRedis: 'Open Redis settings',
  openMongo: 'Open MongoDB settings',
  howTo: (n: number) => `How to fix (${n} step${n === 1 ? '' : 's'})`,
  yourself: (n: number) => `Or do it yourself (${n} step${n === 1 ? '' : 's'})`,
  byHand: (n: number) => `To check by hand (${n} step${n === 1 ? '' : 's'})`,
  checkFor: 'Check for it',
  turnOn: 'Turn it on (optional)',
  where: 'Run each line in Terminal, opened as administrator.',
  replace: 'Replace the part in < > with your counter name.',
  copy: 'Copy',
  copied: 'Copied',
  seeFix: 'See fix'
};
