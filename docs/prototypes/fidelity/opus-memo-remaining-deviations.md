# Blackbox "Open status": Opus decisions on the remaining deviations

Date: 6 Dec 2026. Read-only. Inputs: `tools/prototypes/gates/blackbox-status/deviations.mjs`, the prototype, the built Svelte/TS and Go code, `blackbox-status.decisions.md`, `blackbox-status.judgments.md`, `gate-lim-and-speed-design.md`, and the gate reports in `D:\Scratch\gate-out` (full run40, slices run50 and r51 to r53).
Rule applied: when the two differ, the app changes to match the prototype, unless the prototype would say something false on live data.
"Retire" means the entry is deleted from `deviations.mjs` once the named slice shows 0 hits and no FAIL. "Keep" means the entry stays and needs `approved: true`.

## DEV-3: Open the folder
- What still differs (r51, r53, run40): on Disk space and Files, "Open the folder" says `Opened. D:\UnravisBlackbox\snapshots` in the prototype and `Opened. D:\UnravisBlackbox` in the app (after a snapshot both say `...\snapshots`). The app is right: that button opens the recordings folder, the Folder row on the same screen; the prototype (line 1515) always prints the snapshot folder.
- VERDICT: change-prototype. Line 1515: `setMsg('good', 'Opened.', key === 'r-open' ? SNAP.folder + '\\snapshots' : SNAP.folder, ...)`. Then retire DEV-3 (check slice: pc/fine and pc/many, 1440).
- Risk: none. Owner call: no.

## DEV-9: SQL access script and the admin note
- The script itself now matches: the prototype uses the recorder's real text (`SQL_SCRIPT_REAL`), and the app's 2019 filter is fixed (`blackboxStatusGuide.ts:36`).
- What still differs (run50, r53), in the this-PC note for the admin:
  - Prototype: `- SQL Server: Please run this in SSMS (safe to run twice). On SQL Server 2019 or older, change VIEW SERVER PERFORMANCE STATE to VIEW SERVER STATE.`
  - App: the card's own line, `The login blackbox_reader can sign in ... or change the whole connection if the server or login is wrong.` That line is written for the investigator, not the admin. The prototype's line is true for the script that follows it.
- VERDICT: change-app. `web/src/lib/blackboxStatusActions.ts` `noteFor`: when a SQL script is attached, use a new `GUIDE.sqlAdminLead` (in `copy/blackboxGuideCopy.ts`) with the prototype's sentence instead of `card.note`. Then retire DEV-9 (check slices: pc/real/sqlperm and pc/many, 1440 and 390).
- The other-server hits of DEV-9 (nested scroll area 1 against 0, box sizes) are not about the script. The app's note on another server does contain the full script. The prototype's note is longer only because it also lists Redis and MongoDB, so it scrolls. Those states belong to LIM-2 and DEV-13. Retiring DEV-9 must not leave them uncovered, so do DEV-13 (below) first.
- Risk: low. Owner call: no.

## DEV-10 (Redis) and DEV-16 (MongoDB): password label after typing over a saved connection
- The app took the prototype's words in `blackboxDbChangeWords.ts:9-14` (`!draft.fresh`, with the "not used" hint).
- In r53 (pc/many, 1440), these paths all PASS with no deviation:
  - Redis: pick saved, type, password.
  - Redis "Save and check" with no password.
  - MongoDB "Test only".
- run40's 12 DEV-16 states were MISSING only because of an alias that has since been removed. They prove nothing.
- VERDICT: change-app (done). Retire both after these slices show 0 hits: pc/real/redis and pc/real/mongo, at 1440 and 390.
- Risk: none. Owner call: no.

## DEV-14: 359 px forms at 390 px
- The prototype CSS fix is in (`.fields` `minmax(0, 1fr)`, `.fld` `min-width: 0`, lines 160-161).
- In run40 every DEV-14 hit was already 358 px wide. They were heights of `detail-wrap` and chip widths on another server, which are knock-ons of DEV-7.
- VERDICT: change-prototype (done). Retire after a 390 slice of pc/real/redis, pc/real/mongo and the who=other fixtures, with those other-server sizes then covered by the narrowed DEV-13.
- Risk: none. Owner call: no.

## DEV-15: why a check failed
- What still differs (run50, r53), after "Change the whole connection > Test only" with the saved SQL login:
  - Prototype `PERM_TEXT` (line 1307): "Signed in, but this login still cannot read the health numbers. Run the access script first."
  - App: the server's sentence, "The sign-in works, but this login is missing a right ... A server admin has to grant it."
- Who is right: the app. The access script grants rights to `NT SERVICE\UnravisBlackboxSql`, not to the typed SQL login. So on live data, "Run the access script first" sends the person to a step that cannot fix this login. The prototype itself already uses the server's sentence elsewhere (`SRV_PERM`, line 899).
- VERDICT: change-prototype. Line 1307: `const PERM_TEXT = SRV_PERM;`. Then retire DEV-15 (check slice: pc/real/sqlperm and pc/many).
- Also change-app, a live-data truth bug that the gate stub cannot show:
  - `internal/dbcheck/map.go` `FromRecorderSQL` turns every `needs-grant` into `permission_missing` ("The sign-in works"). The recorder also uses `needs-grant` for a refused login (`sqlwords.go:83`) and for a stopped service (`:63`).
  - Fix: for `needs-grant`, reason `login` gives `ReasonWindowsAuth`; `connect`, `tls`, `timeout` and `other` go through the existing reason switch; only `rights`, `query` or an empty reason give `permission_missing`.
  - In `internal/server/blackbox_check.go:233`, when `!pc.SQLRunning`, answer `ReasonNotSetUp`. Update `map_test.go`, which pins the old mapping.
- Risk: low. It changes the Check sentence on live PCs from false to true. Owner call: no.

## DEV-13: box sizes that follow a wording change
- Today `after` lists DEV-2, 5, 6, 7, 15 and 16. When the rest is done:
  - DEV-2, 5 and 6 are fixed in the app (FID-9).
  - DEV-15 and DEV-16 are retired (above).
  - Only DEV-7, the approved wording on another server, still has knock-ons.
- What remains (r52, r53, run40), all who=other:
  - "Not known from here" chips are 149 px against 89 px wide, and their card lines are 50 px against 17 px high.
  - The headline (`h3#hl`, `p#hsub`) is narrower.
  - `detail-wrap` is shorter at 1440 and at 390.
- VERDICT: keep, narrowed. It needs `approved: true`, and Opus approves it under nachi's delegation.
  - `after: ['DEV-7']`.
  - `scope: (s) => s.fixture?.who === 'other'`.
  - Pattern limited to `span.chip*`, `span.card-line`, `span.card-top`, `h3#hl`, `p#hsub`, `div.detail-wrap`, `div.pop-body`.
  - Note: "box sizes on another server that follow DEV-7's shorter or longer words".
  - Width is allowed only on the chip, card and headline elements. Every other box must keep its width.
- Risk: low. A size change on this PC can no longer hide under it. Owner call: no.

## LIM-2: another server whose Blackbox reports a Redis or MongoDB problem
- Why it cannot be compared:
  - A remote Blackbox's `/status` (`internal/blackbox/server.go` `StatusDoc`) has no Redis or MongoDB fields.
  - The app never reads them for another server: `redisCard` and `mongoCardState` return `notKnownCard` before anything else (`blackboxStatus.ts:85, 122`).
  - So the prototype's other-server Redis "Refused" and MongoDB "No answer" can never appear with live data.
- What can really go wrong is a leak: this PC's own facts painting another server's card.
  - Code reading (not run) finds one such leak: `blackboxAreas.ts:93` tests `pc.sqlState === 'needs-grant'` with no `item.thisPc` guard.
  - On live data, if this PC's recorder is missing a SQL grant, every other server's SQL card would also say "No access". That is false.
  - change-app: `if (state === 'noaccess' || id === 'sql' && item.thisPc && pc.sqlState === 'needs-grant')`.
- VERDICT: make-testable. Three cheap, fixed checks, all well inside the 15-minute budget:
  1. Go contract test, `internal/blackbox/status_contract_test.go`, `TestStatusDocHasNoRedisOrMongo`:
     - marshal a fully filled `StatusDoc` and compare its top-level keys with a pinned list;
     - fail with "a remote Blackbox now reports Redis/MongoDB: retire LIM-2 and build the other-server cards".
     - Runs in under 1 s. The day the recorder sends these facts (that change needs nachi's go), this test turns LIM-2 into a normal comparison, so nothing is redone.
  2. Vitest, `web/src/lib/blackboxAreas.remote.test.ts`. The tiny stub is one remote `BlackboxItem` and one `ThisPc`.
     - The remote item has `thisPc: false`, `facts.sql.state: 'off'`, plus extra `redis: {state:'refused'}` and `mongo: {state:'down'}` keys as a future payload.
     - The `ThisPc` is in trouble: `sqlState: 'needs-grant'`, `redisState: 'password-refused'`, `mongoState: 'auth-refused'`.
     - Assert the following:
       - The remote Redis and MongoDB cards are "Not known from here" and idle.
       - The remote SQL card is "Off", not "No access". This assertion fails today, which proves the test bites.
       - `needsYou` counts none of the three.
       - `noteFor` has no Redis, MongoDB or SQL line.
     - Runs in under 2 s.
  3. Gate, `deviations.mjs`:
     - Narrow LIM-2 to `who === 'other' && ['redis','mongo'].includes(prob)`, and give it `observed()`.
     - For each such state, the built capture must have the same structural signature as the other/real/none capture at the same path, which is already captured, so this costs no extra time.
     - If they differ, the result is a FAIL marked "stale limit". That proves the app ignores the problem instead of only assuming it.
     - Keep other/many under LIM-2 until the DEV-9 admin-note fix and the `:93` guard land. Then recount its leftover differences:
       - the login name, which another server does not send;
       - "drive D" against "that drive";
       - the "Also needs you" list.
     - Those go into a new DEV entry citing DEV-7, not into DEV-7's aliases, because widening an approved entry would change what nachi ticked.
- Risk: low. Owner call: no. The narrowed limit still needs `approved: true`, and Opus approves it under the delegation.

## Found on the way (not a deviation; both sides show the same thing)
- The SQL script always grants to `NT SERVICE\UnravisBlackboxSql`, plus the line "If the recorder signs in with a SQL login, give these same rights to that login instead".
- Since FID-9/10 (`sqlSignInView`), the app knows when the recorder uses a saved SQL login and what its name is (blackbox_reader in the "No access" data).
- So it could write that login into the GRANT lines and drop the `CREATE LOGIN ... FROM WINDOWS` part. That was option (b) of the earlier judgment call 1, and it is now possible in the app alone. No record of nachi's answer was found.
- Opus view: it is a truth fix, so do it in both the app and the prototype, as a backlog item for `docs/BACKLOG.md` after this gate. It does not block this build.

## Summary

| Entry | Verdict | After the change | Owner call |
|---|---|---|---|
| DEV-3 | change-prototype (line 1515) | retire | no |
| DEV-9 | change-app (`noteFor` admin lead) | retire | no |
| DEV-10 | change-app (done) | retire after pc/real/redis 1440+390 | no |
| DEV-13 | keep, narrowed to DEV-7 on another server | keep, Opus-approved | no |
| DEV-14 | change-prototype (done) | retire after 390 slices | no |
| DEV-15 | change-prototype (`PERM_TEXT = SRV_PERM`) + change-app (`map.go`, `blackbox_check.go`) | retire | no |
| DEV-16 | change-app (done) | retire after pc/real/mongo 1440+390 | no |
| LIM-2 | make-testable (contract test, vitest stub, observed limit) + change-app (`blackboxAreas.ts:93` guard) | keep narrowed, Opus-approved | no |

No real judgment call is left for nachi in this set. The nearest one is the SQL login in the script (above), and truth decides it.
