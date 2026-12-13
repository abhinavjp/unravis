import type { LintEntry } from './copylint';

/** Words for the Windows approval step of "Start recording" for MongoDB and Redis (BL-998). Every line is owner-approved wording. */
export const APPROVAL = {
  note: 'Windows will ask you to approve this once: choose Yes in the box that appears. Unravis does not keep this password.',
  how: 'How is it handled?',
  howLines: (server: boolean): readonly string[] => [
    'The Blackbox is the small recorder program Unravis installs on this PC. Your password goes from this window straight to it, over a one-time private channel, and nowhere else.',
    'Unravis does not keep it. It is never written to a file, a log or a command line.',
    'Only the Blackbox keeps a protected copy on this PC, so recording continues after you close this window. You can stop it from the status page.',
    (server ? 'On this server,' : 'On a PC set up only for you,') + ' other programs running under your own Windows account could see the password while you type it, as with any password typed here.'
  ],
  waitingLead: 'Windows is asking for your approval.',
  waitingText: 'Choose Yes in the Windows box that asks to allow changes. Nothing is saved until you do. If nobody answers in 2 minutes, nothing is saved. Cancel keeps what you typed.',
  waitingServerText: 'You are connected by remote desktop: choose Yes in the Windows box in this session. Nothing is saved until you do. If nobody answers in 2 minutes, nothing is saved.',
  counter: (time: string) => `Waiting ${time}`,
  cancel: 'Cancel',
  chipWaiting: 'Needs you',
  chipDone: 'Recording',
  tryAgain: 'Try again',
  declinedLead: 'The Windows permission prompt was cancelled.',
  declinedText: 'Nothing was changed. Your details are still here. Press Try again and choose Yes.',
  noAdminLead: 'This account cannot approve administrator changes.',
  noAdminText: 'Sign in as an administrator, or use the pack and set the Blackbox up on the server by hand. The pack is the install folder Unravis writes for an administrator.',
  changedLead: 'The Blackbox program is not the one that came with Unravis, so it was not started.',
  changedText: 'Nothing was changed and your login was not sent anywhere. Reinstall Unravis to restore the program, then try again. If it keeps happening, tell whoever looks after this PC.',
  timeoutLead: 'Windows was not answered in time.',
  timeoutText: 'Nothing was saved. Your details are still here. Press Try again when you can answer the Windows box.',
  refusedLead: (db: 'mongo' | 'redis') => (db === 'mongo' ? 'Mongo' : 'Redis') + ' refused this login.',
  refusedText: (db: 'mongo' | 'redis') => 'Nothing was saved. Your details are still here. ' + (db === 'mongo' ? 'Check the user name, password and login database, then try again.' : 'Check the password, then try again.'),
  doneLead: (server: boolean) => 'Recording started on this ' + (server ? 'server.' : 'PC.'),
  doneText: (address: string) => `Recording ${address}. Only the Blackbox keeps a protected copy of the login. Open status shows the recording and lets you stop it.`,
  openStatus: 'Open status',
  backToStatus: 'Back to status',
  doneCharts: 'Charts and slow operations appear after the first reading, within about 15 s.',
  close: 'Close',
  emptyAddressLead: 'Type the connection address first.',
  emptyAddressText: 'Windows was not asked anything.',
  addressHasLogin: 'Take the user name and password out of the address. Type them in the boxes below.',
  help: 'Starting it needs a Windows approval because it runs with administrator rights. Test only checks the login: it starts nothing and keeps nothing.'
};

/** Every approved text, for the copy lint test. */
export function approvalLintEntries(): LintEntry[] {
  const out: LintEntry[] = [];
  const add = (id: string, text: string) => out.push({ id: 'approval.' + id, text });
  for (const [key, value] of Object.entries(APPROVAL)) if (typeof value === 'string') add(key, value);
  for (const server of [false, true]) APPROVAL.howLines(server).forEach((line, i) => add(`howLines.${server}.${i}`, line));
  for (const db of ['mongo', 'redis'] as const) { add('refusedLead.' + db, APPROVAL.refusedLead(db)); add('refusedText.' + db, APPROVAL.refusedText(db)); }
  add('counter', APPROVAL.counter('2:00'));
  add('doneLead.pc', APPROVAL.doneLead(false)); add('doneLead.server', APPROVAL.doneLead(true));
  add('doneText', APPROVAL.doneText('mongodb://localhost:27017'));
  return out;
}
