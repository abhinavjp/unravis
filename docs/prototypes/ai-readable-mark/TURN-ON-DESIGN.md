# "Turn on for this PC" (BL-1007, just-for-me installs)

Owner choice: decision round `2026-12-29-unravis-bl1007-per-user`, "Turn on for this PC". It covers design and build. It does not cover a release and does not skip the security review.
A key keeper that runs as the person was rejected: anything that runs as that person, an AI included, could set the mark.

## Design

A just-for-me install is turned into the normal install for everyone. That is the one supported layout with a key keeper, so upgrade, repair and uninstall need no second path.

1. The page (or `unravis sources ai-readable turn-on`) asks the signed update feed for the setup program of exactly the running version, downloads it, and starts it unelevated with `--silent --for-this-pc` and the hash and version it must have (`internal/update/turnon.go`).
2. That setup starts its existing elevated worker. This is the one Windows prompt. The worker installs to `Program Files\Unravis`, makes the shared folder, its registry record and the key keeper service (`internal/setup/thispc.go`, then the existing plan with its journal and rollback).
3. Only after that worked, the unelevated setup, as the person, closes and removes their own copy, writes the shortcuts and opens the installed one (`cmd/unravis-setup/thispc.go`). Until then their copy keeps running.
4. The switch then runs from the installed copy, whose folder passes the existing `GuardSelf` check. The app's existing card offers to move the saved connections to the key keeper.

Reused: feed check and download (`internal/update`), hash-and-hold start (`startSetup`), elevation and worker pipe, install plan, uninstall steps, connection move. New: one request flag, one setup flag, `RemoveUserCopy`, the page's steps.

## Trust boundaries

| Question | Answer |
|---|---|
| What is elevated | Only the downloaded setup program, as its own `--worker`. Never `unravis.exe` or anything else from the person's program folder. |
| How it is verified | The feed manifest must carry a valid Ed25519 signature by a key built into the program; the file must match its size and SHA-256. The file is then held open without write, rename or delete sharing while it is hashed and started, and setup holds and hashes itself again, so it cannot be swapped between check and prompt. The worker checks the same hash. |
| What the worker accepts | `forThisPC` only as an install. Scope, folder, Blackbox, firewall and key file choices in the request are dropped. The person's own registry entry and `setup-state.json` are not read by the worker. An installed Blackbox is recorded from its own settings under Program Files. |
| Who can press it | The page (session token) and the person's command line. The capability matrix closes it to automation, MCP and the sandbox, and a source scan test fails if another file names it. A shell agent running as the person can start the command, but only a yes in the Windows prompt changes anything. |
| What it grants an AI | Nothing. Every mark still needs its own Windows prompt and Yes box. |

## What this does not protect against

- **No Authenticode signature.** Release candidates are unsigned and stable signing is not active yet, so the prompt says "Unknown publisher" and a person cannot tell this prompt from one a hostile program shows. The feed check runs in a process the person's other programs can tamper with. So it protects against a swapped or damaged file, not against malware already running as the person: that could show its own prompt at any time, with or without this feature. A real signature with the publisher shown in the prompt is the fix, and is the owner's to arrange.
- **DLL beside the setup program.** It runs from `%LOCALAPPDATA%\Unravis\updates`, which the person's programs can write. This is the same exposure as every update of an install for everyone today. A reviewer must confirm that setup loads no DLL from its own folder.
- **The worker pipe** serves the unelevated setup. A program that can inject into that process can send it another allowed request. Existing design, unchanged.

## Who may read saved secrets afterwards

Nothing moves until the person presses the existing "move" card. Moved connections are held by the key keeper, sealed for its service account. Every person who signs in to this PC can then **use** them, and see new cases, but not read the passwords. An administrator of the PC can get at anything on it. Unmoved files stay sealed for the person. The page says this before the prompt.

Several people on one PC: only the person who pressed has their copy replaced. Another person's just-for-me copy finds the shared folder and shows "This is your own copy"; its switches are locked and the same button replaces it. Setup never closes another person's Unravis.

## Upgrade and uninstall

- Updates are those of an install for everyone, so each one asks Windows.
- Uninstall removes the program and the key keeper service, and keeps the shared folder, the keeper's sealed files and the person's own folder unless deletion is asked for and typed. There is no way back to a just-for-me install that keeps moved connections usable.

## States

| State | When | Result |
|---|---|---|
| cancelled | No, or no administrator password | Nothing changed |
| update | A newer release is out | Update first; the feed only offers the newest setup |
| offline | Feed or file not reachable, or the download does not match | Nothing changed |
| nosetup | Development build, or the feed has no setup for this version or fails its signature | Nothing changed |
| blocked | Setup's own checks (disk space, newer install present, other setup running) | Nothing changed |
| failed | A step failed, or Windows policy refuses elevation | Put back from the journal |
| partly | The rollback was incomplete | The next run puts the rest back |
| already installed, keeper stopped or old | An install for everyone exists | The same run repairs or upgrades it |

After the move, a stopped or old key keeper shows the page's existing "not running" and "Update Unravis" banners.

## New words, for the owner to approve

None of these is in the approved prototype. Screenshots: `tools/e2e/specs/ai-readable.spec.ts`, UIT-AIR-11 to 15. The text is in `AiReadablePage.svelte`, `AiReadableTurnOn.svelte` and `TURN_ON_ENDS` in `web/src/lib/aiReadable.ts`.

- Banner: "Not turned on for this PC", button "Turn on for this PC".
- Banner: "This is your own copy of Unravis", same button.
- Step: "Turn on for this PC", with what happens and "Good to know"; buttons "Turn on (Windows will ask)" and "Cancel".
- Steps: "Answer the Windows box", "Unravis is opening again".
- Ends: "Nothing changed", "Update Unravis first", "Could not get the setup program", "Not possible from this version", "Something needs fixing first", "Not turned on", "Setup stopped halfway".

## Not verified

Nothing here has run on Windows: the real download, prompt, service start and closing of the app. The full setup tests need Windows and are skipped elsewhere. It works only from a release whose setup program knows `--for-this-pc`.
Turned on from the command line, the old `bin\unravis.exe` may stay behind, because it is still running while setup removes the folder.
