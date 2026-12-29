// The differences of the built Windows services lane from the approved prototype, numbered as in the pull request (BL-1008 P-11,
// "Deviations from the approved prototype"). None is approved yet: the owner decides each one. An entry with a scope covers only the
// differences it names in the states it names; an entry with no scope is a difference no fixture shows.
export const deviations = [
  { id: 'DEV-1', approved: false, note: 'Timeline lanes and Choose lanes: the Investigation timeline group "Windows services" (the lane and "A Windows service stopped") is not built. That timeline draws the series a case imported from a recording, and the services group is not imported into cases yet (not buildable as drawn; backlog item). No fixture.' },
  {
    id: 'DEV-2', approved: false,
    note: 'At 390 px the range buttons and "Only changed services" stay in the pop-up\'s own tool row, above the lane, instead of moving into the body: the range control is the pop-up\'s own (contract: reuse allowed), and the tool row is the same in every view of the charts.',
    scope: (state) => state.viewport === '390' && ['stopped-back', 'normal', 'stopped-now', 'paused', 'flapping', 'gaps', 'not-installed', 'many', 'long-names', 'changes', 'command-line', 'keyboard'].includes(state.fixture.state),
    kinds: ['controls in order', 'visible text lines'],
    pattern: /"name":"(Last hour|6 hours|24 hours|Only changed services|Show all services)"|^"(Last hour|6 hours|24 hours|Only changed services|Back to the wider range)"$|^"(Last hour6 hours24 hoursOnly changed services|Last hour 6 hours 24 hours Only changed services)"$|^"Zoomed to .*Back to the wider range"$|"name":"Back to the wider range"|^"Zoomed to [\d:]+ to [\d:]+"$/
  },
  {
    id: 'DEV-2-KNOCK-ON', approved: false, after: ['DEV-2'],
    note: 'With DEV-2 the prototype\'s 390 px body holds one more outlined button ("Only changed services") before the lane, so the lane\'s own buttons are counted one place later on that side.',
    scope: (state) => state.viewport === '390',
    kinds: ['element styles'],
    pattern: /^"button\.btn\[\d+\] /
  },
  { id: 'DEV-3', approved: false, note: 'The range buttons are the pop-up\'s own (Last 15 min, Last hour, Last 6 hours, Last 24 hours, Last 7 days, Custom) in place of the prototype\'s three chips; "Zoomed to ... to ..." and "Back to the wider range" use the pop-up\'s existing zoom and its own Back button. The contract allows this reuse; it is outside the compared lane at 1440 px.' },
  { id: 'DEV-4', approved: false, note: '"None installed" is shown when the recorder wrote a services reading with no row (an added name was not found). A recorder that found none of the default services and has no added name writes no services reading at all (the group is "not applicable", said once in its own log), and the series route cannot tell that from an older recorder, so that lane reads "Not recorded on this server". Not buildable as drawn: the route would have to say why the group is quiet (backlog item).' },
  { id: 'DEV-5', approved: false, note: 'Readings the prototype has no state for: a change whose earlier state is unknown (no earlier reading of the same recorder run in the range) reads "changed to <state>"; where the charts have no Blackbox status to open (Unravis Lite) there is no "Open Blackbox status" button.' },
  {
    id: 'DEV-6', approved: false,
    note: 'Colours: the prototype\'s blue of starting and resuming (--c3) is the app token --series-1, and its orange of stopping and pausing (--c6) is --heat-4. Colour values may only be written in web/src/brand/tokens.css (web/tests/tokens.test.cjs), which is outside this packet; these are the nearest tokens there.',
    kinds: ['element styles'],
    pattern: /seg[\w.]*\[\d+\] borderTopColor: rgb\((108, 182, 255|110, 168, 255|31, 95, 191|36, 87, 197|255, 158, 107|208, 96, 79|180, 80, 31|184, 90, 66)\)"$/
  },
  { id: 'DEV-7', approved: false, note: 'The keyboard note ("Tab reaches each service and each mark ...") is shown once the keyboard reaches a service name or a mark; the prototype shows it in its Keyboard toolbar state.' },
  { id: 'DEV-8', approved: false, note: 'Each piece of a bar has a tooltip with its word and Windows\' number beside it ("stopped (Windows\' state number 1)"), as REQ-021 asks; the prototype pieces have none.' },
  { id: 'DEV-9', approved: false, kinds: ['container type'], pattern: /^\["page","dialog"\]$/, note: 'The lane is in the existing charts pop-up: wider than the prototype\'s 1040 px panel (the lane itself keeps the prototype\'s card width), with the pop-up\'s own header, help strip and tool row, and no "Close charts" footer (the pop-up closes with its x and Esc). In an error the pop-up\'s own error line, with the server\'s reason and its Retry, stays above the lane as in every view.' }
];
