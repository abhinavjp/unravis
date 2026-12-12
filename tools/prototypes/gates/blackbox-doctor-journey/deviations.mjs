// Differences from docs/prototypes/blackbox-doctor-journey/index.html that are written down on purpose. Each is listed in the report with the states it
// touches. NONE is approved yet: `approved` stays false until nachi says so (date and message in the note), and attest.mjs refuses an attestation while
// any deviation is unapproved. Anything not covered here is a FAIL. See the contract's "Deviations" list for the numbering of the first four.
const lastStep = (state) => state.path?.at?.(-1)?.name;

/** Which screen of the pop-up a path ends on: the check, or one of the pop-up's own screens that the prototype only draws as a stand-in. */
export function endsOn(steps) {
  const cards = /^(Recorder|SQL Server|Redis|MongoDB|Disk space|Gaps|Files|Time zone) /;
  const entry = /^(Find out why|Check this PC|Not sure.*Check this PC)$/;
  const stack = ['doctor'];
  for (const { name } of steps ?? []) {
    if (name === 'Done' && stack.length) stack.splice(0, stack.length, 'overview');
    else if (name === 'Back') { if (stack.length > 1) stack.pop(); else stack.push('overview'); }
    else if (cards.test(name)) stack.push('detail');
    // A step inside a card's own screen (the stand-in "Set up SQL recording" path, for example) is not the check: from there the door is a stand-in walk too.
    else if (entry.test(name)) { const top = stack.at(-1); if (top === 'sub') stack.push('sub-door'); else if (top !== 'doctor') stack.push('doctor'); }
    else if (stack.at(-1) === 'detail') stack.push('sub');
  }
  return stack.at(-1);
}

export const deviations = [
  {
    id: 'LIM-1', approved: false, limit: true,
    note: 'NOT EXERCISED: the pop-up\'s own screens (the overview with its eight cards, a card\'s detail, Collect SQL data). The prototype draws them as stand-ins with its own made-up figures ("Home, charts, other pop-ups: backdrop only" in its guide); the real screens are compared by the blackbox-status gate. Here only the doors into the check are compared: the states that end on the check after a door (Find out why, Check this PC, the recorder and SQL Server links) are real comparisons. Awaiting nachi.',
    applies: (fixture, steps) => endsOn(steps) !== 'doctor' || steps.some(({ name }) => /^SQL Server /.test(name))
  },
  {
    id: 'LIM-2', approved: false, limit: true,
    note: 'NOT EXERCISED, by the contract (deviations 2, 4 and 7): the built screen has no "Ask Windows, then run it" for the steps the recorder cannot run yet (install, enable, apply settings; the SQL grant stays copy-only), no "Run it" for the read-only status steps, and no SQL sign-in form entry from the check. Paths that press those controls are not followed on the built side; the screens before them are compared. The real flow is covered by the e2e specs bb-doctor.spec.ts. Awaiting nachi per item.',
    applies: (fixture, steps) => {
      const sqlOnly = ['sqlmissing', 'two', 'login'].includes(fixture.scen);
      const waiting = ['notinstalled', 'disabled', 'settings'].includes(fixture.scen);
      return steps.some(({ name }) => name === 'Run it' || /^Copy command: unravis-blackbox status/.test(name)
        || waiting && name === 'Ask Windows, then run it'
        || sqlOnly && /^(Copy a note for the SQL administrator|Copied the note|I ran it\. Go on to the next step|Change the sign-in)$/.test(name)
        || sqlOnly && name === 'Ask Windows, then run it' && steps.filter((s) => s.name === name).length > 1
        || sqlOnly && /^Can't run it here/.test(name));
    }
  },
  {
    id: 'DEV-1', approved: false,
    note: 'The pop-up header is the existing Blackbox status pop-up header: its heading holds the pill ("web-a This PC"), where the prototype draws the heading and the pill apart, and the close button comes first in the reading order. Contract note on the earlier hand-made run (4 headings WARN). Awaiting nachi.',
    kinds: ['headings in order'], pattern: /^\{"text":"web-a( This PC)?","level":2\}$/
  },
  {
    id: 'DEV-2', approved: false,
    note: 'Contract deviation 3 and prototype decision D13: the consent sentence of a step and the sentences of the outcomes (not approved, no administrator, timed out) are the recorder\'s own words (internal/blackbox/doctor_fix.go and thispc.go FailureWords), where the prototype writes its own ("for your approval, then do this for you and check the result by itself ..."). The refused and partial sentences are the app\'s own copy, aligned to the prototype. Awaiting nachi.',
    kinds: ['visible text lines'], pattern: /Unravis will ask Windows for (your approval|administrator approval)|The Windows approval box was closed|You did not approve it, so nothing ran|Press the button again and choose Yes|Windows approved it, but the command did not finish|The change did not finish in time|Wait a moment and check the status|Press Check now to find out|This account cannot approve administrator changes|Sign in as an administrator|Windows cannot ask for approval here|Ask an administrator to sign in|Or open the copy option below|The change did not finish\.|Check the Blackbox status to see/
  },
  {
    id: 'DEV-3', approved: false,
    note: 'Contract deviation 8: a few lines are reworded to pass the copy linter (grade 8.5, no causal words). Same meaning. Awaiting nachi.',
    kinds: ['visible text lines'], pattern: /Nothing changed since the last check|Still the same after three checks|Make sure unravis-blackbox|Check that unravis-blackbox/
  },
  {
    id: 'DEV-4', approved: false,
    note: 'The built screen stops its quiet re-check once the list is settled, so it does not claim "Re-checks by itself every 10 s" then (it would be untrue); the prototype keeps the line. Awaiting nachi.',
    kinds: ['visible text lines'], pattern: /^"Re-checks by itself every 10 s while this is open\."$/
  },
  {
    id: 'DEV-5', approved: false,
    note: 'Contract deviations 2 and 4: the prototype\'s read-only status step ("Read the recorder status", Run it) is not a step in the built screen (it re-checks itself), and a step the recorder cannot run yet shows the copy command with "Unravis cannot do this step for you in this version yet" instead of "Ask Windows, then run it". Where the built screen has a consent button the copy fallback is folded away in both. Awaiting nachi.',
    kinds: ['visible text lines', 'controls in order', 'details and summaries'],
    pattern: /Read the recorder status|Unravis runs this for you and shows what it says|It only reads the recorder state|"name":"Run it"|^"Run it"$|Unravis cannot do this step for you in this version yet|Step [23]\. Do this after step [12]\.|Let Windows start the (recorder|service)|sc\.exe config|When it worked|Change one recorder setting|Tell the recorder which port SQL Server uses|Type a port from 1 to 65535 first|Windows PowerShell, Run as administrator|^"Copy"$|Copied|Select the text below and copy it by hand|Can't run it here\? Copy the command|Copy command: |unravis-blackbox |Ask Windows, then run it/
  },
  {
    id: 'DEV-7', approved: false,
    note: 'After a full check that Windows did not run (not approved, refused, timed out, no administrator), the built screen keeps the "Could not check" list open, with the error beside the button, so the person sees what is still unchecked. The prototype draws the page again and the list closes. Not in the contract; awaiting nachi.',
    kinds: ['visible text lines', 'controls in order', 'details and summaries', 'nested scroll areas'],
    pattern: /Could not check|SQL install record|Program folder rights|Needs administrator rights, so it was not checked|checks were skipped|Let Unravis run the full check with Windows approval|^[01]$|^"2"$/,
    scope: (state) => (state.path ?? []).some((step) => step.name === 'Run the full check with approval') && (state.fixture?.mode !== 'ok' || state.fixture?.win === 'no')
  }
];
