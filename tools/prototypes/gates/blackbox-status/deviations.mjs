// Differences from web/prototype/blackbox-status-charts-PROTOTYPE.html that are written down on purpose.
// Each one is listed in the report with the states it touches and stays unapproved until nachi approves it
// (set `approved: true` only after his answer, with the date in the note). Anything not covered here is a FAIL.
//
// A DEV entry covers differences the built screen really has (`kinds` + `pattern`, optional `alias` for a control whose
// name differs). A LIM entry (`limit: true`) names something the test cannot exercise: the state is listed as NOT EXERCISED,
// with its reason, and still needs approval. Neither kind hides a difference: the diff stays in the report.
const lastStep = (state) => state.path?.at?.(-1)?.name;
const size = (...names) => '^"(' + names.join('|') + ')\\[\\d+\\] size: \\d+x\\d+"$';

export const deviations = [
  {
    id: 'DEV-1', approved: true,
    note: 'The host row keeps its existing "More about this recorder" fold (Apply, Snapshot, Remove, Diagnostics and the other recorder tools). Removing the fold would take those tools out of the app. Approved by nachi on 5 Dec 2026 22:00 UTC (cmsg_0154i2a1DFEjyop1DCimMhQM8FzYR3D5dqB7ZuoSQxZmw2): keep the fold, update the prototype. Also approved by nachi on 7 Dec 2026 21:07 UTC (cmsg_0154i2a1DFEjyop1DCimMhQMPEc3771HTj5XHpsjaacevX) and on 8 Dec 2026 07:55 UTC (cmsg_0154i2a1DFEjyop1DCimMhQM2cNtWEtUTgw8Soen27mThP): the new Open charts button sits in the row, and the boxes that follow the row's container width (the button row, and on a phone the 44 px tall Open status button) may differ by a few pixels (the app's row is 433 px against 526 px at 1440 and 325 px against 332 px at 390). The prototype now draws the fold with the recorder tools as inert buttons; opened in the app, the fold shows the existing recorder panel (status facts, the connections list and the saved-connection pickers), which the status prototype does not redraw.',
    scope: (state) => state.screenId === 'list-row',
    kinds: ['controls in order', 'details and summaries', 'visible text lines', 'element styles', 'headings in order', 'form fields'],
    // Once the fold is open (the last step is its summary) the app shows its existing recorder panel, which the status prototype does not redraw.
    everything: (state) => lastStep(state) === 'More about this recorder',
    pattern: /More about this recorder|row-top\[0\] size|row-btns\[0\] size|^\"button\.btn\[0\] size: \d+x44\"$|details\.bb-more\[0\] size/
  },
  {
    id: 'DEV-7', approved: true,
    note: 'Another server: a Blackbox on another server reports its SQL state and disk, but not Redis or MongoDB. The prototype says "Not found on this server", "Refused" or "No answer" for them. The built card says "Not known from here", because saying more would be untrue. SQL "off" is shown as "Off" with "This Blackbox reports SQL as off." A Blackbox on another server also does not report its "stop below N% free" floor, so the disk note says only "63% free." The same holds for the account the recorder runs as, the drive letter on the disk screen (it says "Not named by the recorder", because the recorder does not send it) and the free percentage ("Not read"), and the folder, which the built screen shows as the shared path this PC reaches it by. Approved by nachi on 5 Dec 2026 22:00 UTC (cmsg_0154i2a1DFEjyop1DCimMhQM8FzYR3D5dqB7ZuoSQxZmw2): approved.',
    alias: [
      { when: (f) => f.who === 'other', from: /^SQL Server Not recording Found on this server, not recorded yet\.$/, to: () => 'SQL Server Off This Blackbox reports SQL as off.' },
      { when: (f) => f.who === 'other', from: /^(Redis|MongoDB) (?:Not set up Not found on this server\.|Refused .*|No answer .*)$/, to: (m) => m[1] + ' Not known from here A Blackbox on another server does not report ' + m[1] + '. Unravis cannot tell if it is set up.' },
      { when: (f) => f.who === 'other', from: /^Disk space (.+?) (\d+% free)\. Recording stops below \d+% free\.$/, to: (m) => 'Disk space ' + m[1] + ' ' + m[2] + '.' }
    ],
    scope: (state) => state.fixture?.who === 'other',
    kinds: ['headings in order', 'controls in order', 'visible text lines', 'element styles'],
    pattern: /Not known from here|does not report|reports SQL as off|Not found on this server|Found on this server, not recorded yet|Nothing answered at this server|1 thing needs you|2 things need you|Nothing needs you now|Refused|No answer|Off|Not recording|Not set up|Redis refused|MongoDB refused|Last reading|^"(a network service|Not read|Not named by the recorder|D:|#% free)"$|^"D:\\\\UnravisBlackbox"$|^"\\\\\\\\[^"]*UnravisBlackbox"$|Press Copy a note for the server admin|(Redis is a database\. Apps use it as a fast store|MongoDB is a database\. Apps use it to keep documents)\.( Nothing to do if you do not use it\.)?"|^"span\.chip\.idle\[0\] size: \d+x\d+"$/
  },
  {
    id: 'DEV-13', approved: true,
    note: 'Box sizes on another server that follow DEV-7’s shorter or longer words ("Not known from here" is wider than "Not found on this server", and the Redis and MongoDB lines wrap differently). It covers only the sizes of the chip, the card line, the card top, the headline, the detail box, the help box and the pop-up body, only on another server. Colours, fonts and order are never covered. Decided by Opus under nachi’s "Opus decides" of 5 Dec 2026 22:00 UTC (cmsg_0154i2a1DFEjyop1DCimMhQM8FzYR3D5dqB7ZuoSQxZmw2); narrowed from the earlier catch-all now that DEV-2, 3, 5, 6, 9, 10, 14, 15 and 16 are fixed.',
    after: ['DEV-7'],
    scope: (state) => state.fixture?.who === 'other',
    kinds: ['element styles'],
    pattern: /^"(span\.chip[^\[]*|span\.card-line|span\.card-top|h3#hl|p#hsub|div\.detail-wrap|div\.pop-body|div\.helpbox)\[\d+\] size: \d+x\d+"$/
  },

  {
    id: 'DEV-18', approved: true,
    note: 'Case screen on a phone (390 px): the built New case guide puts its own title, the three-step strip and the step heading above the Sources step, so the Save connection row starts below the first screen and has to be scrolled to. The prototype draws only the Sources step (the guide around it is not drawn), so its Save row is on the first screen. Only this one measurement differs; the Sources step itself (rail, tiles, Redis card, texts, sizes) matches. Approved by nachi on 6 Dec 2026 08:16 UTC (cmsg_0154i2a1DFEjyop1DCimMhQM5WrjxopvgLhaxZjACeVEY9): approved.',
    scope: (state) => state.screenId === 'case' && String(state.viewport) === '390',
    kinds: ['action row visible at 390'],
    pattern: /^\[true,false\]$/
  },
  {
    id: 'DEV-19', approved: true,
    note: 'The charts window itself. The prototype draws a stand-in (a yellow "PROTOTYPE: sample curves. The real charts open here." banner over two sample curves); the app opens the existing real charts window, which this change does not touch. In the gate fixture the recorder has no readings to send, so the real window shows its own "Something went wrong" notice and the test stub answers its readings request with 501. What is compared is the door: the Open charts buttons in the row and in the status headline (names, order, sizes, the disabled state with its reason) and the status screen behind the window. The charts window is not compared; its own behaviour is covered by the bb-charts and bb-open-charts specs. Approved by nachi on 7 Dec 2026 21:07 UTC (cmsg_0154i2a1DFEjyop1DCimMhQMPEc3771HTj5XHpsjaacevX): "approve both". The same message approves adding the row-btns box to DEV-1 (the 433 px against 526 px container width).',
    scope: (state) => lastStep(state) === 'Open charts: web',
    kinds: ['failed requests', 'picture', 'headings in order', 'controls in order', 'visible text lines', 'element styles', 'details and summaries', 'form fields'],
    everything: (state) => lastStep(state) === 'Open charts: web',
    pattern: /^$/
  },
  {
    id: 'LIM-2', approved: true, limit: true,
    note: 'NOT EXERCISED: another server whose Blackbox reports a Redis/MongoDB problem, or a made-up data set. A remote Blackbox sends no Redis or MongoDB facts, so the test cannot make the built app show them. Covered instead by fast checks that run in seconds: the Go test TestStatusDocHasNoRedisOrMongo (fails the day a recorder starts sending those facts, which turns this limit into a normal comparison) and the web test in blackbox.status.areas.test.cjs (this PC’s SQL, Redis or MongoDB trouble never paints another server’s card, and Redis and MongoDB stay "Not known from here"). Decided by Opus under nachi’s "Opus decides" of 5 Dec 2026 22:00 UTC (cmsg_0154i2a1DFEjyop1DCimMhQM8FzYR3D5dqB7ZuoSQxZmw2).',
    applies: (fixture) => fixture.who === 'other' && (fixture.data !== 'real' || ['redis', 'mongo'].includes(fixture.prob))
  },
  {
    id: 'LIM-3', approved: true, limit: true,
    note: 'NOT EXERCISED: "service not running" followed by a changed answer. (1) "Fixed": the test stub cannot make the recorder start between two readings. (2) "Another problem": the prototype then shows a "Run it as administrator" step with "Windows said access is denied." Unravis only re-reads the recorder after "I did it, check again"; it cannot see what PowerShell printed, so the built guide stays on "Start the Blackbox service" and says the service is still not running. Only the "same problem" answer is compared. Approved by nachi on 5 Dec 2026 22:00 UTC (cmsg_0154i2a1DFEjyop1DCimMhQM8FzYR3D5dqB7ZuoSQxZmw2): approved, plus a backlog item: an access-denied hint on the start step.',
    applies: (fixture) => fixture.prob === 'service' && fixture.outcome !== 'same'
  },
];
