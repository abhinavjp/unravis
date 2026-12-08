# Research: a blocked step that needs a Windows admin approval (screen type: elevate-on-demand dialog)

Date: 2026-12-07. One pass, for BL-998 (a "Just me" install cannot finish a Mongo or Redis Blackbox login; today it hits a dead end).

## 1. Goal and real data
A person is in Place a Blackbox > this PC > MongoDB, has typed a login and pressed Start recording. The only thing in the way is Windows admin approval (UAC) plus where the typed password may go. The dialog must let them finish. Real strings: `internal/blackbox/mongopassword_words.go` (reasons), `docs/user/security.md` (what happens to passwords), and the UAC wording the Blackbox already uses ("Windows asks you first").

## 2. What similar screens do
- Microsoft UAC UX guide ([learn.microsoft.com/windows/win32/uxguide/winenv-uac](https://learn.microsoft.com/windows/win32/uxguide/winenv-uac)): put the shield on the exact control that triggers elevation, so the person can predict the prompt; if every path needs it, put it at the entry point. Be wary of a prompt that follows a control with no shield.
- Task Dialog API shield flag ([TDM_SET_BUTTON_ELEVATION_REQUIRED_STATE](https://learn.microsoft.com/windows/win32/controls/tdm-set-button-elevation-required-state)): a button that needs elevation says so on the button itself.
- VS Code "Retry as Administrator" on a save that fails for permissions ([example write-up](https://bobbyhadz.com/blog/failed-to-save-file-insufficient-permissions-select-retry-as-admin)): the error and the way out are in one dialog; the failed action is retried, not restarted. Weak spots seen in bug reports: the retry silently does nothing, or the elevation dialog is skipped, so the person is left on an error ([Arch bug 62154](https://bugs.archlinux.org/task/62154)).
- Not found in this pass: how Docker Desktop and similar tools word an on-demand helper install (the search returned nothing usable). Not guessed.

## 3. Patterns to copy
- One dialog, one next step: the blocked message, one plain sentence on what happens to the password, one shield button that does the thing.
- After the admin step the person lands in the same dialog with every field as they left it and Start recording ready. A retry, never a restart.
- A clear way out that loses nothing: Back and Cancel keep the typed fields; Test only stays available.

## 4. Patterns to avoid
- An error that names a fix the person cannot reach ("use the installer").
- A shield or "admin" on the primary button before they know why.
- Saying "secure" without saying where the password goes and where it is never kept.

## 5. Visual style
Calm, one column, one primary action, outlined secondary buttons (owner ruling), sentence case, no more than about 120 words on the first screen, status words from the existing four (Ready, Needs you, ...). The password never appears on screen after typing except behind the existing Show password tick.
