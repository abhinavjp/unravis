# FID-24: the SQL No-access grant names the login the recorder really uses

## Goal
When SQL Server says **No access** for a recorder that signs in with a saved SQL login, the script on the card, in the guide and in the
admin note must grant the read rights to that SQL login. Until now it always granted to `NT SERVICE\UnravisBlackboxSql` (the recorder's
Windows account) and added a line "give these same rights to that login instead", so an admin who ran it as it is fixed nothing.
The item line says "in app and prototype", so the approved charts prototype is changed too (owner approval of the item covers it).

## Current behaviour (before)
- Go: one script, `SQLGrantScript`, Windows login only; `statuscards.Fix("sql","perm")`, MCP `blackbox_get_fix_script` and CLI
  `unravis blackbox fix-script sql` return it; `/api/blackbox` carries it as `helpScripts.sql`.
- Web: `guideWords` and `noteFor` use `pc.sqlGrantScript || scripts.sql`; the card already names the SQL login in its sentence
  (`sqlWho(sqlSignInView(...))`), so sentence and script disagreed.
- Prototype: `SQL_SCRIPTS.perm` = the Windows script; `sqlWho()` names the typed login in the sentence only.

## Acceptance
1. With a SQL login (`sqlSignIn: sql`, known to the app or typed in this session) the No-access script grants
   `VIEW SERVER PERFORMANCE STATE` (2019: `VIEW SERVER STATE`) and `VIEW ANY DATABASE` to `[that login]`, creates nothing, and the
   "give these same rights" line is gone. Same in card admin note, guide step 1 and step 2.
2. A login goes into SQL text only as one bracketed identifier with `]` doubled. Refused (and the Windows script plus its line shown
   instead): empty, more than 128 characters, `;`, `--`, `/*`, `*/`, any control character, any character that does not print
   (zero-width, bidi override, no-break space, line/paragraph separator). Plain spaces, quotes and other Unicode letters are kept.
3. One rule in Go (`blackbox.SQLGrantScriptFor`, built on `dbhealth.QuoteIdent`) and TS (`sqlLoginIdent`) and the prototype
   (`sqlIdent`), proven equal by one shared table `internal/blackbox/testdata/sql-login-ident.json` (30 hostile cases) read by all three.
4. One wording: the template `SQLLoginGrantTemplate` lives in Go; the window gets it as `helpScripts.sqlLogin` and only substitutes.
5. CLI `fix-script sql --login NAME` and MCP `blackbox_get_fix_script {kind:sql, login}` give the same script; a bad name is exit 2 /
   invalid_arguments and is not echoed; `--login` on any other kind is refused.
6. "No login" (the login does not exist) keeps the Windows `CREATE LOGIN` script: creating a SQL login needs a password, which the
   Blackbox never writes into a script.

## Failure states
- Old server without `helpScripts.sqlLogin`: window falls back to the Windows script and the line (no wrong script).
- Login unknown to the window (recorder older, or `sqlSignInFrom` not `app` and nothing typed): Windows script and the line.
- Name refused by the rule: Windows script and the line; the name is never written anywhere in SQL text.

## What an attacker would try (for the security review)
- A login name that closes the bracket and adds SQL: `x]; GRANT CONTROL SERVER TO [x`, `a]--`, `a]/*`. Defence: `]` doubled and `;`,
  `--`, `/*`, `*/` refused, so the decoded identifier is exactly the name (bracket-reader test in sqlgrant_login_test.go).
- A name that looks harmless on screen but is not what runs: right-to-left override, zero-width space, line separator, NUL, newline
  (a second line in SSMS). Defence: every non-printing character refused (Go `unicode.IsPrint`, TS `\p{C}\p{Z}` except plain space).
- A name longer than SQL Server allows (sysname 128) to get truncated into another identity: refused over 128 code points.
- Who sets the name: the recorder reports its own login (`sqlLogin` with `sqlSignInFrom: app`) or the person types it; the script is
  only shown for an admin to read and run, never run by the Blackbox.
- MCP/CLI: `login` is a new input; it is checked with the same rule and refused with a fixed message that does not echo it.

## Reuse map
- `dbhealth.QuoteIdent` (existing bracket rule) + an IsPrint pass -> `blackbox.SQLGrantScriptFor`.
- `statuscards.Fix` -> `FixForLogin` (same kinds, login only for sql/perm); MCP and CLI already go through it.
- `sqlSignInView`/`sqlWho` (existing) give the login; `guideWords`/`noteFor` only pick the script.
- Shared test table pattern as in other Go/TS rule pairs; bracket reader in the Go test proves what SSMS would read.

## Not done / left
- Older prototype `web/prototype/blackbox-status-PROTOTYPE.html` (not the gate's) still shows the Windows grant; not changed.
- Recorder program `unravis-blackbox sql-status` still prints the Windows grant even with a stored SQL login (file
  `sqlchecks.go`/`sqlservice_windows.go` are not mine): reported, not built.
- Playwright spec written (`tools/e2e/specs/blackbox-status-sql-grant-login.spec.ts`), not run (no browsers here).

## Evidence
- Go red (IsPrint pass disabled): FAIL right-to-left override, zero-width space, no-break space, line separator. Green: ok.
- Web red (guide/note wiring reverted): `not ok 33 - FID-24 the No-access guide grants to the SQL login ...`,
  `not ok 36 - FID-24 the admin note ...`, `The input did not match the regular expression /GRANT VIEW ANY DATABASE TO \[blackbox_reader\];/`.
  Green: `# pass 37 # fail 0`.
- `npm test`: 5105 pass, 1 fail (blackbox.status.h2 source-text check of the dialog line) -> dialog line kept in its old form -> pass.
- `npm run check`: 743 files 0 errors (5 warnings in files not touched).
- proto-coverage (audit-explorer built in a scratch copy of this branch, then removed):
  `node tools/requirements/proto-coverage.mjs --exe <built> web/prototype/blackbox-status-charts-PROTOTYPE.html` ->
  `95%  507/531` (screens.json minPct 93, currentPct 95: unchanged; the 24 missing strings are not from this item).
- Fidelity gate `--gate blackbox-status --enumerate-only`: not run (it launches Chromium, which is not installable here).
- Parity: CLI `unravis blackbox fix-script sql --login NAME`, MCP `blackbox_get_fix_script` `login`; Code mode takes its
  typing from the MCP description. No new /api route (the list answer gains `helpScripts.sqlLogin`).

## Gate (prepush, in throwaway copies merged with origin/develop; the branch itself is unchanged)
- First runs found, and this branch fixed: the new spec missing from tools/ci/impact-map.json and from a backlog Test: field
  (7696618d, 2d commit after), the MCP catalog digest, Code mode typing and capability goldens for the new `login` input
  (6ec047fb), and a Test: field that did not end at the spec name.
- Last run (6ec047fb + develop, PREPUSH_FAILFAST=0): steps 2-12 and 14 ok; step 1 FAILED (develop moved 4 commits during the
  run); step 13 FAILED on `fidelity: blackbox-status: prototype attestation stale` and `built screen attestation stale` plus
  the R4 Test: field (fixed after, `node tools/completeness/check.mjs --mode pr` rc=0). Verdict `prepush: NOT ready to push`.
- The fidelity attestation needs `tools/prototypes/fidelity-gate.mjs --gate blackbox-status` (Chromium) and
  `node tools/prototypes/attest.mjs --slug blackbox-status --report-dir <dir>`; Chromium cannot be installed here. Blocked.

## Review fixes (2026-12-16, after merging external2/swp-1129-3)
- MUST 1: sqlGrantForLogin used replaceAll, which reads $&, $$, $` and $' in the login as patterns (a$&b became a{{login}}b).
  Now split and join. Test: four $ rows in the shared table (red: not ok 36-40, green).
- MUST 2: the shared table now carries the filled grant line, written out; the .cjs test checks it and no longer builds the
  expectation with the same replaceAll. Go checks the same line.
- SHOULD 1: Go refuses bytes that are not UTF-8 and U+FFFD; TS refuses U+FFFD (lone surrogates were already \p{C}).
  Tests: table row, TestSQLGrantRefusesANameThatIsNotUTF8.
- SHOULD 2: a leading space is refused, not trimmed (SQL Server keeps it); trailing spaces still dropped (SQL Server ignores
  them). Done in SQLGrantScriptFor only: dbhealth.QuoteIdent is shared by the recorder's other scripts, left as it was.
- SHOULD 3: length is UTF-16 units (sysname nvarchar(128)); 64 emoji pass, 65 are refused. Table rows.
- SHOULD 4: a character whose NFKC form is [ ] ' ; - / * (fullwidth bracket, small hyphen ...) is refused. Table rows.
- SHOULD 5: the guide swaps VIEW SERVER PERFORMANCE STATE on the template before the login goes in. Test: "the 2019 swap is
  made on the template" (red, green).
- Prototype sqlIdent follows the same rule (the existing test runs it on the whole table).
- SHOULD 6 left: a refused name still shows in "<name> cannot read the health numbers". Svelte prints it as text; a neutral
  word there is new visible copy (prototype first, owner's call). Not decided here.
