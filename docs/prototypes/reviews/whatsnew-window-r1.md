# What's new window: goldfish round 1 (BL-1048)

Cost: about 60,000 tokens, 12 min (reviewer's estimate; a fresh Sonnet agent, medium effort). This file keeps the reviewer's findings and my triage; the full text of the reply was returned to the session and is summarised here.

| Severity | Finding | Triage |
|---|---|---|
| major | Tall slides (three-line headline, eight bullets) and the full list scroll inside the window with no hint; people think the notes end | Fixed: fade, always-visible scrollbar, "Scroll for more" cue |
| major | "N older versions are in the Update history" looks like a link but is plain text | Fixed: real link-button |
| major | Footer link "See the full list" contradicts "Here is what changed in this version" when one version is covered | Fixed: "See earlier versions" when one version is covered |
| major | Before/after placeholders identical, nothing to compare | Fixed in the prototype (distinct drawings); the real app uses real screenshots |
| major | Jargon in the embedded rc.88 notes (TLS, CA file, command lines) and unclear whether the person must act | Not a window defect: it is the note text. Rule added to the prototype comment, `docs/whatsnew/README.md` and the release gate (no command lines or flags in highlights, first sentence says what it means for the person). The rc.88 words are rewritten in the rc.89 notes pass |
| major | Slide headline promises three things, body explains one | Content, covered by the same note rule |
| minor | Right third of text slides blank | Fixed: wider text column |
| minor | Back button shown on a single slide | Fixed: hidden |
| minor | Title says rc.62 while a slide says "New in rc.60" | Fixed: pill reads "From rc.60" |
| minor | Closing gives no hint where the notes can be found again | Rejected: the app has the Updates page and a version chip that reopen the tour; not part of this window |
| minor | Loading/empty are one line | Rejected: intended, short states |
