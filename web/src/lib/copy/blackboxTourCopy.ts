/**
 * Every word of the Blackbox first-run tour. Plain words for a first-time investigator.
 * A step has a title of at most five words and a body of at most 25 words (tested). All text is fixed here: nothing from a recording or from storage is shown.
 */
export const TOUR_STEP_COPY: Record<string, { title: string; body: string }> = {
  'blackbox-button': { title: 'Meet Blackbox', body: 'Blackbox is your flight recorder, keeping a record of how your server was doing while you were away.' },
  'server-card': { title: 'Find your server', body: 'A server marked Running is being recorded right now.' },
  'recording-status': { title: 'Check recording status', body: 'This shows whether the recorder is working and what to do next.' },
  'charts': { title: 'Read the charts', body: 'The charts show how readings changed over time.' },
  'happened-notes': { title: 'See what happened', body: 'Start here to see where recording stopped or which readings were held back.' },
  'normal-gaps': { title: 'Spot normal gaps', body: 'Some readings are taken less often on purpose, so gaps between them are normal.' },
  'held-example': { title: 'Why readings are held back', body: 'The recorder held back this reading to protect the server. The “?” explains why.' },
  'connect-access': { title: 'Connect Redis or MongoDB', body: 'One card says it needs access. Press it to give the recorder a read-only sign-in. Without it, that part is not recorded.' },
  'end': { title: 'That is it', body: 'That is it. We will close these panels. Press Start the tutorial any time to see this again.' },
  'end-no-charts': { title: 'That is it', body: 'That is it. No server has a recording to chart yet, so the chart steps are left out. Press Start the tutorial again later.' }
};

export const TOUR_TEXT = {
  start: 'Start the tutorial',
  startHint: 'Walk through Blackbox step by step.',
  startScreen: 'Start the tutorial: this screen',
  startScreenHint: 'Walk through this screen step by step.',
  counter: (n: number, total: number) => n + ' of ' + total,
  back: 'Back',
  next: 'Next',
  done: 'Done',
  skip: 'Skip tour',
  skipHint: 'Skip the tour. Press Esc to close it now and see it again next time.'
} as const;

/** What to say when Redis or MongoDB runs on another server: the person types the password on that server, never here. */
export const REMOTE_SERVER_TEXT = {
  title: 'Another server',
  lead: 'Unravis cannot type the password on another server. Sign in to that server and run this one command there.',
  command: 'unravis-blackbox.exe set-mongo-credentials',
  commandRedis: 'unravis-blackbox.exe set-redis-password',
  typed: 'For MongoDB, add --credential-stdin and feed the login to the command as JSON from a file or a password manager. Never type it into the command line. For Redis, the command asks for the password and hides it as you type, or reads it from standard input. The password never leaves that server and is not sent through Unravis.',
  after: 'Then press Check again here.'
} as const;

/** One sample of every string, for the copy lint. */
export function blackboxTourCopyEntries(): Array<{ id: string; text: string }> {
  const out: Array<{ id: string; text: string }> = [];
  for (const [id, text] of Object.entries(TOUR_TEXT)) {
    if (typeof text === 'string') out.push({ id: 'tour.' + id, text });
  }
  out.push({ id: 'tour.counter', text: TOUR_TEXT.counter(2, 8) });
  for (const [id, text] of Object.entries(REMOTE_SERVER_TEXT)) {
    if (!id.startsWith('command')) out.push({ id: 'tour.remote.' + id, text });
  }
  for (const [id, c] of Object.entries(TOUR_STEP_COPY)) out.push({ id: 'tour.step.' + id + '.title', text: c.title }, { id: 'tour.step.' + id + '.body', text: c.body });
  return out;
}
