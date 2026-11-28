# Research note: copy-progress screen (long file copy with a slow link)

Saved 2026-11-28. Reuse for 30 days.

## 1. Goal and real data

Step 6 of Servers, "Copying to your PC". Real case on nachi's master: BG-SRV-UK-01 Blackbox, 99.8 MB, 53 files, about 10 KB/s per Salt round trip, so one file can sit at "0 B" for a long time. Real states seen: resumed run (files 1 to 30 already done, 0% shown), IIS logs done, SQL Server ERRORLOG "Failed" with no reason ("not a plain text file (UTF-16)").

## 2. What similar screens do

- [NN/g progress indicators](https://www.nngroup.com/articles/progress-indicators/): percent-done beats a spinner for long waits; it shows how far and how much is left.
- [NN/g waits and interruptions](https://www.nngroup.com/articles/designing-for-waits-and-interruptions/): elapsed time and time or steps remaining make long waits tolerable.
- [GNOME HIG progress bars](https://developer.gnome.org/hig/patterns/feedback/progress-bars.html): estimate wording like "About 3 minutes left", never a false-precise number.
- [Micro Focus transfer dialog](https://www.microfocus.com/documentation/extra/9-7/user-guide/transfer-file-progress-dialog-box-ch.htm): current file and whole batch shown separately, with speed and time left.
- [Progress indicator guidance](https://dev.to/ideradevtools/12-file-upload-ui-patterns-that-actually-improve-completion-rates-7gc): percent plus size plus speed; a bar that races then stalls destroys trust.
- Browser download lists (Chrome, Edge): "x of y MB, about N min left", pause, and "Retry" on a failed row.

## 3. Patterns to copy

- One overall bar that counts files already done, plus bytes "42 of 99.8 MB". Fits our user: no more 0% on a resumed run.
- A live "last data Ns ago" chip: proves the link is alive when speed is tiny. Greys to amber after 30 s, so "slow" and "stuck" look different.
- Speed and "about N min left" from a rolling 15 s window; hide the estimate until there is enough data ("working it out").
- Per-file line: the file being copied, its own small bar.
- Failed row: reason in plain words, and Retry only when a retry can help.

## 4. Patterns to avoid

- A time estimate that jumps (hide it, show a range).
- A spinner only, or an empty bar with "0 B copied".
- Red "Failed" with no reason.
- Making the owner read paragraphs: keep to chips and numbers.

## 5. Visual style

One focal point (the overall bar), at most three live chips (speed, time left, last data), status by icon plus word never colour alone, detail (per-file lines, hashes) collapsed, calm dark theme already used by Servers.
