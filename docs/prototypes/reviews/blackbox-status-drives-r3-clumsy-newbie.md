# Multi-drive Disk space: separate clumsy-user and newbie reviewers (6 Dec 2026)

Two separate fresh Sonnet reviewers, after the coordinator note of 6 Dec 02:59 UTC and the LOAD NOT DURATION rewording (slow share is grey "Still waiting", never an error).

Findings that were real and are fixed in the prototype (web/prototype/drives/blackbox-status-PROTOTYPE-drives.html, same file on the Desktop):
- Red or "needs you" for a drive that cannot stop recording (C: ticked, E: nearly full, unreadable share): now only the recordings drive D: can be red; others are amber "Low on space" / "Can't read", never counted in the headline.
- Untested paths showed one invented healthy reading: now "Not checked yet" until Test or Save; paths are normalised; a drive root already listed is refused; Test on a listed share really tests it.
- "Add" looked finished: now "Add to list", "It is not watched until you press Save", amber "Not saved yet" tag.
- "Test" said nothing: now "Test this path" + "Checks that this path can be read. Nothing is saved."
- Bad path message did not say what is wrong: now names the part.
- "Saved. Now:" vanished after Test: kept. 
- Slow vs unreachable gave no action: both lines now say "Recording is not affected" plus what (nothing / check with whoever runs the server).
- Invalid unsaved numbers showed in the summary: the summary keeps the last saved value.
- Save from the leave prompt stranded the person: message scrolls into view and takes focus.
- "Open the folder" vs "Copy the path" disagreed; "Watch other drives too" did not look like a button; "places" vs "drives" mixed terms.

Not changed (demo only or outside this change): clock jump after "Check again" (demo mixes fixed demo time with the browser clock); a toolbar switch drops unsaved edits (toolbar is not part of the app); first click swallowed within 0.4 s of a screen change (existing double-click guard, approved earlier); volume labels such as "NonWindows" are the label Windows reports.
