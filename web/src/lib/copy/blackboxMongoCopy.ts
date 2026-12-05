import { chips } from './chipWords';

/** Words for MongoDB in the Connect popup. Plain words, no causes named. */
export const MONGOC_TEXT = {
  addressPlaceholder: 'localhost:27017',
  chip: chips({
    recording: 'Recording',
    none: 'Needs access',
    refused: 'Password refused',
    down: 'Cannot reach',
    wide: 'Too many rights',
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
    down: 'Cannot reach MongoDB at that address. Start it on the server or fix the address, then press “Test and list databases”.',
    wide: 'This user can do more than read. Make a read-only user and save that one instead.',
    denied: 'The recorder signed in, but MongoDB would not let it read. Ask the owner of the MongoDB server to give this user read rights, then press “Test and list databases”.',
    notTrusted: 'Something other than MongoDB is answering where MongoDB should be, so the recorder sent no login. Stop that program or move it, then press “Test and list databases”.',
    notInstalled: 'MongoDB was not found on this PC.',
    unknown: 'The recorder has not reported on MongoDB yet. Press Connect to look.'
  },
  /** The same states as the status card shows them. Its one button is the one named in `button`. */
  cardLine: {
    none: 'The recorder has no read-only user on this server yet. That is normal the first time. Press Connect, then “Make the read-only user”.',
    refused: 'The server did not accept this user or password. Press Fix sign-in to check them or make a new one.',
    down: 'Cannot reach MongoDB at that address. Start it on the server or fix the address, then press Check again.',
    wide: 'This user can do more than read. Press Fix sign-in to save a read-only user instead.',
    denied: 'The recorder signed in, but MongoDB would not let it read. Press Fix sign-in to see what to do.',
    notTrusted: 'Something other than MongoDB is answering where MongoDB should be, so the recorder sent no login. Stop that program or move it, then press Check again.'
  } as Record<string, string>,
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
