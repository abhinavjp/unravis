# BL-1010 decisions for the owner

Only choices that change what the owner sees or can do, what is stored, or what is costly to reverse. Titles are in the same order as the report. "Recommended" is mine.

## D-1: Does the BL-1010 screen work join the BL-1011 prototype round?

Question: the Servers screen ("keep this computer current", last pulled) and the Blackbox view line ("last pulled") are UI. UI is prototype first. Should the owner see them in the one decision round with BL-1002 to BL-1009?
- A. Yes, one prototype `servers-keep-current` in the BL-1011 round (recommended).
- B. Later, in its own round.
- C. No prototype; build the small line only.
Recommendation: A. The owner asked for one round; the prototype is small (two screens, six states). B delays the rc. C breaks the owner's "UI is prototype first" rule.
Blocks: every UI packet (P-09, P-10, P-12b). Backend packets do not wait. The Servers screen UI also belongs in the BL-1011 round: yes, add it.

## D-2: Which Live hosts are pulled, and who widens the Salt ACL

Question: tier 2 of `docs/ops/REMOTE-SALT-SUDOERS.md` gives `rcagent` `cmd.run` on BG-SRV-UK-01 only. `cmd.run` is any PowerShell as SYSTEM on that host. R3 wants every Live app and SQL server collecting.
- A. UK-01 first, prove the whole path, then the owner (or the master admin) grants the same ACL host by host (recommended).
- B. Grant a pattern for all Live hosts now (for example `BG-SRV-UK-0[2-6]`, as the doc's example).
- C. Replace `cmd.run` with `file.seek_read` for the pull so the grant is not "any PowerShell". Needs a security review and a measurement first (`[unverified]` binary safety, research note G).
Recommendation: A for the first rc, and ask the security reviewer (packet P-R1) to say whether C is worth it. B widens SYSTEM-level access before one host is proven.
Blocks: the live proof (W2) on any host other than UK-01. Nothing in the build waits for it.

## D-3: Raise the 20-machine limit of one saved server?

Question: one saved server (one Salt master) can list 20 minion ids (`registry.go:46`); the master has 27 accepted machines. "Every Live server" does not fit.
- A. Raise the cap to 60 (recommended).
- B. Keep 20; the owner saves the master twice with different machines ticked.
- C. Remove the cap and use the 50-server list cap only.
Recommendation: A. The sealed file stays small (1 MiB cap, `registry.go:43`); a cap still stops a runaway list. B hides a limit the owner cannot see until it fails.
Blocks: P-13 only.

## D-4: Keep-current while the app is closed

Question: `SERVERS-DESIGN.md` 4.7 says a schedule runs only while the app is open, under the owner's own logon, with no copy of the secret to another identity. R4 (headless always-on dashboard) wants the dashboard to run as a service with nobody signed in. Which wins?
- A. Only while the app is open; a missed time shows "behind" and the next open catches up (recommended for this rc).
- B. Also under the headless service, with the sealed secret reachable by that service account.
- C. Never schedule; manual and CLI pulls only.
Recommendation: A. B moves a Salt sign-in secret to a second identity: that is a security decision for P-R1 and for BL-956, not a default. It can follow once R4 exists.
Blocks: the scheduler packet P-05 (it builds A; B would be a new item).

## D-5: How far back, and how long to keep a host's pulled files

Question: a kept-current host needs a window and a local limit. R8 keeps 30 days on Live hosts (BL-994).
- A. Pull the last 30 days of recordings; keep local files for 30 days after they leave the server's folder (recommended; same as the server).
- B. Pull 7 days (the Servers case-window figure, `SERVERS-DESIGN.md` 11).
- C. Owner types a number per host.
Recommendation: A as the default, with C as an editable field on the screen. The per-run byte cap (default 2 GiB, edit 0.1 to 64 GiB) stops a first run from being huge.
Cost note: BL-732 pulled about 98.5 MB for two days (26 to 28 Nov), so 30 days is roughly 1.5 GB (my arithmetic, not measured), and the first fill through Salt may take hours. The first run therefore takes the newest files first and stops at the byte cap; the next runs carry on (REQ-034, REQ-035).
Blocks: P-04 (defaults), P-03b (local trim).

## D-6: A saved Blackbox with the same name already exists

Question: the pulled copy of BG-SRV-UK-01 is named `BG-SRV-UK-01`. If the owner already saved that recorder by address (a live read), two saved Blackboxes would have the same name and MCP `host=` would answer "more than one" (`blackbox_host.go:104-110`).
- A. The pulled copy is named `BG-SRV-UK-01 (pulled copy)` only when the name is taken, and the screen says why (recommended).
- B. Refuse to add the pulled copy.
- C. Replace the live entry.
Recommendation: A. C deletes something the owner set up. B means the pulled copy cannot be used in a case.
Blocks: P-03a.

## D-7: Old time-stamped saved Blackboxes from earlier pulls

Question: there are saved Blackboxes named `... (pulled 28 Nov 15:20)`. They keep working but are not the one entry per host.
- A. Leave them; the screen offers "Remove old pulled copies" with a count (recommended).
- B. Rename or merge them automatically.
- C. Ignore them.
Recommendation: A. They may be tagged in a case by name (`serversTimeline.ts:84`); changing them silently breaks that case.
Blocks: P-03a (the cleanup button waits for the prototype).

## D-8: Low priority ON the server needs a command-text change

Question: "low priority" on the server means each chunk's PowerShell sets its own priority to below normal first. That edits the command text the transport sends (`saltmaster.go:605-629`) and the grammar vectors; the doc says the text restriction lives in our code, not the master. Also: one PowerShell process starts per 128 KiB chunk, which is the real server cost.
- A. Add the priority statement and a measured pause between chunks for scheduled pulls only; manual pulls stay as they are (recommended).
- B. Do it for every pull.
- C. Only limit the PC side (one job at a time, a byte rate); no server-side change.
Recommendation: A, after the security review (P-R1) approves the new text. C is the fallback if review or the UK-01 measurement says the priority statement does nothing.
Blocks: P-06.

## D-9: Which screen is the "Blackbox host card"?

Question: the item says "last pull time ... in the Blackbox host card". `BlackboxHostCard.svelte` is the card that reads host and network for two windows (step 9). The saved-Blackbox row and the status pop-up overview are other candidates.
- A. A "Pulled from BG-SRV-UK-01, last pulled 12 min ago, keeping current" line on the saved Blackbox row and at the top of the status pop-up for a pulled Blackbox; the step 9 card is untouched (recommended).
- B. Put it on the step 9 host card.
- C. Both.
Recommendation: A. A pulled set is not "reading" anything until it is opened; the row is where the owner sees which hosts are stale. Waits for the prototype.
Blocks: P-10 (which file is edited); the owner picks in the prototype round.
