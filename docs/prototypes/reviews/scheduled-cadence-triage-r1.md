# Triage of scheduled-cadence round 1

Fixed:
- 2, 3, 4, 8, 13 (hidden reassurance, no "nothing to do"): the by-design bar now says "Normal gaps, by design" and its opened list ends with "On purpose ... Nothing is wrong and there is nothing to do."; every "?" text for a held-back note, the restart note and the unknown note now says what to do (nothing, or that it retries by itself).
- 6, 10 (held back versus by design, repeated text): the per-row "?" under the by-design list is removed; one shared sentence says these parts are on a schedule, not held back.
- 7 (parts vanish between days): the "keeps failing" day now carries the same by-design parts as the others; the "Odd note" day has none on purpose (no valid note).
- 14: footer reworded ("Sample notes in the recorder's real formats"), "by-design" replaced by "scheduled".
- 16: a visible "Example day:" label before the scenario buttons.

Rejected:
- 1: this is the notes list of the existing What happened view; the graph is on the neighbouring screen. A wording prototype is not a screen of its own.
- 5, 11, 12: chip words and part names are the real catalogue titles; the sentence behind "?" decodes them. Changing them is a catalogue decision (BL-826), not this prototype.
- 9: the "?" already changes its background when open and exposes aria-expanded.
- 15: the real list has day headers; bare times here are a prototype shortcut.
