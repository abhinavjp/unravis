import { chips } from './chipWords';

/** Words for Redis in the Connect popup. Plain words, no causes named. */
export const REDISC_TEXT = {
  chip: chips({
    recording: 'Recording',
    none: 'Needs access',
    refused: 'Password refused',
    down: 'Cannot reach',
    old: 'Old Redis (before 6)',
    denied: 'Needs read rights',
    notTrusted: 'Another program uses the port',
    notInstalled: 'Not installed',
    unknown: 'Not reported yet'
  }),
  button: {
    recording: 'Manage',
    none: 'Connect',
    refused: 'Fix sign-in',
    down: 'Check again',
    old: 'Review',
    denied: 'Fix sign-in',
    notTrusted: 'Check again',
    notInstalled: '',
    unknown: 'Check again'
  },
  aria: (kind: string, name: string): string => {
    switch (kind) {
      case 'recording': return 'Manage ' + name;
      case 'refused': case 'denied': return 'Fix sign-in for ' + name;
      case 'down': case 'notTrusted': case 'unknown': return 'Check ' + name + ' again';
      case 'old': return 'Review ' + name;
      case 'notInstalled': return name + ' is not installed';
      default: return 'Connect ' + name;
    }
  },
  /** The fixed sentence for each kind, shown when the server sends none. */
  line: {
    recording: 'Redis is being recorded.',
    none: 'The recorder has no read-only user on this server yet. That is normal the first time. Press "Make the read-only user" below.',
    refused: 'The server did not accept this user or password. Check them, or press "Make the read-only user" below to make a new one.',
    down: 'Cannot reach Redis at that address. Start it on the server (Windows: Services; Linux: its service) or fix the address, then test again.',
    old: 'This Redis is older than version 6, so it has no separate users. The recorder signs in with the one Redis password, which can do more than read. Only continue if you accept that.',
    denied: 'The recorder signed in, but Redis would not let it read. Make the read-only user below, then press Check again.',
    notTrusted: 'Another program uses the Redis port, so the recorder did not sign in. Press Check again once that is sorted out.',
    notInstalled: 'Redis was not found on this PC.',
    unknown: 'The recorder has not reported on Redis yet. Press Check again.'
  },
  title: 'Connect Redis to the recorder',
  manageTitle: 'Redis and the recorder',
  stepLabels: ['Connection', 'Read-only user', 'Recorder access', 'Recording'],
  introLocal: 'Use a read-only user. Unravis only reads. The password you type here is sent to the recorder on this PC, sealed, and not shown again.',
  introRemote: 'The password stays on this screen. The last step shows a command to run on that server, where you type it.',
  noUser: 'The recorder has no read-only user on this server yet. That is normal the first time. Press "Make the read-only user" below.',
  refused: 'The server did not accept this user or password. Check them, or press "Make the read-only user" below to make a new one.',
  old: 'This Redis is older than version 6, so it has no separate users. The recorder signs in with the one Redis password, which can do more than read. Only continue if you accept that.',
  down: 'Cannot reach Redis at that address. Start it on the server (Windows: Services; Linux: its service) or fix the address, then test again.',
  userLabel: 'User name (optional)',
  userHint: 'Leave it empty to use the default user.',
  passwordLabel: 'Password',
  passwordHint: 'Stored sealed on this PC. Never shown again.',
  show: 'Show',
  hide: 'Hide',
  check: 'Check',
  checking: 'Checking…',
  next: 'Next',
  back: 'Back',
  close: 'Close',
  done: 'Done',
  makeUser: 'Make the read-only user',
  copyScript: 'Copy',
  copied: 'Copied',
  ranIt: 'I ran it. Check',
  saveForRecorder: 'Save for the recorder',
  saving: 'Saving…',
  saved: 'Saved. The password is sealed on this PC.',
  forget: 'Forget the password',
  forgot: 'The saved password is removed.',
  change: 'Change',
  checkAgain: 'Check again',
  savedFailed: 'The password could not be saved. Try again.',
  checkFailed: 'The recorder could not be asked just now. Try again.',
  lastGood: (when: string): string => 'Last good read ' + when
};
