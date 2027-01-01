// Differences from web/prototype/blackbox-status-charts-PROTOTYPE.html that are written down on purpose.
// Each one is listed in the report with the states it touches and stays unapproved until nachi approves it
// (set `approved: true` only after his answer, with the date in the note). Anything not covered here is a FAIL.
//
// A DEV entry covers differences the built screen really has (`kinds` + `pattern`, optional `alias` for a control whose
// name differs). A LIM entry (`limit: true`) names something the test cannot exercise: the state is listed as NOT EXERCISED,
// with its reason, and still needs approval. Neither kind hides a difference: the diff stays in the report.
const lastStep = (state) => state.path?.at?.(-1)?.name;
const size = (...names) => '^"(' + names.join('|') + ')\\[\\d+\\] size: \\d+x\\d+"$';

// HOTFIX-TRUST (BL-1208): the SQL form draws "Trust server certificate (this PC only)" only while the typed server is this PC; for another computer a note stands in its place.
// The typed server cannot be read from a captured state, so the screens where the form is on another computer are named by how the path got there: a server typed into
// Server name (the gate types db1 or nosuch), the "No access" card (its form opens on the denied server, sql01), or a saved connection of another computer picked by name.
const sqlFormScreen = (state) => String(state.screenId).startsWith('sql-server-form-use-a-saved-connection');
const sqlOnAnotherComputer = (state) => sqlFormScreen(state) && (state.path ?? []).some((step) => step?.action === 'fill' && step?.name === 'Server name'
  || /^SQL Server No access/.test(step?.name ?? '') || /^(Orders reporting|Billing server) \(example\)/.test(step?.name ?? ''));
const trustBoxNote = String.raw`Trust server certificate works only for SQL Server on this PC\. For this server, its certificate must be trusted by this PC: install the server.s certificate \(or the authority that issued it\) on this PC, then press Test only\.`;

const opensAdminNote = (state) => (state.path ?? []).some((step) => step?.action === 'click' && step?.name === 'Copy a note for the server admin');
export const deviations = [
  {
    id: 'DEV-1', approved: true,
    note: 'The host row keeps its existing "More about this recorder" fold (Apply, Snapshot, Remove, Diagnostics and the other recorder tools). Removing the fold would take those tools out of the app. Approved by nachi on 5 Dec 2026 22:00 UTC (cmsg_0154i2a1DFEjyop1DCimMhQM8FzYR3D5dqB7ZuoSQxZmw2): keep the fold, update the prototype. Also approved by nachi on 7 Dec 2026 21:07 UTC (cmsg_0154i2a1DFEjyop1DCimMhQMPEc3771HTj5XHpsjaacevX) and on 8 Dec 2026 07:55 UTC (cmsg_0154i2a1DFEjyop1DCimMhQM2cNtWEtUTgw8Soen27mThP): the new Open charts button sits in the row, and the boxes that follow the row’s container width (the button row, and on a phone the 44 px tall Open status button) may differ by a few pixels (the app’s row is 433 px against 526 px at 1440 and 325 px against 332 px at 390). The prototype now draws the fold with the recorder tools as inert buttons; opened in the app, the fold shows the existing recorder panel (status facts, the connections list and the saved-connection pickers), which the status prototype does not redraw.',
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
    id: 'DEV-20', approved: true,
    note: 'The "Check this PC" doctor buttons. The new doctor adds four buttons to the built status screen that the status prototype never drew: "Find out why" next to Open charts in the headline of the overview, "Check this PC" in the footer of the overview, "Not sure why? Check this PC" on the SQL Server screen, and "Not sure why it stopped? Check this PC" on the recorder screen when the recorder is not running. Only these four names, as a button and as a line of text, are covered; any other new or changed button or line is still a FAIL. Approved by nachi on 13 Dec 2026 09:18 UTC (answer DOC = A): "record the Check this PC buttons as approved differences (deviations), same pattern as the 12 approved for the doctor; re-baseline under BL-1110 due 19 Dec". The prototype is to be redrawn under BL-1110 by 19 Dec 2026, and this entry goes away then.',
    // The doctor buttons appear wherever the status screens appear. Nothing in the evidence shows them on the case guide.
    scope: (state) => state.screenId !== 'case' && (state.fixture?.screen ?? 'status') === 'status',
    kinds: ['controls in order', 'visible text lines'],
    pattern: /^(\{"role":"button","name":"(Find out why|Not sure why\? Check this PC|Not sure why it stopped\? Check this PC|Check this PC)",[^{}]*\}|"(Find out why|Not sure why\? Check this PC|Not sure why it stopped\? Check this PC|Check this PC)")$/
  },
  {
    id: 'DEV-21', approved: true,
    note: 'What the DEV-20 buttons push around, only in screens where one of those four buttons is shown. The extra button makes the button row wrap onto two lines, so the boxes around it change size: the button row, the headline and its two text boxes, the footer row and pop-up body, the detail box, and the "quiet" link buttons beside it (display, size and alignment). The screenshot is also different in those screens, because it shows the extra button. Only sizes and the row layout are covered. Colours, fonts and the order of controls are never covered, and a size entry that the evidence shows also happens in screens without a doctor button (for example the 12 px "Show more" fold, the restart wizard boxes, and a few headline and detail heights) is left as a FAIL, except that the exact pairs a doctor button causes are covered: a "quiet" button compared with its neighbour after the numbering shifts by one (font size 13 or 14 px, line height 19.5 or 21 px, any other value stays a FAIL), and the taller dialog needing its own scroll area (nested scroll areas 0 to 1, nothing else). The detail box and pop-up body sizes no longer carry a list of excluded sizes (978x714, 978x462, 358x3331, 358x4014): those came from earlier evidence of the same sizes in screens without a doctor button, which `after: DEV-20` already prevents. Approved together with DEV-20 by nachi on 13 Dec 2026 09:18 UTC (answer DOC = A); decided by Opus within that approval. Re-baseline under BL-1110 due 19 Dec 2026. At 390 px the Open status button is 148 px wide beside the doctor button \'Find out why\' (the prototype draws it 303 px wide, alone). Approved by nachi on 14 Dec 2026 18:24 UTC (cmsg_0154i2a1DFEjyop1DCimMhQM36tHUmC6ZhfqGgei7W2mkv): approved.',
    after: ['DEV-20'],
    scope: (state) => state.screenId !== 'case' && (state.fixture?.screen ?? 'status') === 'status',
    kinds: ['element styles', 'picture', 'nested scroll areas'],
    pattern: new RegExp('^(\\[null,null\\]|\\[0,1\\]|"(' + [
      'div\\.hl-act\\[0\\] (flexWrap|justifyContent): [\\w-]+',
      'div\\.hl-act\\[0\\] size: \\d+x\\d+',
      'button\\.btn\\.quiet\\[[0-3]\\] (display|justifyContent): [\\w-]+',
      'button\\.btn\\.quiet\\[[0-3]\\] size: \\d+x\\d+',
      'button\\.btn\\[0\\] size: (303|311|148)x44',
      'button\\.btn\\.quiet\\[[0-3]\\] (fontSize: 1[34]px|lineHeight: (19\\.5|21)px)',
      '(div\\.hl-txt|h3#hl|p#hsub|p\\.ok-line|div\\.good\\.headline|div\\.bad\\.headline)\\[0\\] size: \\d+x\\d+',
      '(div\\.pop-foot|div\\.foot-row)\\[0\\] size: \\d+x\\d+',
      'div\\.detail-wrap\\[0\\] size: \\d+x\\d+',
      'div\\.pop-body\\[0\\] size: \\d+x\\d+'
    ].join('|') + ')")$')
  },
  {
    id: 'DEV-21b', approved: true,
    note: 'The 390 px height knock-on of the DEV-20 doctor button in the overview headline: with the approved Coverage button the built headline has one more stacked button than the prototype ("Find out why"), so the warning headline is 52 px taller (219 to 271, and 238 to 290 where its text wraps once more). Only those heights of the warning headline, only at 390 px, only on the overview and only after DEV-20 was used in that state; the button row itself is covered by DEV-21. Approved by the owner on 17 Dec 2026 13:54 UTC (cmsg_01VVUHoHEyyvssnDwyqE3iAcCgXbGBgMLsfmANZPTMVupT, "Yes go ahead"), answering whether to accept this 52 px at 390 px (BL-1200) and run the sign-off. Re-baseline under BL-1110 due 19 Dec 2026.',
    after: ['DEV-20'],
    scope: (state) => state.screenId === 'overview' && String(state.viewport) === '390',
    kinds: ['element styles'],
    pattern: /^"div\.headline\.warn\[0\] size: 358x(219|271|238|290)"$/
  },
  {
    id: 'DEV-22', approved: true,
    note: 'Covered as the knock-on layout of DEV-21: the button row in the overview headline (div.hl-act) is now a wrapping row everywhere, because the same change that added the doctor buttons made it one for every screen. On the overview of another server no new button is shown (there is no doctor button there), so DEV-20 never fires and DEV-21 never applies, yet the row’s style still differs (flexWrap and justifyContent). Only those four style entries are covered; sizes, colours and fonts are not. Approved through nachi’s DOC answer of 13 Dec 2026 09:18 UTC (DOC = A); decided by the coordinator session on 13 Dec 2026. Re-baseline under BL-1110 due 19 Dec 2026.',
    scope: (state) => state.fixture?.who === 'other' && /^overview/.test(state.screenId),
    kinds: ['element styles'],
    pattern: /^"div\.hl-act\[0\] (flexWrap: (nowrap|wrap)|justifyContent: (normal|flex-end))"$/
  },
  {
    id: 'DEV-22b', approved: true,
    note: 'The size part of DEV-22, on a phone only (390 px): the same wrapping row changes the size of the row (div.hl-act), the headline box (div.good.headline) and the width of the Open status button (303 or 311 px wide, 44 px tall) by a few pixels, because the empty chart note used to share the row with the button and now wraps. At 1440 these sizes stay a FAIL. It covers the sizes seen now and those after the separate app fix for the blank row. Same approval and re-baseline as DEV-22 (DOC = A, 13 Dec 2026 09:18 UTC; BL-1110 due 19 Dec 2026).',
    scope: (state) => state.fixture?.who === 'other' && /^overview/.test(state.screenId) && String(state.viewport) === '390',
    kinds: ['element styles'],
    pattern: /^"(div\.hl-act\[0\] size: \d+x\d+|div\.good\.headline\[0\] size: \d+x\d+|button\.btn\[0\] size: (303|311)x44)"$/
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
    id: 'DEV-23', approved: true,
    note: 'After Test only on the SQL saved-connection form the built dialog scrolls the failed or passed result into view (a 274 px scroll); the prototype\'s screenshot shows the form unscrolled. Only the picture is covered, and only for that last step. Approved by nachi on 13 Dec 2026 12:25 UTC (cmsg_0154i2a1DFEjyop1DCimMhQMToUa52iApQsWrFQYKctsZB), who left this decision to the builder on the grounds of UI, UX and performance best practice and no user friction: a person who presses Test only must see the result, so the app scrolls it into view. Re-baseline under BL-1110 due 19 Dec 2026.',
    scope: (state) => String(state.screenId).startsWith('sql-server-form-use-a-saved-connection') && (lastStep(state) ?? state.path?.at?.(-1)) === 'Test only',
    kinds: ['picture'],
    pattern: /^\[null,null\]$/
  },
  {
    id: 'DEV-24', approved: true,
    note: 'The built demo data names the sample saved connections "Billing server (example)" and "This PC (SQL Express) (example)", where the prototype\'s sample has no "(example)" suffix. It shows in the notice "Replaced what you typed with <name>." on the SQL Server saved-connection form, in the saved-connection select (picture) and, at 390 px, one extra wrapped notice line (see DEV-24b). Only that label and its picture/size consequences on that screen are covered. Approved by nachi on 14 Dec 2026 18:24 UTC (cmsg_0154i2a1DFEjyop1DCimMhQM36tHUmC6ZhfqGgei7W2mkv, "Approved man. Go ahead", option B in the rc.91 release decision, as relayed by the coordinator). Re-baseline under BL-1110 due 19 Dec 2026.',
    // Only where the person picked a saved connection whose name carries the label: the path names it, so any other picture difference on this screen stays a FAIL.
    scope: (state) => String(state.screenId).startsWith('sql-server-form-use-a-saved-connection') && (state.path ?? []).some((step) => /\(example\)/.test(step?.name ?? '')),
    kinds: ['visible text lines', 'picture'],
    pattern: /^("Replaced what you typed with (Billing server|This PC \(SQL Express\)) \(example\)\."|"Replaced what you typed with (Billing server|This PC \(SQL Express\))\."|\[null,null\])$/
  },
  {
    id: 'DEV-24b', approved: true,
    note: 'The 390 px size consequence of the "(example)" label in DEV-24: the longer notice wraps one more line, so the detail box, field list, field and hint grow. Only those four sizes, only at 390 px, only on the SQL Server saved-connection form and only after DEV-24 was used in that state. At 1440 these sizes stay a FAIL. Approved by nachi on 14 Dec 2026 18:24 UTC (cmsg_0154i2a1DFEjyop1DCimMhQM36tHUmC6ZhfqGgei7W2mkv, "Approved man. Go ahead", option B in the rc.91 release decision, as relayed by the coordinator). Re-baseline under BL-1110 due 19 Dec 2026.',
    after: ['DEV-24'],
    scope: (state) => String(state.screenId).startsWith('sql-server-form-use-a-saved-connection') && String(state.viewport) === '390',
    kinds: ['element styles'],
    pattern: /^"(div\.detail-wrap|div\.fields|div\.fld|span\.hint)\[0\] size: \d+x\d+"$/
  },
  {
    id: 'DEV-26', approved: true,
    note: 'The "Trust server certificate (this PC only)" box is drawn by the prototype for every server. The built form draws it only while the typed server is this PC (BBC-06: skipping the certificate check is for this PC only); for another computer a note stands in its place ("Trust server certificate works only for SQL Server on this PC. For this server, its certificate must be trusted by this PC: install the server\u2019s certificate (or the authority that issued it) on this PC, then press Test only."). Reason: the box was drawn and could be ticked for another computer, the tick was never sent, and the failure then told the person to tick it (BL-1208, found live by the owner). Only the box, its hint line and the note are covered, only on the SQL Server form, and only where the typed server is another computer. The exact visual (box hidden, note shown) is Claude\u2019s design under the owner\u2019s hotfix brief of 18 Dec 2026 11:20 UTC (cmsg_01VVUHoHEyyvssnDwyqE3iAcVPnpvggKwBoG7LxvBqFfPY: never tell a person to do what they already did; make insecure configuration impossible by accident). Approved by nachi on 18 Dec 2026 18:08 UTC (cmsg_01VVUHoHEyyvssnDwyqE3iAcCxP1dDpFvULn12GZ7boy72): "Approve the hidden box for this hotfix under the existing local-only certificate policy. Approval is limited to DEV-26, DEV-26b and LIM-4 as described." Not the final certificate UX. Covered by tools/e2e/specs/blackbox-status-trust-hotfix.spec.ts and web/tests/blackbox.status.advice.test.cjs.',
    scope: sqlOnAnotherComputer,
    kinds: ['controls in order', 'form fields', 'visible text lines', 'classed elements only in the prototype'],
    pattern: new RegExp('^(' + [
      String.raw`\{"role":"checkbox","name":"Trust server certificate \(this PC only\)","disabled":false,"expanded":null,"checked":(true|false),"selected":null\}`,
      String.raw`\{"label":"Trust server certificate \(this PC only\)","type":"checkbox","required":false,"readonly":false,"placeholder":"","invalid":null\}`,
      String.raw`"Trust server certificate \(this PC only\)"`,
      String.raw`"Skips the certificate check\. Off unless this PC is the server\. If ticked, it is written to the audit log\."`,
      '"' + trustBoxNote + '"',
      String.raw`"input#f-trust\[0\]"`
    ].join('|') + ')$')
  },
  {
    id: 'DEV-26b', approved: true,
    note: 'What DEV-26 pushes around, only in a state where DEV-26 already covers a difference: with one field fewer (and the note line in its place) the numbered elements after it shift (the field, hint and Show password boxes at those places), and the detail box, the field list, the More settings fold and its inner box are shorter or taller by the box and the note. Only those sizes, the numbering of the field, hint and Show password elements, and the note as a classed element. The picture of those states differs for the same reason. Awaits the owner\u2019s confirmation with DEV-26. Approved by nachi on 18 Dec 2026 18:08 UTC (cmsg_01VVUHoHEyyvssnDwyqE3iAcCxP1dDpFvULn12GZ7boy72), limited to DEV-26, DEV-26b and LIM-4; not the final certificate UX.',
    after: ['DEV-26'],
    scope: sqlOnAnotherComputer,
    kinds: ['element styles', 'classed elements only in the prototype', 'classed elements only in the built screen', 'picture'],
    pattern: new RegExp('^(' + [
      String.raw`"(div\.detail-wrap|div\.fields|details\.fold\.more-set|div\.more-in|div\.fld|label\.showpw|span\.hint|p\.hint)\[\d+\] (size: \d+x\d+|textAlign: (start|left))"`,
      String.raw`"(div\.fld|label\.showpw|span\.hint|p\.hint)\[\d+\]"`,
      String.raw`\[null,null\]`
    ].join('|') + ')$')
  },
  {
    id: 'DEV-25', approved: true,
    note: 'The Coverage window itself. The prototype draws a stand-in (a yellow "PROTOTYPE: the Coverage screen opens here." banner); the app opens the real Coverage screen (PR 1167, its own prototype approved on 8 Dec 2026, #814). What is compared is the door: the Coverage button in the status headline and in the head of the charts window (name, order, size) and the screen behind the window. The Coverage window is not compared; its own behaviour is covered by the bb-coverage and bb-coverage-case specs. Approved by the owner on 17 Dec 2026 08:14 UTC (cmsg_01VVUHoHEyyvssnDwyqE3iAc7ayETLHTU6fxk9m3UN4z9H): the approval covers "The Coverage button in the status banner and in the charts head" and excludes "The Coverage screen itself (approved 8 Dec, #814)" and "The Coverage and chart contents in this file (stand-ins)".',
    scope: (state) => (state.path ?? []).some((step) => step?.name === 'Coverage'),
    kinds: ['failed requests', 'picture', 'headings in order', 'controls in order', 'visible text lines', 'element styles', 'details and summaries', 'form fields'],
    everything: (state) => (state.path ?? []).some((step) => step?.name === 'Coverage'),
    pattern: /^$/
  },
  {
    id: 'DEV-27', approved: true,
    note: 'The Server details window itself (BL-1325). The prototype draws a stand-in; the app opens the real screen, which the owner approved on its own (cmsg_01VVUHoHEyyvssnDwyqE3iAc3xjCVwh7NCryzRNNTRjsNx) and which has its own tests (tools/e2e/specs/bb-server-details.spec.ts). The owner chose "Check it separately, like Coverage" on 24 Dec 2026 17:00 UTC (decision card cmsg_01VVUHoHEyyvssnDwyqE3iAcH7t9wa9eUHt3gw75STbFea). What is compared is the door: the "Server details" button in the status headline and the screen behind the window.',
    scope: (state) => (state.path ?? []).some((step) => step?.name === 'Server details'),
    kinds: ['failed requests', 'picture', 'headings in order', 'controls in order', 'visible text lines', 'element styles', 'details and summaries', 'form fields'],
    everything: (state) => (state.path ?? []).some((step) => step?.name === 'Server details'),
    pattern: /^$/
  },
  {
    id: 'DEV-28', approved: true,
    note: 'The size knock-on of the approved "Server details" button (BL-1325) in the overview headline of this PC. At 1440 px the button row is wider, so the headline text wraps (headline 84 to 100 px tall); at 390 px the button stacks, so the headline is 52 px taller. Approved by the owner on decision card cmsg_01VVUHoHEyyvssnDwyqE3iAcH7t9wa9eUHt3gw75STbFea, whose message said it covers the small size changes. Exact measured sizes only.',
    scope: (state) => state.fixture?.who === 'pc' && state.screenId === 'overview' && String(state.viewport) === '1440',
    kinds: ['element styles'],
    pattern: /^"(div\.headline\.warn\[0\] size: 938x(84|100)|div\.hl-txt\[0\] size: (478x47|356x66)|h3#hl\[0\] size: (478|356)x25|p\.ok-line\[0\] size: (478x20|356x39)|div\.hl-act\[0\] size: (349|471)x40)"$/
  },
  {
    id: 'DEV-28b', approved: true,
    note: 'DEV-28 on a phone (390 px).',
    scope: (state) => state.fixture?.who === 'pc' && state.screenId === 'overview' && String(state.viewport) === '390',
    kinds: ['element styles'],
    pattern: /^"(div\.headline\.warn\[0\] size: 358x(271|323|290|342)|div\.hl-act\[0\] size: 311x(176|228))"$/
  },
  {
    id: 'DEV-29', approved: true,
    note: 'The check command in the note for the server admin (BL-AUD-086). The app adds three lines before "Thank you.": "To find out what is wrong, open PowerShell as administrator on <server> and run:", "    unravis-blackbox doctor" and "It only reads and changes nothing. Please send me what it prints." The prototype note ends after the list of problems. The owner chose this on 25 Dec 2026 07:51 UTC (cmsg_01DwkXosespyiK2P96Piv7XHJiFEh9xUoYPyXztNwcjZCi, "Add the check command"), answering which way the note for another server\u2019s admin should go. The same note is copied on this PC\u2019s SQL "Ask a SQL server admin" step, so it is covered there too. Only those three lines, only in states that pressed "Copy a note for the server admin".',
    scope: opensAdminNote,
    kinds: ['visible text lines'],
    pattern: new RegExp('^"(' + [
      String.raw`To find out what is wrong, open PowerShell as administrator on [A-Za-z0-9._-]+ and run:`,
      String.raw`unravis-blackbox doctor`,
      String.raw`It only reads and changes nothing\. Please send me what it prints\.`
    ].join('|') + ')"$')
  },
  {
    id: 'DEV-29b', approved: true,
    note: 'What DEV-29 does to the picture, only in a state where DEV-29 already covers a difference: the note box shows the new lines where the prototype\u2019s note ends, so the pixels inside the note box differ. Checked by eye on Windows run 51831639491 (the changed box is the note, nothing else). Approved with DEV-29 (cmsg_01DwkXosespyiK2P96Piv7XHJiFEh9xUoYPyXztNwcjZCi).',
    after: ['DEV-29'],
    scope: opensAdminNote,
    kinds: ['picture'],
    pattern: /^\[null,null\]$/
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
  {
    id: 'LIM-4', approved: true, limit: true,
    note: 'NOT EXERCISED: "tick Trust server certificate on another computer". The prototype lets a person tick the box for any server; the built form has no box for another computer (see DEV-26), so the step cannot be taken. Only the path through the "No access" card, whose form opens on the denied server (another computer), ends on that step; the same step on this PC is still compared. Covered instead by tools/e2e/specs/blackbox-status-trust-hotfix.spec.ts (another computer: no box, a note, never a tick sent; this PC: the tick is offered and sent) and web/tests/blackbox.status.advice.test.cjs (every kind and state: a failure never asks for what is already done). The exact visual is Claude\u2019s design under the owner\u2019s hotfix brief of 18 Dec 2026 11:20 UTC (cmsg_01VVUHoHEyyvssnDwyqE3iAcVPnpvggKwBoG7LxvBqFfPY) and awaits the owner\u2019s confirmation. Approved by nachi on 18 Dec 2026 18:08 UTC (cmsg_01VVUHoHEyyvssnDwyqE3iAcCxP1dDpFvULn12GZ7boy72), limited to DEV-26, DEV-26b and LIM-4; not the final certificate UX.',
    applies: (fixture, steps) => steps.some((step) => /^SQL Server No access/.test(step?.name ?? '')) && steps.some((step) => step?.action === 'click' && /^Trust server certificate \(this PC only\)/.test(step?.name ?? ''))
  },
];
