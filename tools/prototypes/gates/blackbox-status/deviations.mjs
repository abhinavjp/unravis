// Differences from web/prototype/blackbox-status-PROTOTYPE.html that are written down on purpose.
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
    note: 'The host row keeps its existing "More about this recorder" fold (Apply, Snapshot, Remove, Charts, Diagnostics and the other recorder tools). Removing the fold would take those tools out of the app. Approved by nachi on 5 Dec 2026 22:00 UTC (cmsg_0154i2a1DFEjyop1DCimMhQM8FzYR3D5dqB7ZuoSQxZmw2): keep the fold, update the prototype. The prototype now draws the fold with the recorder tools as inert buttons; opened in the app, the fold shows the existing recorder panel (status facts, the connections list and the saved-connection pickers), which the status prototype does not redraw.',
    scope: (state) => state.screenId === 'list-row',
    kinds: ['controls in order', 'details and summaries', 'visible text lines', 'element styles', 'headings in order', 'form fields'],
    // Once the fold is open (the last step is its summary) the app shows its existing recorder panel, which the status prototype does not redraw.
    everything: (state) => lastStep(state) === 'More about this recorder',
    pattern: /More about this recorder|row-top\[0\] size|details\.bb-more\[0\] size/
  },
  {
    id: 'DEV-2', approved: false,
    note: 'Saved MongoDB password: the prototype says "The saved password is used" and shows a "Saved password kept" placeholder. The recorder cannot reuse a saved MongoDB password yet (only Redis can), so the built screen says "Type it again to check the connection". Changing the words to match would say something untrue. The same holds for the SQL Server whole-connection form after a login was recorded: the recorder keeps that password in a locked file the app cannot read, so the form does not claim one is saved.',
    scope: (state) => state.title === 'MongoDB' || state.title === 'SQL Server',
    kinds: ['form fields', 'visible text lines'],
    pattern: /Password \(optional\)|Saved password kept|The saved password is|"label":"Password","type":"password","required":false,"readonly":false,"placeholder":"[^"]*","invalid":null/
  },
  {
    id: 'DEV-3', approved: false,
    note: 'Open the folder: the prototype cannot open a folder, so it shows a grey "Prototype only" note. The built screen really opens the folder and says "Opened" with the path, in the green result style.',
    scope: (state) => lastStep(state) === 'Open the folder',
    kinds: ['visible text lines', 'element styles'],
    pattern: /Prototype only\. In the real app this opens|Opened\. [A-Z]:|r-ico\[0\] (color|borderTopColor)|r-acts\[0\] size|^"(div#res|div\.pop-body|div\.pop-foot)\[0\] size: \d+x\d+"$/
  },
  {
    id: 'DEV-4', approved: false,
    note: 'Extra Windows counters: the built count ("1 of 1") updates as soon as a counter is typed; the prototype repaints its count only on the next change elsewhere on the screen, so it still shows "0 of 1".',
    scope: (state) => /Counters/.test(JSON.stringify(state.path ?? [])),
    kinds: ['controls in order', 'form fields', 'visible text lines'],
    pattern: /Extra Windows counters new .* \d of 1|^"\d+ of \d+"$/
  },
  {
    id: 'DEV-5', approved: false,
    note: 'SQL "No access" card: the prototype names the login ("The login blackbox_reader can sign in but cannot read the health numbers. Give it access, or change the whole connection if the server or login is wrong."). The recorder does not report which login it uses, so the built card says only "The login cannot read the health numbers." until the person has typed a connection in this same visit.',
    alias: [{ from: /^SQL Server No access The login blackbox_reader can sign in but cannot read the health numbers\. Give it access, or change the whole connection if the server or login is wrong\.$/, to: () => 'SQL Server No access The login cannot read the health numbers.' }],
    scope: (state) => state.fixture?.prob === 'sqlperm' || state.fixture?.data === 'many',
    kinds: ['controls in order', 'visible text lines', 'element styles'],
    pattern: /The login (blackbox_reader can sign in but cannot read the health numbers\. Give it access, or change the whole connection if the server or login is wrong|cannot read the health numbers)\.|^"span\.card-line\[\d+\] size: \d+x\d+"$/
  },
  {
    id: 'DEV-6', approved: false,
    note: 'SQL sign-in method: the prototype says how the recorder signs in ("Windows login." on the card, "the recorder’s Windows login" on the screen). The recorder keeps that in a locked file the app cannot read, so the built screen shows the method only after the person has just set it up in this visit, and says "Not read" until then. The same holds for the "Passed. Connected as the recorder’s Windows login..." line after Check connection: the built line says "Passed. Connection works."',
    alias: [{ from: /^SQL Server Recording (Windows login\. |Saved SQL login\. )Reads the basic health numbers\.$/, to: () => 'SQL Server Recording Reads the basic health numbers.' }],
    kinds: ['controls in order', 'visible text lines', 'element styles'],
    pattern: /SQL Server Recording (Windows login\. |Saved SQL login\. )?Reads the basic health numbers\.|^"((Windows login\. |Saved SQL login\. )?Reads the basic health numbers\.)"$|^"(the recorder’s Windows login|saved SQL login|Not read|The usual health checks\.( Read with a SQL login\.)?)"$|^"Read with a SQL login\."$|^"Passed\. (Connected as the recorder’s Windows login\. Read the server version only\. Nothing was changed\.|Connection works\.) Checked [^"]*"$|^"(span\.card-line|details\.wz-figs|p\.hint)\[\d+\] size: \d+x\d+"$/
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
    id: 'DEV-13', approved: false,
    note: 'Knock-on of the wording deviations DEV-2, DEV-5, DEV-6 and DEV-7: when a line is longer or shorter than the prototype’s, it can wrap onto another row at 390 px, so the boxes around it are taller or shorter. This covers only box sizes, and only in a state where one of those deviations already applies. Colours, fonts and order are never covered by it.',
    after: ['DEV-2', 'DEV-5', 'DEV-6', 'DEV-7', 'DEV-15', 'DEV-16'],
    kinds: ['element styles'],
    pattern: /^"[^"]+ size: \d+x\d+"$/
  },
  {
    id: 'DEV-17', approved: false,
    note: 'SQL Server guide, "I did it, check again" when the check finds a different problem (no login with that name): the prototype goes back to step 1 but keeps the earlier "Copy script" tick, so it shows a "Next" button although the new script was not copied yet. The built guide starts that step fresh: only "Copy script" (primary) and "Change the whole connection" are shown until the new script is copied. This covers only the "Next" button and its text line, only in that state.',
    scope: (state) => state.fixture?.prob === 'sqlperm' && state.fixture?.outcome === 'other' && state.title === 'SQL Server' && (state.path ?? []).some((s) => s.name === 'I did it, check again'),
    kinds: ['controls in order', 'visible text lines'],
    pattern: /^\{"role":"button","name":"Next","disabled":false,"expanded":null,"checked":null,"selected":null\}$|^"Next"$|^"New problem: [^"]*"$/
  },
  {
    id: 'DEV-16', approved: false,
    note: 'Saved connection, then typing: in the prototype the Redis or MongoDB password label ("Password (optional)") and its hint are painted when a saved connection is picked and are not painted again when typing over that connection ends it ("This is now a new connection."). The built form repaints at once, so the label reads "Password" and the hint "Redis/MongoDB refused the saved login. Type the new password." again, as it does before any saved connection is picked. The built screen is consistent; the prototype is stale until its next repaint.',
    scope: (state) => ['redis', 'mongo'].includes(state.fixture?.prob) && (state.path ?? []).some((s) => s.group?.name === 'Use a saved connection') && (state.path ?? []).some((s) => s.action === 'fill'),
    kinds: ['controls in order', 'form fields', 'visible text lines'],
    pattern: /^\{"role":"textbox","name":"Password( \(optional\))?","disabled":false,"expanded":null,"checked":(null|false),"selected":null\}$|^\{"label":"Password( \(optional\))?","type":"password","required":false,"readonly":false,"placeholder":"","invalid":null\}$|^"Password( \(optional\))?"$|^"(Redis|MongoDB) refused the saved login\. Type the new password\."$/
  },
  {
    id: 'DEV-15', approved: false,
    note: 'Why a check failed: the app says it with the sentence the server sends for that reason (for example "The sign-in works, but this login is missing a right the Blackbox needs to read. A server admin has to grant it."). The prototype uses its own short sentences ("Still not allowed to read the numbers the recorder reads.", "New problem: SQL Server has no login with this name."). The server’s sentence is the true one for the real answer, and it carries details a canned line cannot (the time-out, the VPN hint). Only the wording of that one line differs.',
    scope: (state) => /^(SQL Server|MongoDB|Redis)$/.test(state.title ?? ''),
    kinds: ['visible text lines'],
    pattern: /^"Failed\. [^"]* Checked [^"]*"$|^"(Still |New problem: )[^"]*"$|^"(The sign-in works, but this login[^"]*|[A-Za-z ]+ was reached, but it refused the sign-in\.[^"]*)"$/
  },
  {
    id: 'DEV-14', approved: false,
    note: 'Prototype width at 390 px: the prototype’s Redis and MongoDB forms are 359 px wide (a box inside them cannot shrink below its own content), one pixel more than the page column of 358 px. Built keeps the column at 358 px. One hint line therefore wraps one word earlier in the built screen. Matching it would mean copying a layout slip that the prototype itself has.',
    scope: (state) => String(state.viewport) === '390' && /^(Redis|MongoDB)$/.test(state.title),
    kinds: ['element styles'],
    pattern: /^"(div\.detail-wrap|div\.fields|div\.fld|span\.hint)\[\d+\] size: 35[89]x\d+"$/
  },
  {
    id: 'DEV-12', approved: false,
    note: 'Another server, real data: because DEV-7 shows SQL "off" as a setting the other Blackbox reported (not a problem to fix), nothing needs the person: the headline reads "Nothing needs you now", no card is red, the cards keep their normal order, and the "Copy a note for the server admin" button is not offered. The prototype shows SQL as a problem and puts it first. Every difference on these overview screens (order, sizes, colours, the missing note button) follows from that one change.',
    scope: (state) => state.fixture?.who === 'other' && state.fixture?.data === 'real' && state.fixture?.prob === 'none' && (state.title === 'Blackbox host row' || /needs you/.test(state.title ?? '')),
    kinds: ['headings in order', 'controls in order', 'visible text lines', 'element styles', 'nested scroll areas', 'container type', 'details and summaries'],
    pattern: /./
  },
  {
    id: 'DEV-8', approved: false,
    note: 'Text of the heaviest queries: the prototype lets you tick it. The built panel shows it switched off and unchangeable, with a note that it is changed elsewhere, because the server refuses to change it here until a security review has cleared it (query text can show what people typed).',
    scope: (state) => state.title === 'SQL Server',
    kinds: ['controls in order', 'visible text lines', 'element styles'],
    pattern: new RegExp('^\\{"role":"checkbox","name":"Text of the heaviest queries|This one is changed in the Place a Blackbox pop-up\\. It cannot be changed here yet\\.|' +
      size('div\\.detail-wrap', 'details\\.cap', 'div\\.cap-body', 'div\\.wz-groups', 'div\\.wz-list', 'div\\.wz-row', 'div\\.pop-body'))
  },
  {
    id: 'DEV-9', approved: false,
    note: 'The SQL access script ("Give the login access" and its two version screens): the prototype shows a short made-up script for the login "blackbox_reader". The built screen shows the real script the app gives for the recorder\'s own service login (it creates the login when missing, then grants it), which is longer, so the script box also scrolls.',
    scope: (state) => /Give the login access|Create the login|Copy a note for the server admin/.test(JSON.stringify(state.path ?? [])),
    kinds: ['visible text lines', 'nested scroll areas', 'element styles'],
    pattern: /^"(-- |GRANT |IF NOT EXISTS|CREATE LOGIN|    CREATE LOGIN|- SQL Server: )|^\[\d+,\d+\]$|^"[^"]+\[\d+\] size: \d+x\d+"$/
  },
  {
    id: 'DEV-10', approved: false,
    note: 'Typing over a saved Redis connection, or testing it with no password typed (the prototype tests the refused saved password again and says it still refuses it; the built form asks for the password first): the prototype repaints only the hint, so its label still says "Password (optional)" with "The saved password is not used". The built form repaints at once: the label becomes "Password" and the hint says Redis refused the saved password.',
    alias: [{ when: (fixture, steps) => fixture.data === 'many' && (steps ?? []).some((step) => /^Redis Refused/.test(step.name ?? '')) && (steps ?? []).some((step) => step.name === 'Port'),
      from: /^Password \(optional\)$/, to: () => 'Password' }],
    scope: (state) => state.title === 'Redis',
    kinds: ['controls in order', 'form fields', 'visible text lines'],
    pattern: /Password( \(optional\))?"|The saved password is not used\. Type one if it is needed\.|Redis refused the saved password\. Type the new password\.( Ask whoever runs Redis if you are not sure\.)?|Leave it empty if Redis has no password\. Ask whoever runs Redis if you are not sure\.|Redis still refuses the saved password\. Type the new password\.|Failed\. Redis still refuses the saved password\. Type the new password\. Checked [^"]*|Type the password\./
  },
  {
    id: 'DEV-11', approved: false,
    note: 'MongoDB whole-connection form: after the person picks a saved connection, the prototype rewrites the screen\'s opening line to that connection\'s address ("Nothing answered at mongo01:27017."), as if the recorder had already switched to it. The built screen keeps saying what the recorder is really reading now (localhost:27017) until the connection is saved.',
    scope: (state) => state.title === 'MongoDB',
    kinds: ['visible text lines'],
    pattern: /^"Nothing answered at [^"]*:\d+\. MongoDB may be switched off\. Ask whoever runs it to start it\. This could also be the wrong address or port\."$/
  },
  {
    id: 'LIM-7', approved: false, limit: true,
    note: 'NOT EXERCISED: "Copy a note for the server admin" for SQL on another server. The built app does not call SQL "off" on another server a problem (DEV-7, DEV-12), so it offers no note button there to follow. The note itself is exercised on the "many problems" fixtures.',
    applies: (fixture, steps) => fixture.who === 'other' && fixture.data === 'real' && fixture.prob === 'none' && (steps ?? []).some((step) => step.name === 'Copy a note for the server admin')
  },
  {
    id: 'LIM-6', approved: false, limit: true,
    note: 'NOT EXERCISED: the whole-connection form reached from the SQL "No access" card. The prototype pre-fills the current server and login (sql01 / blackbox_reader); the app cannot read them from the recorder, so the form starts empty and the typed steps cannot follow the same path.',
    applies: (fixture, steps) => (steps ?? []).some((step) => /^SQL Server No access/.test(step.name ?? '')) && (steps ?? []).some((step) => step.name === 'Change the whole connection')
  },
  {
    id: 'LIM-1', approved: false, limit: true,
    note: 'NOT EXERCISED: the case screen "add Redis" is a proposal; the built app has no route behind it yet.',
    applies: (fixture) => fixture.screen === 'case'
  },
  {
    id: 'LIM-2', approved: false, limit: true,
    note: 'NOT EXERCISED: another server whose Blackbox reports a Redis/MongoDB problem, or a made-up data set. A remote Blackbox sends no Redis or MongoDB facts, so the test cannot make the built app show them.',
    applies: (fixture) => fixture.who === 'other' && (fixture.data !== 'real' || ['redis', 'mongo'].includes(fixture.prob))
  },
  {
    id: 'LIM-3', approved: true, limit: true,
    note: 'NOT EXERCISED: "service not running" followed by a changed answer. (1) "Fixed": the test stub cannot make the recorder start between two readings. (2) "Another problem": the prototype then shows a "Run it as administrator" step with "Windows said access is denied." Unravis only re-reads the recorder after "I did it, check again"; it cannot see what PowerShell printed, so the built guide stays on "Start the Blackbox service" and says the service is still not running. Only the "same problem" answer is compared. Approved by nachi on 5 Dec 2026 22:00 UTC (cmsg_0154i2a1DFEjyop1DCimMhQM8FzYR3D5dqB7ZuoSQxZmw2): approved, plus a backlog item: an access-denied hint on the start step.',
    applies: (fixture) => fixture.prob === 'service' && fixture.outcome !== 'same'
  },
  {
    id: 'LIM-4', approved: false, limit: true,
    note: 'NOT EXERCISED: "many problems" with a different disk answer after the check. The test stub cannot give the recorder a second, different disk reading.',
    applies: (fixture) => fixture.data === 'many' && fixture.outcome === 'other'
  },
  {
    id: 'LIM-5', approved: false, limit: true,
    note: 'NOT EXERCISED: ticking "Text of the heaviest queries" and choosing its length. The server refuses that change from this screen until a security review clears it (see DEV-8), so the steps after it cannot run.',
    applies: (fixture, steps) => (steps ?? []).some((step) =>
      (/^Text of the heaviest queries/.test(step.name ?? '') && step.action !== 'observe') || step.name === 'Longest text kept per query')
  }
];
