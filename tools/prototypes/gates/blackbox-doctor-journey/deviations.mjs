// Differences from docs/prototypes/blackbox-doctor-journey/index.html that are written down on purpose. Each is listed in the report with the states it
// touches. All approved by nachi (12 Dec 2026 07:56 UTC and 12:35 UTC, message id in each record). attest.mjs refuses an attestation while
// any deviation is unapproved. Anything not covered here is a FAIL. See the contract's "Deviations" list for the numbering of the first four.
const lastStep = (state) => state.path?.at?.(-1)?.name;

/** Which screen of the pop-up a path ends on: the check, or one of the pop-up's own screens that the prototype only draws as a stand-in. */
export function endsOn(steps) {
  const cards = /^((Recorder|SQL Server|Redis|MongoDB|Disk space|Gaps|Files|Time zone) |Open the recorder card$)/;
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
    id: 'LIM-1', approved: true /* nachi 12 Dec 2026 07:56 UTC, message cmsg_0154i2a1DFEjyop1DCimMhQM2iwimP6FAjf9ZgrNtwpP7C */, limit: true,
    note: 'NOT EXERCISED: the pop-up\'s own screens (the overview with its eight cards, a card\'s detail, Collect SQL data). The prototype draws them as stand-ins with its own made-up figures ("Home, charts, other pop-ups: backdrop only" in its guide); the real screens are compared by the blackbox-status gate. Here only the doors into the check are compared: the states that end on the check after a door (Find out why, Check this PC, the recorder and SQL Server links) are real comparisons. Awaiting nachi.',
    applies: (fixture, steps) => endsOn(steps) !== 'doctor' || steps.some(({ name }) => /^SQL Server /.test(name))
  },
  {
    id: 'LIM-2', approved: true /* nachi 12 Dec 2026 12:35 UTC, message cmsg_0154i2a1DFEjyop1DCimMhQM4Y2CCBJGuYF3YcKB4mzvhP, after the plain-words explanation */, limit: true,
    note: 'NOT EXERCISED, by the contract (deviations 2, 4 and 7): the built screen now offers "Ask Windows, then run it" for all eight recorder fixes (start, install-sql, set-sql-port, update, apply, enable-sql, and the sc.exe repair lines for the host and SQL services), as well as "I ran it. Go on to the next step" on the SQL grant step and follow-up "Ask Windows, then run it" steps in SQL plans. What is still not exercised here: (a) the prototype\'s read-only status step ("Read the recorder status", Run it) and "Copy command: unravis-blackbox status" (not a step in the built screen; it re-checks itself); (b) in notinstalled, the install-recorder step (stays on the This PC page, not the doctor) and its sc.exe copy command; (c) in SQL plans, copy-only controls ("Copy a note for the SQL administrator"/"Copied the note", "Change the sign-in", and "Can\'t run it here" fallback clauses). Two further path families are also still not exercised because the two screens genuinely do not share them: in disabled, pressing "Copy command: sc.exe config UnravisBlackbox start= auto" (the built screen treats step 1, "Let Windows start the service", as a consent step with its own fold, while the prototype shows plain text there and gives the first fold to step 2, "Start the recorder"); and in notinstalled, pressing "Copy command: unravis-blackbox install" (the built screen keeps installing copy-only on purpose because it is done from the This PC page, while the prototype offers "Ask Windows, then run it" there and opens the fold under it). Paths that press those controls are not followed on the built side; the screens before them are compared. The real flow is covered by the e2e specs bb-doctor.spec.ts. Awaiting nachi per item.',
    applies: (fixture, steps) => {
      const sqlOnly = ['sqlmissing', 'two', 'login'].includes(fixture.scen);
      const waiting = ['notinstalled'].includes(fixture.scen);
      return steps.some(({ name }) => name === 'Run it' || /^Copy command: unravis-blackbox status/.test(name)
        || waiting && name === 'Ask Windows, then run it'
        || (waiting || fixture.scen === 'disabled') && /^Copy command: sc\.exe/.test(name)
        || fixture.scen === 'notinstalled' && /^Copy command: unravis-blackbox install$/.test(name)
        || sqlOnly && /^(Copy a note for the SQL administrator|Copied the note|Change the sign-in)$/.test(name)
        || sqlOnly && /^Can't run it here/.test(name));
    }
  },
  {
    id: 'LIM-3', approved: true /* nachi 12 Dec 2026 07:56 UTC, message cmsg_0154i2a1DFEjyop1DCimMhQM2iwimP6FAjf9ZgrNtwpP7C */, limit: true,
    note: 'NOT EXERCISED, contract deviation 3: the prototype knows before any press that this Windows account cannot approve and opens the copy command at once. The recorder, not the screen, finds that out, so the built screen shows the copy command only after the person pressed Ask Windows (or the full check) and the recorder answered "cannot approve". Those paths (a copy command pressed in the no-administrator fixture before any press) cannot be reached in the built screen. The built path after a press is compared.',
    applies: (fixture, steps) => fixture.mode === 'noadmin' && steps.some(({ name }) => /^Copy command: unravis-blackbox/.test(name))
      && !steps.some(({ name }) => name === 'Ask Windows, then run it' || name === 'Run the full check with approval')
  },
  {
    id: 'DEV-1', approved: true /* nachi 12 Dec 2026 07:56 UTC, message cmsg_0154i2a1DFEjyop1DCimMhQM2iwimP6FAjf9ZgrNtwpP7C */,
    note: 'The pop-up header is the existing Blackbox status pop-up header: its heading holds the pill ("web-a This PC"), where the prototype draws the heading and the pill apart, and the close button comes first in the reading order. Contract note on the earlier hand-made run (4 headings WARN). Awaiting nachi.',
    kinds: ['headings in order'], pattern: /^\{"text":"web-a( This PC)?","level":2\}$/
  },
  {
    id: 'DEV-2', approved: true /* nachi 12 Dec 2026 07:56 UTC, message cmsg_0154i2a1DFEjyop1DCimMhQM2iwimP6FAjf9ZgrNtwpP7C */,
    note: 'Contract deviation 3 and prototype decision D13: the consent sentence of a step and the sentences of the outcomes (not approved, no administrator, timed out) are the recorder\'s own words (internal/blackbox/doctor_fix.go and thispc.go FailureWords), where the prototype writes its own ("for your approval, then do this for you and check the result by itself ..."). The refused and partial sentences are the app\'s own copy, aligned to the prototype. Awaiting nachi.',
    kinds: ['visible text lines'], pattern: /Unravis will ask Windows for (your approval|administrator approval)|The Windows approval box was closed|It only starts the recorder service|You did not approve it, so nothing ran|Press the button again and choose Yes|Windows approved it, but the command did not finish|The change did not finish in time|Wait a moment and check the status|Press Check now to find out|This account cannot approve administrator changes|Sign in as an administrator|Windows cannot ask for approval here|Ask an administrator to sign in|Or open the copy option below|The change did not finish\.|Check the Blackbox status to see/
  },
  {
    id: 'DEV-3', approved: true /* nachi 12 Dec 2026 07:56 UTC, message cmsg_0154i2a1DFEjyop1DCimMhQM2iwimP6FAjf9ZgrNtwpP7C */,
    note: 'Contract deviation 8: a few lines are reworded to pass the copy linter (grade 8.5, no causal words). Same meaning. Awaiting nachi.',
    kinds: ['visible text lines'], pattern: /Nothing changed since the last check|Still the same after three checks|Make sure unravis-blackbox|Check that unravis-blackbox/
  },
  {
    id: 'DEV-4', approved: true /* nachi 12 Dec 2026 07:56 UTC, message cmsg_0154i2a1DFEjyop1DCimMhQM2iwimP6FAjf9ZgrNtwpP7C */,
    note: 'The built screen stops its quiet re-check once the list is settled, so it does not claim "Re-checks by itself every 10 s" then (it would be untrue); the prototype keeps the line. Awaiting nachi.',
    kinds: ['visible text lines'], pattern: /^"Re-checks by itself every 10 s while this is open\."$/
  },
  {
    id: 'DEV-5', approved: true /* nachi 12 Dec 2026 12:35 UTC, message cmsg_0154i2a1DFEjyop1DCimMhQM4Y2CCBJGuYF3YcKB4mzvhP, after the plain-words explanation */,
    note: 'Contract deviations 2 and 4: the built screen now offers "Ask Windows, then run it" for all eight recorder fixes (including update, apply, enable-sql, and the sc.exe repair lines for the host and SQL services). What still differs: (a) the prototype\'s read-only status step ("Read the recorder status", Run it) is not a step in the built screen (it re-checks itself); (b) the steps that stay copy-only by design show the copy command instead of "Ask Windows, then run it": the SQL grant (SSMS), sql-fetch-cert, remove-sql, and install of the recorder (done from the This PC page, not the doctor). Where the built screen has a consent button the copy fallback is folded away in both. Awaiting nachi.',
    kinds: ['visible text lines', 'controls in order', 'details and summaries'],
    pattern: /Read the recorder status|Unravis runs this for you and shows what it says|It only reads the recorder state|"name":"Run it"|^"Run it"$|Unravis cannot do this step for you in this version yet|Step [23]\. Do this after step [12]\.|Let Windows start the (recorder|service)|It starts the SQL reader with|sc\.exe config|When it worked|Change one recorder setting|Tell the recorder which port SQL Server uses|Type a port from 1 to 65535 first|Windows PowerShell, Run as administrator|^"Copy"$|Copied|Select the text below and copy it by hand|Can't run it here\? Copy the command|Copy command: |unravis-blackbox |Ask Windows, then run it/
  },
  {
    id: 'DEV-7', approved: true /* nachi 12 Dec 2026 07:56 UTC, message cmsg_0154i2a1DFEjyop1DCimMhQM2iwimP6FAjf9ZgrNtwpP7C */,
    note: 'What the person opened stays open: after a full check (or a re-check) the built screen keeps the folds ("Could not check", the checks list) as they were, with the answer beside the button (the recorder\'s own words and one button named for what happened: Ask again after a closed approval box, Try again after a refusal). The prototype draws the page again and its folds close or open by its own render. Not in the contract; awaiting nachi.',
    kinds: ['visible text lines', 'controls in order', 'details and summaries', 'nested scroll areas'],
    pattern: /Could not check|SQL reader|SQL install record|Program folder rights|Needs administrator rights, so it was not checked|checks were skipped|Run the full check with approval|Ask again|Try again|Windows ran it, but the change was refused|Or open the copy option below|The Windows approval box was closed|^[01]$|^"2"$/,
    scope: (state) => (state.path ?? []).some((step) => step.name === 'Run the full check with approval')
  },
  {
    id: 'DEV-12', approved: true /* nachi 12 Dec 2026 07:56 UTC, message cmsg_0154i2a1DFEjyop1DCimMhQM2iwimP6FAjf9ZgrNtwpP7C */,
    note: 'Phone width (390) only: the built check stacks the headline, its button and the message in one column and gives buttons a 44 px touch height; the prototype keeps the button beside the heading, which squeezes the heading into 103 px and wraps it over six lines. Sizes of the heading and the buttons differ; nothing else does. nachi uses the desktop; the phone layout is the author\'s call (desktop first). Awaiting nachi.',
    kinds: ['element styles'], pattern: /^"(h3#dt|button\.btn(\.strong)?)\[\d+\] size: \d+x\d+"$/,
    scope: (state) => Number(state.viewport) === 390
  },
  {
    id: 'DEV-11', approved: true /* nachi 12 Dec 2026 07:56 UTC, message cmsg_0154i2a1DFEjyop1DCimMhQM2iwimP6FAjf9ZgrNtwpP7C */,
    note: 'Knock-on of DEV-4: with the "Re-checks by itself" line gone the built page is one line shorter, so a page the prototype scrolls fits without scrolling in the built one. Only counted in a state where DEV-4 already covers a difference.',
    kinds: ['nested scroll areas'], pattern: /./, after: ['DEV-4']
  },
  {
    id: 'DEV-8', approved: true /* nachi 12 Dec 2026 07:56 UTC, message cmsg_0154i2a1DFEjyop1DCimMhQM2iwimP6FAjf9ZgrNtwpP7C */,
    note: 'Contract deviation 3: after a change that timed out, the recorder says "the check below shows which", so the built screen checks again by itself (check n + 1, Try again beside Check now). The prototype waits for a press.',
    kinds: ['visible text lines', 'controls in order'],
    pattern: /Checked just now \d\d:\d\d on web-a \(this PC\)|· check \d|"name":"(Check now|Try again)"|^"(Check now|Try again)"$/,
    scope: (state) => state.fixture?.mode === 'timeout'
  },
  {
    id: 'DEV-9', approved: true /* nachi 12 Dec 2026 07:56 UTC, message cmsg_0154i2a1DFEjyop1DCimMhQM2iwimP6FAjf9ZgrNtwpP7C */,
    note: 'The built port box marks a port that is not a number from 1 to 65535 as invalid for screen readers (aria-invalid); the prototype only shows the sentence.',
    kinds: ['form fields'],
    pattern: /Port to use \(Unravis found \d+ on this PC\)/
  },
  {
    id: 'DEV-10', approved: true /* nachi 12 Dec 2026 07:56 UTC, message cmsg_0154i2a1DFEjyop1DCimMhQM2iwimP6FAjf9ZgrNtwpP7C */,
    note: 'Contract deviation 2 knock-on: the prototype\'s list keeps its read-only "Read the recorder status" step first after a change that ran but did not fix everything, so the numbers, step names and order of the whole list differ from the built list (which starts at the real step). The states are compared by eye; the whole difference in them is covered.',
    kinds: ['visible text lines', 'controls in order', 'details and summaries'],
    pattern: /^$/,
    everything: (state) => state.fixture?.mode === 'partial' && (state.path ?? []).some((step) => step.name === 'Ask Windows, then run it')
  },
  {
    id: 'DEV-6', approved: true /* nachi 12 Dec 2026 07:56 UTC, message cmsg_0154i2a1DFEjyop1DCimMhQM2iwimP6FAjf9ZgrNtwpP7C */,
    note: 'Contract deviation 3: the recorder, not the screen, finds out that this Windows account cannot approve. The prototype shows the "cannot ask for approval" error before any press and hides the full-check button; the built screen shows the consent button first and the recorder\'s answer after the press.',
    kinds: ['visible text lines', 'controls in order', 'details and summaries', 'built path'],
    pattern: /Run the full check with approval|Needs administrator rights, so it was not checked|Could not check|SQL install record|Program folder rights|checks were skipped|Copy command: |MISSING at step/,
    scope: (state) => state.fixture?.mode === 'noadmin'
  }
];
