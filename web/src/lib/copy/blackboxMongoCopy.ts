/** Words for MongoDB in the Connect popup. Plain words, no causes named. */
export const MONGOC_TEXT = {
  addressPlaceholder: 'localhost:27017',
  chip: {
    recording: 'Recording',
    none: 'Needs access',
    refused: 'Password refused',
    down: 'Cannot reach',
    wide: 'Too many rights',
    denied: 'Needs read rights',
    notTrusted: 'Another program uses the port',
    notInstalled: 'Not installed',
    unknown: 'Not reported yet'
  },
  button: {
    recording: 'Manage',
    none: 'Connect',
    refused: 'Fix sign-in',
    down: 'Check again',
    wide: 'Fix sign-in',
    denied: 'Fix sign-in',
    notTrusted: 'Check again',
    notInstalled: '',
    unknown: 'Check again'
  },
  aria: (kind: string, name: string): string => {
    switch (kind) {
      case 'recording': return 'Manage ' + name;
      case 'refused': case 'wide': case 'denied': return 'Fix sign-in for ' + name;
      case 'down': case 'notTrusted': case 'unknown': return 'Check ' + name + ' again';
      case 'notInstalled': return name + ' is not installed';
      default: return 'Connect ' + name;
    }
  },
  /** The fixed sentence for each kind, shown when the server sends none. */
  line: {
    recording: 'MongoDB is being recorded.',
    none: 'The recorder has no read-only user on this server yet. That is normal the first time. Make one, then save its sign-in.',
    refused: 'The server did not accept this user or password. Check them, or make a new read-only user.',
    down: 'Cannot reach MongoDB at that address. Start it on the server or fix the address, then check again.',
    wide: 'This user can do more than read. Make a read-only user and save that one instead.',
    denied: 'The recorder signed in, but MongoDB would not let it read. Give the user read rights, then press Check again.',
    notTrusted: 'Another program uses the MongoDB port, so the recorder did not sign in. Press Check again once that is sorted out.',
    notInstalled: 'MongoDB was not found on this PC.',
    unknown: 'The recorder has not reported on MongoDB yet. Press Check again.'
  },
  addressLabel: 'Address',
  addressHint: 'Host and port, such as localhost:27017.',
  addressNoSignIn: 'Type the address only. Put the user name and password in their own boxes.',
  addressEmpty: 'Type the address of the server.',
  userLabel: 'User name',
  passwordLabel: 'Password',
  authDbLabel: 'Sign-in database (optional)',
  authDbHint: 'Leave it empty to use admin.',
  acceptWideLabel: 'Use this user even though it can do more than read',
  save: 'Save for the recorder',
  saving: 'Saving…',
  saved: 'Saved. The password is sealed on this PC.',
  forget: 'Forget the password',
  forgot: 'The saved password is removed.',
  checkAgain: 'Check again',
  savedFailed: 'The password could not be saved. Try again.',
  checkFailed: 'The recorder could not be asked just now. Try again.',
  lastGood: (when: string): string => 'Last good read ' + when
};
