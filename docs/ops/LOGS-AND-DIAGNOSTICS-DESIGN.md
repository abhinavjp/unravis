# Logs and diagnostics through CLI, MCP and Code Mode: design note (BL-1022)

Status: design, 2026-12-09. Opus review done (APPROVE WITH CHANGES); the changes are folded in section 10 and override anything above that conflicts. Owner ask: nachi, 9 Dec 2026 ("read-only logs and diagnostics through the CLI, MCP and Code Mode, and update the help for all three").
Builds on: `docs/ops/OPS-READER-SPEC.md` (BL-990 reader, caps, guard, audit, scrub), `docs/ops/SALT-AGENT-REQUIREMENT.md` (BL-991 Salt module).

## 1. Goal

An AI (or a person) debugging Unravis on a PC or a server can read Unravis's own logs and a one-page health picture without opening files by hand, through the same three doors as everything else: CLI, MCP tools, Code Mode. Read-only, scrubbed, marked as untrusted text, bounded, and cheap enough to run on a busy server.

## 2. What counts as a log (fixed catalogue, no paths from the caller)

The caller names a **kind** from a closed list. The reader maps the kind to a folder it works out itself (`datadir`, `appdirs`, `applog.DefaultDir`, `datadir.Resolve` with an empty environment for the shared folders, as `ops case` does). No path, glob, file name or environment variable ever comes from the caller.

| kind | what | where | format | readable by |
|---|---|---|---|---|
| `app` | the app's journey and error log (`unravis.log`, `.1` to `.4`) | per-user logs folder | slog text lines | the person |
| `crash` | finished crash reports (`crash-*.txt`; `.pending` raw files are NEVER read) | crash folder | text blocks | the person |
| `setup` | installer logs | `setup-logs` | text | the person |
| `blackbox` | the recorder's own notes and errors | its log files in the recorder folder | text / NDJSON (confirm in P-01) | the person or an administrator, whatever the OS allows |
| `ops-audit` | the reader's hash-chained audit of every `ops` call | `%ProgramData%\Unravis\ops-audit` | NDJSON per day | administrators, SYSTEM (owner, Administrators, SYSTEM ACL) |
| `keeper-audit` | the key keeper's audit log (who asked the keeper for what) | `<shared root>\keeper\audit.log`, `.1` to `.N` | NDJSON | administrators, SYSTEM, the keeper account (folder ACL) |

Not in v1: `mcp-audit` (SQLite, no log text), case databases, the history store (holds saved connections), the Windows event log, IIS logs (BL-1002 owns them). Listed in the doc as "not offered, on purpose".

## 3. The access path to the admin-only logs (the decision)

Options asked for: (A) a new typed Keeper operation `logs.read`; (B) the `unravis ops` reader reading the files itself under its existing caller checks.

**Choice: B. No new Keeper operation.**

- Both admin-only logs are plain NDJSON files in folders whose ACL already admits SYSTEM and Administrators (ops-audit: owner, Administrators, SYSTEM; keeper folder: SYSTEM, Administrators, the keeper account, nothing inherited, checked by `datadir.TrustInstalled` / `CheckFolder`). The Keeper adds no protection to a file SYSTEM can already open, and it does not unseal anything here: the audit log is not sealed.
- A Keeper operation would put one more entry on the SYSTEM allow-list that OPS-R4a just closed (`ping`, `status`, `ops.read` only), widen the code that runs with the keeper's rights, need its own image pin, rate class and review, and still be bypassable by the SYSTEM caller reading the file directly. More surface, no more safety.
- So the reader opens the file directly, with: the OS access check (a plain user gets `PERMISSION_DENIED`, exit 4, a fixed sentence, never the path); the reader's guard (job object, below-normal CPU and I/O priority, two slots, caps, wall budget); the ops audit line for every call (a failed audit write fails the call); the shared-folder trust check for the keeper folder (not trusted: `PERMISSION_DENIED`; no shared folder: `NOT_FOUND`, never a fall back to a per-user folder); share flags read/write/delete so neither the keeper nor the reader of the ops log is blocked; read up to the size seen at open.
- `ops-audit` is read through the `auditlog` package's reading functions where they exist, otherwise through the same bounded line reader; the hash chain is **reported** (`chainOk` from the bounded quick scan) and never repaired.
- A person who is not an administrator who asks `unravis logs tail --kind keeper-audit` gets the same refusal. Reading these two kinds is therefore the same right as reading the files in Explorer, no more. What it adds is that the SYSTEM caller through Salt is audited by the ops audit line.
- Residual risk, said plainly (as OPS-READER-SPEC section 13): SYSTEM can read and delete these files without Unravis. The reader's marking and caps protect the AI that reads, not the file. The ops-audit and keeper-audit lines carry caller SIDs, process ids, parent image paths, record ids, request ids and refusal reasons: they are scrubbed like any other text and marked untrusted, and the SID and image path of the CALLER are not hidden (an administrator would see them in the file); the reader's own copy of a record id stays an opaque id.

## 4. Commands

Two doors for the same core, `internal/logread` (new package: catalogue, resolvers, bounded line reader, filters, scrub, shaping; no cobra, no MCP):

```
unravis logs list   [--kind K]                                    # which logs exist: kind, readable now, files, bytes, newest, oldest
unravis logs tail   --kind K [--file N] [--lines N] [--level L] [--since T] [--until T]
unravis logs search --kind K --text WORD [--file N] [--max-matches N] [--level L] [--since T] [--until T] [--context N]
unravis diag status                                                # one page: version, install layout, app, recorder, keeper, log health, disk
unravis diag bundle [--lines-per-log N] [--output-file PATH]       # status + a scrubbed tail of each readable log, one bounded document
unravis ops logs  list|tail|search ...                            # the same, through the ops reader runner (guard, slots, audit line): the Salt route and the admin-only kinds
unravis ops diag  status|bundle ...
```

Rules:
- Offline: none of these needs the app to run (that is when they matter). They are registered like `ops` (no attach).
- `tail`: newest lines first read from the end of the newest file with a seek, never the whole file. `--lines` default 100, hard cap 500 (MCP: 200). `--file N` picks the Nth rotated file (0 = current; a number, never a name).
- `search`: a literal, case-insensitive substring (no regular expression, so no ReDoS), 2 to 128 characters, at most 500 matches, at most 4 context lines each side. It reads the files newest first, at most 8 MiB per call, then stops and says `coverage: partial` with the cap in `truncated`.
- `--level` is `error|warn|info|debug|all` and only applies to kinds whose lines carry a level (app); for others it is refused (INVALID_ARGUMENT), never silently ignored. `--since/--until` are UTC RFC 3339 (no zone: refused) and apply to kinds with a line time; a line without a time is kept only when neither is given.
- Every line is cut at 2 KiB (marked `cut`), control characters are replaced, and the answer is cut at 2 MiB (CLI) / 96 KiB (MCP and Salt) with `coverage: partial`.
- Exit codes: the fixed table (`clicore/codes.go`), none added: 0 ok; 2 bad argument; 4 refused (OS access, untrusted folder); 5 no such kind or file; 7 partial or busy.
- `diag bundle --output-file` is the only thing that writes anything: it reuses `clicore/outfile.go` (owner-only, refuses to overwrite, no parent traversal, never inside a log folder). The MCP tool and the Salt entry take no file option: they return the document. The `ops` form takes none either.

## 5. Safety (applies to every kind)

- **Scrub every line** through the shared chain (`internal/ops/scrub` over `internal/secretscrub`, then its profile folder mask: every user's folder below `Users` or `Documents and Settings`, and the reader's own wherever it is, shows as `%USERPROFILE%`) BEFORE a line is counted, searched, filtered or returned. Search and level filters run on the scrubbed text, so a search cannot be used to find a secret by its presence. Known plaintext in the real `unravis.log` on this PC: the one-time launch link (`/launch?c=...`); it must be masked. Crash text is already sanitized by `crashlog` at write time and is scrubbed again on read.
- **Untrusted marking**: the answer envelope carries `untrustedText: true`; every log line is a string under `data.lines[].text` inside an object with `"untrusted": true`; the MCP shape lists `data.lines` as untrusted so the host wraps it. A log line must never read as an instruction. The reader never evaluates, follows or fetches anything it reads.
- **No new secrets path**: no password, key, token, connection string or case text can come out because none is read: no sealed file is opened, no database is opened, no keeper operation is called.
- **Bounded and cheap**: at most 8 MiB read per call (a lowering flag cannot raise it), 64 files listed, wall budget as the ops runner (load, not a kill timer), job object and low priority when run through `ops`, no file written (except the explicit bundle output file), no lock taken, share flags read/write/delete. The footprint is measured (P-09): CPU seconds, peak memory, bytes read, with the app and the recorder running.
- **Refusals do not echo**: a refusal says "not available to you" or "no such log"; it never repeats a path, a SID, a user name or a caller's text.
- **Hostile input tests**: kind not in the list, `..`, drive letters, UNC, device names, `--file` out of range, huge `--lines`, NUL and newline in `--text`, a symlink or junction placed in a log folder (not followed: reparse points are refused), a log file that is a directory, a file larger than the cap, a line of 10 MB without a newline, a half-written last line, invalid UTF-8, a file rotating while read.

## 6. `diag status` and `diag bundle`

`diag status` reports, from reads that already exist (no new collection): reader and app version and build, install layout (this user / for everyone), whether the app answers (the `doctor` logic, 5 s cap), whether the recorder and the keeper are installed and answering a `status` ping (the keeper ping only when the shared layout exists; refusal is a finding), per-kind log health (exists, readable, files, bytes, newest time, counts of `error` and `warn` lines in the last 24 hours from a bounded tail of 1 MiB), the ops audit chain verdict (bounded quick scan), free space of the data folder's drive and the log folders' sizes, and the last crash report's time. Each finding is `ok`, `warn`, `fail` or `unknown`, with a one-line plain reason, so a first-time reader can see what is wrong without reading logs.

`diag bundle` is `diag status` plus the scrubbed tail of every readable kind (default 50 lines each, cap 200), one document, same caps, same marking. Nothing leaves the PC by itself.

## 7. Parity, help and self-description

- CLI: `unravis logs`, `unravis diag` and the `ops` forms, each with Short, a Long, an example and a usage line on every flag (the self-documenting tests).
- MCP: `logs_list`, `logs_tail`, `logs_search`, `diag_status`, `diag_bundle`, read-only annotations, every input with a description. They follow `ops_*`: each call starts the signed `unravis.exe logs|diag ... --json` as a child with a fixed argument list built from typed, validated input, a scrubbed environment, one call at a time and 12 a minute, refused on a scoped bridge (the logs of the PC are not for a host that sees one source). Output shape: `data.lines` untrusted.
- Code Mode: `unravis.logs_list|logs_tail|logs_search|diag_status|diag_bundle` come from the same tool list and typings (`unravis code types`) and carry the same descriptions.
- Salt: `unravis.logs_list|logs_tail|logs_search|diag_status|diag_bundle` in `tools/salt/_modules/unravis.py`, built from the allow-list table, calling `unravis ops logs|diag`, no shell, kind from an enum, numbers range-checked, caps lowered below the reader's. Written in the module and its tests; NOT deployed (needs nachi's own go).
- Help for all three is updated in the same pass: `unravis help`/`--help` text, the MCP tool descriptions and `audit_get_guide`-style guide text (`internal/capabilities/docs.go`, `docs/llms.txt`, `internal/capdata/llms.txt`), the Code Mode typings, `docs/mcp/CHANGELOG.md` (`## Contract` entry), `docs/ui/entrypoints.json`, the capability matrix (`internal/clicap/matrix.go`) and regenerated golden files (`internal/capdata/capabilities.json`, `cmdtree/testdata`, schemas).
- UI: none in this item (no `web/src` change), so no prototype. The Parity section of the PR says CLI, MCP and Code Mode are all new; UI `no: diagnostic reads for AI tools; later: BL-1023` (a "Send logs" screen is a separate prototype-first item).
- Doc: `docs/ops/LOGS-AND-DIAGNOSTICS.md` (what each kind holds, who may read it, caps, what is never read, how to read the answer, examples for the three doors and Salt).

## 8. Packets

| P | What | Who |
|---|---|---|
| P-01 | `internal/logread`: catalogue, resolvers, bounded reader, filters, scrub, shaping, planted-secret and hostile-input tests | main session (security-relevant), Opus review |
| P-02 | `unravis logs` CLI group (list, tail, search) | hub Sonnet-class, reviewed |
| P-03 | `diag status` and `diag bundle` core and CLI | hub, reviewed |
| P-04 | `unravis ops logs` and `ops diag` through the runner (guard, audit line, admin-only kinds, trust check of the keeper folder) | main session (security-relevant) |
| P-05 | MCP tools, shapes, scoped-bridge refusal, output schema, bindings | hub, reviewed |
| P-06 | Code Mode typings, capability matrix, entrypoints, goldens, schemas | hub, reviewed |
| P-07 | Salt module entries and pytest hostile-input tests (not deployed) | hub, reviewed |
| P-08 | Help text, `LOGS-AND-DIAGNOSTICS.md`, llms and guide text, changelog | hub |
| P-09 | Live run on this PC's real logs and the footprint numbers | main session |

## 9. Questions for the reviewer

1. Is B (no Keeper operation) sound, or is there a reason the keeper log needs a Keeper-side read that this note misses?
2. Does reading `ops-audit` while the reader itself writes to it risk a self-feeding loop, a lock, or an inconsistent chain read? (This note says: no lock, read to the size seen at open, report the chain verdict only.)
3. Is a literal-only search over scrubbed text enough to stop a search used as a secret oracle? Is there a leak in context lines or line cuts at 2 KiB?
4. Should the per-user kinds be refused through the ops route when the caller is SYSTEM (a SYSTEM caller has no per-user folder; the note resolves per-user kinds to the shared layout's folders only)?
5. Is anything in section 5 missing for a log that a hostile local user can write to (the app log is in a per-user folder: a user can plant lines)?

## 10. Opus review result and the decisions it changed (binding)

Verdict: APPROVE WITH CHANGES. B (no new Keeper operation) stands. The reason in section 3 that "SYSTEM can already open the files" is withdrawn for the Salt agent: its Salt ACL (`unravis.*` only) is the real limit (OPS-READER-SPEC sections 2 and 9), so `unravis.logs_*` WOULD give it files it cannot reach today. The route therefore returns less than the file holds.

1. **Field allow-list per route** (one table in `internal/logread`, `exposure.go`, tested; P-05 and P-07 only consume it). Admin-only kinds are served only on the `ops` route (ops, Salt). `keeper-audit` returns only `time, op, outcome, repeated, reqId`; `Reason`, `Name`, `PID`, `Session`, `Record` are dropped and `SID` becomes a class (SYSTEM, administrator, user, service). `ops-audit` drops other callers' `args`, reduces `callerSid` to a class and `parentImage` to a base name. Parent images and paths are shown by base name only (profile paths reveal user names).
2. **Admin-only kinds only under `ops logs`**; plain `unravis logs` refuses them (the same sentence as "no such log"). They are NOT in the MCP kind list in v1. MCP and Code Mode offer `app`, `crash`, `setup`, `blackbox`.
3. **Launch code**: add a static `/launch?c=` (and `launch?c=`) rule to `internal/secretscrub`, with a test that runs in a fresh process (the app log's in-process ephemeral list is empty in a reader) and a planted-code test on read.
4. **Scrub forward with `secretscrub.Carry`**: each file is scrubbed from at least 200 lines (or 64 KiB) before the window, and that lead-in is discarded, so a value whose key sits above a tail or search window is still masked. A line over 256 KiB is withheld whole and never cut before scrubbing. Scrub, then filter, then cut.
5. **`--text` is a free-text flag** (`opsFreeTextFlag`): the ops audit line records `text=<n chars>`, never the text, so searches do not feed later searches.
6. **Chain verdict through ops is ok-or-fail**: the runner's `auditlog.Open` quick scan already fails every ops call with INTERNAL on a broken chain, so `diag status` reports `ok` or the failure as a finding. `VerifyDir` is never run per call (it holds the folder lock). An unterminated last line of a log is dropped, not shown.
7. **Open with `CreateFile` and `FILE_SHARE_READ|WRITE|DELETE`** (Go's `os.Open` omits DELETE, which would block keeper rotation and ops-audit pruning). Tests rename and delete a file while it is open.
8. **Every folder on the SYSTEM route passes `CheckFolder`** and is checked by handle after opening (final path, reparse flag, link count 1). Per-user kinds are refused for a SYSTEM caller (no per-user folder; `diag status` skips the per-user `doctor` and app check when SYSTEM).
9. **Parsed `level` and `time` come from untrusted lines**: `diag status` counts are labelled "parsed from untrusted lines" and no parsed field is promoted to a trusted field. MCP keeps the untrusted-text pass-through (`opRunWith` passText) and the scoped-bridge refusal. `.dmp` minidumps join `.pending` in the never-read list.
10. **All per-kind tails in `diag status` and `diag bundle` share the one 8 MiB read budget.**
11. **Packet owners**: the exposure table, the secretscrub rule, the scrub/Carry reader and the P-05 pass-through review stay on the main session; hub workers get synthetic fixtures only, never real log content (the live `unravis.log` holds launch codes).
