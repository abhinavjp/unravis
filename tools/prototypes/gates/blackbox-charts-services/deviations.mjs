// The differences of the built Windows services lane from the approved prototype, numbered as in the pull request (BL-1008 P-11,
// "Deviations from the approved prototype"). The owner accepted DEV-2, DEV-2-KNOCK-ON, DEV-3, DEV-5, DEV-7 to DEV-12 on 29 Dec 2026
// (cmsg_01DwkXosespyiK2P96Piv7XHEwMDEwL5P1f3ocbySwc9bR, decision round ws3-decisions R8); DEV-1 and DEV-4
// were accepted on 31 Dec 2026 (cmsg_01DwkXosespyiK2P96Piv7XHSiCnzopBbaAS867JRbNXUu, "APPROVE chart only": the chart merges, the case lanes
// and the "None installed" message follow later in BL-1008e and BL-1008f). An entry
// with a scope covers only the differences it names in the states it names; an entry with no scope is a difference no fixture shows.
export const deviations = [
  { id: 'DEV-1', approved: true, note: 'Unavoidable now: Timeline lanes and Choose lanes, the Investigation timeline group "Windows services" (the lane and "A Windows service stopped"), are not built. That timeline draws the series a case imported from a recording, and the services group is not imported into cases yet. Backlog: BL-1008e (case import of the services series and its two timeline lanes). No fixture.' },
  {
    id: 'DEV-2', approved: true,
    note: 'Reuse of a shared part: at 390 px the range control (and the zoom words with "Back to the wider range") stay in the pop-up\'s own tool row, above the lane, instead of moving into the body; the range control is the pop-up\'s own (contract: reuse allowed), and the tool row is the same in every view of the charts. "Only changed services" is in the lane\'s body as drawn. Both tool rows are left out of the picture.',
    scope: (state) => state.viewport === '390',
    kinds: ['controls in order', 'visible text lines', 'element styles'],
    pattern: /^"div\.tools\[0\] size: \d+x\d+"$|^\{"role":"button","name":"(Last hour|6 hours|24 hours|Back to the wider range)"[,}]|^"(Last hour|6 hours|24 hours|Back to the wider range)"$|^"Zoomed to [\d:]+ to [\d:]+"$|^"Zoomed to [\d:]+ to [\d:]+ ?Back to the wider range"$|^"Last hour ?6 hours ?24 hours ?Only changed services"$|^"Only changed services"$/
  },
  {
    id: 'DEV-2-KNOCK-ON', approved: true, after: ['DEV-2'],
    note: 'With DEV-2, where the prototype\'s 390 px tool row also holds "Back to the wider range" (a zoomed range), its body has one more outlined button before the lane, so the lane\'s own buttons are counted one place later on that side.',
    scope: (state) => state.viewport === '390',
    kinds: ['element styles'],
    pattern: /^"button\.btn\[\d+\] /
  },
  { id: 'DEV-3', approved: true, note: 'Reuse of a shared part (a note, no difference is excused by it): the contract allows the pop-up\'s own range control to stand for the prototype\'s three chips, so the pop-up\'s buttons (Last 15 min, Last hour, Last 6 hours, Last 24 hours, Last 7 days, Custom), its zoom and its "Back to the wider range" are used, with "Zoomed to ... to ..." beside them. At 1440 px all of it is outside the compared lane; at 390 px DEV-2 lists what differs.' },
  { id: 'DEV-4', approved: true, note: 'Unavoidable now: "None installed" is shown when the recorder wrote a services reading with no row (an added name was not found). A recorder that found none of the default services and has no added name writes no services reading at all (the group is "not applicable", said once in its own log), and the series route cannot tell that from an older recorder, so that lane reads "Not recorded on this server". The route has to say why the group is quiet first. Backlog: BL-1008f. No fixture.' },
  { id: 'DEV-5', approved: true, note: 'Our decision: readings the prototype has no state for. A change whose earlier state is unknown (no earlier reading of the same recorder run in the range) reads "changed to <state>"; a change time that moved while the state stayed the same and no restart was counted (the route sends restart false and no "from") reads "left <state> and came back between two readings"; where the charts have no Blackbox status to open (Unravis Lite) there is no "Open Blackbox status" button. No fixture.' },
  { id: 'DEV-7', approved: true, note: 'Our decision: the keyboard note ("Tab reaches each service and each mark ...") is shown once the keyboard reaches a service name or a mark; the prototype shows it in its Keyboard toolbar state. The keyboard fixture reaches it the same way on both sides.' },
  { id: 'DEV-8', approved: true, note: 'Our decision (REQ-021): each piece of a bar has a tooltip with its word and Windows\' number beside it ("stopped (Windows\' state number 1)"); the prototype pieces have none. A title is not drawn, so no fixture shows it.' },
  { id: 'DEV-9', approved: true, note: 'Reuse of a shared part (a note, no difference is excused by it): the lane is in the existing charts pop-up, a dialog like the prototype\'s panel (which the gate names a dialog), wider than the prototype\'s 1040 px panel (the lane keeps the prototype\'s card width), with the pop-up\'s own header, help strip and tool row and no "Close charts" footer (the pop-up closes with its x and Esc). None of it is inside the compared lane.' },
  { id: 'DEV-10', approved: true, note: 'Our decision: in an error the pop-up\'s own error line, which carried a second "Try again", is not shown in What happened, so one error and one "Try again" remain: the lane\'s card, as drawn. A refusal with no reason of its own (the fixture\'s HTTP 500) adds no sentence to the card, exactly as the drawing; only a specific reason (the server\'s own words, a rate limit, Unravis not answering) is written under the card\'s heading, which no fixture shows. Inside the compared lane nothing differs.' },
  {
    id: 'DEV-12', approved: true,
    note: 'Unavoidable now: the prototype file embeds IBM Plex Sans at 400 and 600 only, so a line it styles 500 ("At most 8 added names." under "How to add a service") is drawn at 400 there; the app bundles the 500 face and draws it at its real weight. Both sides compute the same style (500); only the drawn letters differ, by a few pixels at the end of that line, so the picture of that open fold is not compared.',
    scope: (state) => state.fixture.state === 'empty' && (state.path ?? []).some((step) => step.name === 'How to add a service'),
    kinds: ['picture'],
    pattern: /(?!)/,
    everything: () => true
  },
  { id: 'DEV-11', approved: true, note: 'Our decision: the prototype has no state for a cut change list. When the series route kept only the newest 100 changes (serviceChangesTruncated), a note under the bars says "Showing the newest N changes. Older changes in this range are not listed: zoom in to a shorter range to see them.", "All changes (newest N)" names the cut, and the counts made from the changes say "at least". No fixture: the prototype\'s data never reaches 100 changes.' }
];
