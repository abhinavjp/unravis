# SQL statement text in historical retrieval: protection rules (BL-1211 H10)

The decision is `DECISION-D3-statement-text.md`. This file holds the rules the code follows, the switch, what an independent security review must check, and where the review is recorded.

**State: built, and OFF on every interface.** The independent security review of PR 1325 found it safe to merge with every door off, and that NO door may be enabled yet (see "Review record"). No interface returns statement text.

## The switch

`internal/bbtextgate` holds one value per door. All are `false` in code.

| Door | What it is | Needs enabled |
|---|---|---|
| `app` | `POST /api/blackbox/history` (and so a future screen) | `app` |
| `cli` | `unravis blackbox history` | `app` and `cli` |
| `mcp` | tool `blackbox_get_history` | `app` and `mcp` |
| `codemode` | the same tool from a Code Mode script | `app` and `codemode` |
| `ops` | `unravis ops history` (RC Agent, Salt `unravis.history`) | `ops` |

No setting, environment variable, flag, request field or catalog tick enables a door. Enabling one is a source change to that table, made only after its review is recorded below. A request field (`textDoor`) can name the door that is asking; it only adds a condition and never removes one. A test fails if any non-test code calls `EnableForTest`, which also panics outside a test binary.

While a door is off, a request that names `sqlDmv.qtext` is answered `restricted` (reason `statement-text-not-served`) and no `bb-sqlq` file is opened.

## Rules when a door is on

1. **Asked for by name.** Only a request whose `collectors` names `sqlDmv.qtext` gets text. A request for everything, or for `sqlDmv`, never does.
2. **Local recording only.** Text is read from a recording folder on the PC that answers. A URL, a key, a network share path or any other source is answered `restricted` (`statement-text-local-only`). The recorder's HTTP interface and `/sql/files/` still do not serve the files.
3. **Cleaned again on read** (`internal/blackbox/sqltext.go`), whatever the recorder did:
   - `querytext.Scrub`, cut at 1000 characters: the whole statement is withheld when it has a credential word or a procedure call with bare-word arguments; comments are dropped; literals become `?`; bracketed identifiers that hold `@`, `\`, a quote or start with a digit are masked; `secretscrub.Mask`.
   - then control, format and line separator characters become spaces, and e-mail addresses become `***`;
   - a text holding `?\` is withheld: an older recorder kept the tail of a hex value continued with a backslash.
4. **Strict input.** A line must be exactly what the recorder writes (version 1, kind `qtext`, known fields, at most 32 rows, hash `0x` and 16 hex digits). Anything else is counted in `badLines` and gives nothing. A line still being written is not decoded.
5. **Size bounds.** 100 statements and 32 KiB of text per answer over all servers; the newest 31 days of the range; 256 KiB per line; 32 MiB read per server, inside the request's byte budget. `truncated` says something was left out. Servers share the bounds in order, so the first can use them all: a later server with no item beside `truncated: true` was not read, which is not the same as no text recorded.
6. **Labelled data, never prose.** Text is only in `untrustedStatementText` (`untrustedData: true`, a fixed `note`, `items[]` of `server`, `qHash`, `text`, `seenAt`). `qHash` is left out on the `mcp` and `codemode` doors. MCP and Code Mode list those strings as untrusted paths. No sentence of any door repeats a recorded string.
7. **Audit before text.** The dashboard writes `blackbox statement text read` (request id, doors, server count, statement count, truncated, from, to); the ops reader adds `statementText=N truncated=...` to its audit line. Never text, a hash, a host name, a path or a key. The line must reach the log FILE (a copy on stderr does not count); if it cannot be written the text is withheld (`withheld: "audit-failed"`; the ops reader returns nothing at all).
8. **First page only.** A later page (`cursor`) carries no text.
9. **Nowhere else.** No case file, export, snapshot, support bundle or pull holds or copies the text.

## What the reviewer must check

Code: `internal/bbtextgate`, `internal/blackbox/sqltext.go`, `internal/bbhistory/statementtext.go` (and `engine.go`, `multi.go`, `contract.go`), `internal/server/blackbox_history.go`, `internal/mcp/blackbox_history.go` with `bridge.go`, `internal/clicore/cmdtree/blackbox_history.go` and `ops_history.go`.

1. **Off means off.** No path enables a door or reads a `bb-sqlq` file while off. Test: `TestBL1211StatementTextIsServedByNoDoorAsShipped`, `internal/bbtextgate` tests.
2. **Door declaration.** `textDoor` is sent by the caller. The CLI, MCP and Code Mode bridges set their own. A process that can call the dashboard route directly (it needs the dashboard session) is the `app` door and needs only `app`: decide whether enabling `app` while `mcp` or `cli` stays off is acceptable, given that an agent on the same PC with the session could call the route.
3. **Scrubbing.** Try to get a value through `querytext.Scrub`. Known limit: **identifiers are kept** (table, column, procedure and database names). A customer name in an identifier, or an identifier written as an instruction, reaches the reader. D3 asks to keep structure; ruling (b) of the BL-810-822 record calls names customer-identifying. Decide whether this is acceptable per door, above all `mcp` and `codemode`, where the text leaves the machine for the AI client.
4. **Hash beside text.** Ruling Q9 and condition 5 of the BL-810-822 record say no hash is paired with text for MCP and Code Mode. D3 (later, owner) asks to keep fingerprints: `qHash` is returned with each text on `app`, `cli` and `ops`, and left out on `mcp` and `codemode` (Q9 applied after the review).
5. **Route strength (ruling (c), F-11).** The text goes only over the dashboard's own API (loopback, session) and the ops reader's standard output; never the recorder's plain-HTTP read key. Confirm, including the ops door over Salt.
6. **Access.** Each door uses the interface's existing authorisation; no extra scope is added. Confirm limited-grant MCP bridges still refuse the tool.
7. **Audit.** Fail-closed on a file write error or with no file log. The app log rotates: decide whether that retention is enough for an audit line.
8. **Local folder test.** `LocalSQLText` refuses UNC paths; a mapped drive letter or a mounted folder that points to a share is not detected.
9. **Containment.** The file opener takes only `bb-sqlq-<hour>` names inside the recording's `sql` folder; check links and reparse points against the Windows ACL handling of the other SQL files.
10. **Outside this packet.** The record-side scrub, the `queryText` switch and its consent are unchanged (ruling (c) first four bullets).

## Not built, not verified

- No screen (H9 has no approved prototype), so the `app` door has no UI.
- No text from a remote recorder (URL or key) or a share.
- Verified with synthetic recordings only. Not run against a live SQL Server or a real `bb-sqlq` file.
- The recorder writes one statement at most once in six hours, so a short range can show none although it ran.

## Enabling a door

Record the review here, then set that door to `true` in `internal/bbtextgate/gate.go`, update the two tests that assert the shipped state, and update the help and tool text that says statement text is not served.

## Review record

Independent security review of PR 1325, 23 December 2026 (relayed by the coordinating session; no reviewer name was given): **safe to merge with all doors off; no door may be enabled yet.**

| Door | Reviewer | Date | Record | Enabled in |
|---|---|---|---|---|
| (all five) | independent security review of PR 1325 | 2026-12-23 | not approved to enable | none |

### Open findings, per door

| Finding | app | cli | mcp | codemode | ops |
|---|---|---|---|---|---|
| Identifiers (table, column, procedure, database names) are kept and reach an AI client | | | open | open | open (the RC Agent reads this door) |
| Code Mode persists logs, result previews and call results in the case database (`internal/casestore/coderuns.go`, about lines 697-751) | | | | open | |
| Doors are not independent: the caller declares its own door, and one dashboard token serves them all | open | open | open | open | |
| Audit retention and attribution: the app log rotates and the line does not say who read (the `ops` audit line records the caller's account and is kept for 90 days, up to 64 MiB) | open | open | open | open | |
| A mapped drive or mounted folder that points to a share passes as local | open | open | open | open | open |
| Hashes and text in one answer: one request that names both `sqlDmv.qhash` and `sqlDmv.qtext` can put the hashes in the same answer's timeline, although `qHash` is left out beside the text (ruling Q9, condition 5). Settle before enabling doors | | | open | open | |
| Scrub gaps beyond those fixed below | open | open | open | open | open |

The scrubber is a list of rules, not a T-SQL parser. Further gaps seen while fixing, all of them also in the code before this PR:

- a call glued to a number (`IF @x = 1EXEC usp Smith`, `IF @x = 0x1EXEC usp Smith`) loses all or part of the word `EXEC` with the number, so the bare argument stays;
- a call glued to a bracketed name (`IF @a = [b]EXEC usp Smith`) is read as one word, so the bare argument stays;
- a statement of 64 KiB made of bracketed names with spaces takes about 2 s to scrub (`inValueList` reads the text so far again for each name).

### Fixed after the review

- Text is withheld unless the audit line was written to the log file. Before, the line counted as written when stderr alone took it. Test: `TestBL1211StatementTextIsWithheldWhenTheAuditFileWriteFails`. The `ops` door already withheld its whole answer when its audit file line could not be written.
- `qHash` is left out beside text on `mcp` and `codemode` (ruling Q9, condition 5). Test: `TestBL1211NoHashBesideTextForAnAIClient`.
- `IF (@a = 1)EXEC usp Smith` is withheld, and a hex value continued with a backslash was masked whole (such a text is now withheld, see below). Test: `TestBL1211ReviewScrubGaps`. Both are in `internal/querytext`, which the recorder and Code Mode's privacy scrub also use, so they are live whatever the door switches say; the `queryText` switch and its consent are unchanged. The review saw the code before these fixes.

### Second review of the scrubber, 23 December 2026

A security review of those `internal/querytext` changes found three blockers: they released text that was withheld before. Fixed, and **these fixes need a second review**:

- The words before an `EXEC` or `EXECUTE` are judged as a call of their own, glued to it or not (`usp_login Hunter2, 'x'EXEC usp2 'y'`). Glued words are read both as one word and as two, and either reading can withhold. Test: `TestBL1211WordsBeforeExecAreJudged`.
- A statement is judged in one pass. The time doubled with each `BEGIN`, `ELSE`, `THEN`, `TRY` or `CATCH`. Test: `TestBL1211ManyBranchesAreLinear`.
- Text with a hex value continued over a line (a backslash at the end of the line) is withheld whole. The first fix judged it joined and unjoined but kept the joined text, and a further review found that joining also hides the start of a word from the masking (`0x1\` then `AccountKey=...` kept the key). Withholding is stricter than `develop`, which kept such a text. Test: `TestBL1211HexContinuationHidesNoWord`.
- `TestBL1211NeverLooserThanBefore` compares random statements with the older judgement: none that it withheld is released.

### Third review of the scrubber, 25 December 2026

An independent review of the branch after the merge with `develop` (BL-1304, BL-1306): no door serves statement text, and no input was found where the scrubber releases what `develop` withholds or masks (3 million random inputs). One finding, fixed: judging each piece after `BEGIN`, `ELSE`, `THEN`, `TRY` or `CATCH` by itself made a 64 KiB statement take seconds. The one-pass judgement covers every such piece (checked on 5 million random token lists), so the piece-by-piece pass is removed. Test: `TestBL1211BranchWordsStayFast`. The open findings per door above still block enabling a door.
