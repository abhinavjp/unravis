# `unravis ops` one-shot reader: spec

Status: spec, 2026-12-06. Nothing built. Owner decisions: nachi, 6 Dec 2026 (wizard round 2: SERVER-ACCESS 1, LIVE-SOURCES A, SALT-LIMIT A).
Replaces: the always-on service plan (R4-ACCOUNT, `svc-unravis-agent`). That build is cancelled.
Builds on: `docs/ops/CLI-PARITY-PLAN.md` section 4.2 (OPS-02, OPS-03, OPS-09, OPS-S1). This spec answers OPS-S1.

## 1. Topology and goal

Each server has its own Unravis and Blackbox. The RC Agent (another team's) reaches a server through Salt. Salt runs commands as `NT AUTHORITY\SYSTEM`. The agent needs to read what Unravis knows about that one server: Blackbox recordings, audit data, cases. It must not be able to change anything.

Chosen shape: a **one-shot reader**. Salt runs `unravis ops ...`; it reads, prints one JSON document and exits. Nothing stays running. Nothing new listens. No token. No pipe change.

Out of scope (not chosen): grant file, always-on service, central pull.

## 2. Threat model, in one paragraph

SYSTEM controls the box. No check inside Unravis can stop someone who already is SYSTEM from reading files or killing processes. So the real limit on the agent is **its Salt identity** (what Salt lets it run). Our controls do three things: (a) make the reader safe by construction (read-only, capped, scrubbed), (b) put the one thing that touches Unravis's saved logins, a live read, behind one narrow Keeper operation with its own checks (section 6). SYSTEM can still call the Keeper, so section 6 and section 13 say plainly what that does and does not stop, (c) give the other team a written requirement to limit the agent to `unravis.*` (section 9).

## 3. Commands

```
unravis ops blackbox  --from T --to T [--group NAME ...] [--events | --summary] --json   # --events and --summary cannot be combined (checked in rc.88)
unravis ops audit     --from T --to T [--source NAME] [--kind K] [--include-text] --json   # recorded audit: events of the readable cases; --live is OPS-R4, not built
unravis ops case      list | show ID | series ID --from T --to T [--bucket 1m|5m|15m|1h] | events ID --from T --to T [--include-text] --json   # list and show take no window
unravis ops coverage  --from T --to T --json   # what is recorded in the window, per type, with gaps (from BL-963 logic); window at most 24 h, ends before now (checked in rc.88)
unravis ops live      --source ID [--database NAME] --op OP --from T --to T [--kind K] [--outcome O] [--controller C] [--action A] [--metric M] [--bucket-seconds N] [--limit N] [--dim D] [--top N] [--zone TZ] [--slow-ms N] --json   # OPS-R4b-5: one typed read of a MongoDB source marked AI-readable, via the Keeper
```

`ops case list` and `ops case show ID` take **no window**: they return metadata only (id, kind, state, locked, and for a readable case its title, times and counts), read from the case files with no database opened, and are bounded by a row cap of 200 (a cut is partial, exit 7). They still write an audit line. `case series`, `case events` and recorded `audit` need the case database (opening it writes) and are not built.

Rules for every verb that takes a window (every verb except `ops version`, `ops case list` and `ops case show`; this includes `ops coverage`):

- `--from` and `--to` are **required on the verbs that read rows over time**: `ops blackbox`, `ops coverage`, `ops audit`, `ops case series`, `ops case events`, `ops live`. UTC, RFC 3339 with `Z` or an offset. No zone: refused (exit 2). Answers are always UTC.
- They are **not taken** (and refused as unknown flags) on `ops version`, `ops case list` and `ops case show`: those read no time-bound rows. (`ops coverage` takes a window: the code has `NeedsWindow: true`, found 2026-12-10 on UK-01.) This is how the merged skeleton works (`NeedsWindow` per verb, PR 725).
- `--json` is the only output the agent should use; a table is for humans. Envelope and exit codes are the existing fixed table (`internal/clicore/codes.go`); the reader adds none. Used as: 0 ok; 2 `INVALID_ARGUMENT` (bad flag or time); 4 `PERMISSION_DENIED` (policy, not SYSTEM, not signed, not marked) and `CASE_LOCKED` (sealed case); 5 `NOT_FOUND` (source, case or group; **not 3**, 3 is "dependency unavailable"); 7 `INCOMPLETE` for both a **partial** answer and **busy**; 1 `INTERNAL` (including: the audit line could not be written, so nothing is returned).
- Audit open failures return no data and name a fixed reason. `access-denied` or `missing` is `PERMISSION_DENIED` (exit 4): run PowerShell as administrator. `locked` is `INCOMPLETE` (exit 7, the same as a busy reader; not marked retryable): try again in a few seconds. `full` is `INTERNAL` (exit 1): do not delete or edit audit files (a manual delete skips the anchor retention writes first and breaks the chain); an administrator frees space elsewhere on the drive or finds what blocks the clean-up (a backup or antivirus program). A full disk met while opening the log is also `full`; a file held by another program (sharing or lock violation) is `locked`. `chain-broken` is `INTERNAL`: do not delete or edit the folder (a broken chain is evidence; nothing is repaired automatically), an administrator reviews it first. `unavailable` and `other` are `INTERNAL` and need administrator investigation. The first read on a server needs an elevated shell or SYSTEM (as used by Salt) to create the audit folder; do not widen its DACL.
- **Telling partial from busy (both exit 7, same code `INCOMPLETE`):** a *partial* answer prints data: `ok` is true, `meta.coverage` is `"partial"`, and the data lists the caps hit (`truncated`, `caps`). A *busy* answer prints an error envelope: `ok` is false, no data, and the message says another read is running (or that the reader slots are not accessible). Callers should read `ok` first. A retry is right for busy and wrong for partial (narrow the window or lower the groups instead).
- `ops version` exists (merged in PR 725): `unravis ops version --json` returns the reader version, schema version (`opsSchema`), fixed caps, guard limits and the list of verbs. It takes no window, no slot and writes no audit line. The Salt module can call it to learn the verbs and caps.
- `--no-input` is always on. The reader never prompts.
- Structured flags only. No free text that reaches a shell, a path, or a query. Source and case ids are matched against what exists; they are never used as paths.
- Each answer lists `gaps` (never zero for missing), `truncated`, `caps` that were hit, and a stable `recordId` per row (same as BL-963).

**`ops suspects` (BL-1178).** `unravis ops suspects --from T --to T [--compare-from T --compare-to T] [--include-text]` lines up the one recording by time and key with the engine of the app route (`internal/correlate`) and names, rules out or cannot tell each suspect. Each window is at most 6 hours; the reader also reads the comparison window and the hours around the incident that the hourly server facts need. A part that a cap or a damaged file kept from being read is never ruled out. Names written by the host (processes, pools, dump files, services) are printed only with `--include-text`, scrubbed and marked untrusted. Salt: `unravis.suspects`.

**`ops doctor` (BL-1100).** `unravis ops doctor [--json]` takes no window and no option of its own. It runs the read-only Blackbox doctor (`docs/blackbox/DOCTOR.md`) inside the reader process, so SYSTEM starts no second program. The answer is rebuilt from the closed check ids, states, verdicts and reason registry: the report's facts, its own sentences and fix lines (account, port, instance) are never printed. It writes an audit line like every data verb; a row or wall cap gives a partial answer. The doctor's own file reads are bounded by its own deadlines and are not counted in the bytes-read cap. Salt: `unravis.doctor`.

## 4. Hard caps (all fixed in code, flags can only lower them)

| Cap | Value (proposed, measure before fixing) |
|---|---|
| Window `--to - --from` | 24 h; 7 d for `--summary` (one figure set per group, no rows) |
| Rows returned | 5,000 per call; groups 4 per call |
| Bytes read from disk | 256 MiB per call (same as `clioffline.DefaultMaxBytes`) |
| Bytes written to stdout | 2 MiB |
| Wall time | 60 s then stop and answer `partial` (exit 7). **Load, not duration:** the cap exists to stop a runaway, never to time out a slow disk; a slow read slows itself down, it is not killed early at a quiet threshold. |
| Memory | 256 MiB working set, enforced by a job object limit |
| Concurrency | 2 readers at once per host (named mutex); a third waits up to 10 s, then exit 7 `busy` |

Priority: the process puts itself in a **job object** with below-normal CPU priority, low I/O priority (`PROCESS_MODE_BACKGROUND_BEGIN`), kill-on-close, and the memory limit above. A parent that dies takes the reader with it.

Files are opened with **share flags** read/write/delete (`FILE_SHARE_READ|WRITE|DELETE`) so the recorder is never blocked or made to fail by the reader. No lock is ever taken. A file that changes under the reader is read up to the size seen at open.

Footprint budget (owner rule, 28 Nov): measure on a busy server with 5 concurrent runs at the largest window; publish CPU seconds, peak memory, bytes read and the recorder's own CPU delta during the run. The numbers go in the PR. If a run moves the host's CPU more than the Blackbox budget, the caps shrink, not the rule.

## 5. What each verb reads

| Verb | Source | Needs the backend running? | Needs a key? |
|---|---|---|---|
| `ops blackbox` | Blackbox recording files (`manifest.json`, samples, events, dumps): extends `internal/clioffline` (BL-391) with group, window and event reads | no | no (files are plain; read-key only guards Blackbox's own HTTP) |
| `ops coverage` | the same files; field names of `blackbox_get_coverage` (BL-963); the gap counts use the Coverage window's per-type rule (BL-1187) | no | no |
| `ops case` | the case store files of the **shared install** (see below); `list` and `show` read only the sealed manifests, no database; `series`, `events` and recorded `audit` read the events table of a case that is at rest, read only (`docs/ops/OPS-READER-CASE-DB-DESIGN.md`) | no | sealed cases need the master key or the case key: a locked case answers `locked` and nothing else; the reader never asks for a key |
| `ops audit` (recorded) | the EVENTS of the readable cases of the shared install (never the history store: it holds saved connections; owner decision 2026-12-06) | no | same as case |
| `ops audit --live` | a live source (MongoDB; SQL is not in R4) | no | **yes: the saved login. Section 6** |

**Which cases `ops case` reads (owner decision 2026-12-06).** Only the cases of the **shared install**: the cases folder the installer set up (`C:\ProgramData\Unravis\cases` by default), never a path, a user or an environment variable from the caller. The folder is found the way the app and the key keeper find it (`internal/datadir`, `Resolve` with an empty environment and the ProgramData folder from Windows, not from the caller's environment): it counts only when it is the very folder the installer recorded under `HKLM\SOFTWARE\Unravis` and its owner and access list pass the trust check (`TrustInstalled`). No shared folder at all: `NOT_FOUND` (exit 5). A shared folder that is present but has no installer record or is not trusted: `PERMISSION_DENIED` (exit 4). The reader never falls back to a person's own per-user cases folder. Cases in the shared install are sealed for this PC with the machine-scope key (kind `dpapi`: readable by SYSTEM) or with the master key or a case key (answered `locked`).

An answer never includes: host paths, addresses, keys, connection strings, case key text, ledger text, payloads that were not asked for. The field allow-list of the existing MCP tools is reused (`internal/mcp`), not re-invented.

## 6. Live sources and the Keeper rule (LIVE-SOURCES A, revised 2026-12-06 after the Opus review in `OPS-R4-REVIEW-RESULT.md`)

Decision: the reader may use saved logins only for sources an admin marked **AI-readable**. Unmarked sources are denied. Read-only DB logins and API keys are required. The first draft of this section is replaced; the review found it false in places (see section 13).

**Step 0, before anything else is built (OPS-R4a).** Today the Keeper's operations do not check who is calling: any SYSTEM process or interactive user can call `mongo.list`, `mongo.describe`, `audit.add`, `audit.payload` and `audit.record` and the write operations (`sql.save`, `sql.delete`, `bb.setKey`, `mongo.remember`). Fix, in `serveConn` before dispatch: a caller with SID `S-1-5-18` or in session 0 may use only an explicit allow-list: `ping`, `status` and the one R4 operation below. First confirm, by reading every client of the Keeper pipe, that none runs as SYSTEM today, and list what was checked. Tests that fail without the change.

**One operation, not a verb list (OPS-R4b).** The Keeper gets ONE composite, **seatless** operation, `ops.read`: resolve the source, check, open, run one typed read, close. It has its own class (1 run and 1 waiter; it does not share the audit budget with people) and its own caps inside the Keeper: a limit of up to 5000 rows, an answer of up to 2 MiB and 60 s. The Keeper never takes query text. The caller names a **typed operation** from the fixed list the Keeper already builds its own pipelines for: analyze, requests, activity, breakdown, coverage, stats, slowest, rollup. Payload and record are never returned; schema and field names only when asked. Raw `find`, `aggregate` and `count` are **not** offered: a raw aggregate opens server-side JavaScript, reads of unmarked collections (`$lookup`, `$unionWith`), server introspection and cost. The MCP field allow-list is applied **inside the Keeper before streaming**, and the URL query string is dropped (a request record also carries user id, address and agent; the MCP shape has none of them).

**The mark (policy).** The mark is a Keeper operation, not an edited file. It refuses SYSTEM and session 0 and requires an elevated caller in an interactive session. The policy lives in the Keeper's sealed store with a generation number, and a read fails closed if it cannot be read whole. An entry binds a **fingerprint of the record**: the saved-link id, host, username and authSource, the database (since BL-1007 an exact list of up to 100 databases, `docs/prototypes/ai-readable-mark/BUILD-PLAN.md`) and the collection. Any mismatch reads as unmarked, so a saved link rewritten later is not read under an old mark. Unmarked is the default. UI "Mark AI-readable" and the CLI twin are administrator-only and audited. An admin can roll the policy back (said in section 6a). The CLI twin is `unravis sources ai-readable mark | unmark | list` (R4b-5B, `OPS-R4B-PLAN.md`); it is a person's command only, with no MCP tool and no Code mode function, because it changes a security policy. The screen (BL-1007, AI access > Let the AI agent read this) changes the mark only through an elevated copy of Unravis (`--ai-readable-helper`): it reads the saved link and the policy again, shows them with the full database list, and sends `expectFingerprint` and `expectGeneration`, which the Keeper checks under its lock. `mongo.catalog` (names of databases and collections, never SYSTEM) feeds the picker. The change number per mark is kept in `<policy>.changes`, for display only, so the policy keeps its form.

**The Keeper checks, in this order, and refuses on the first failure** (refusal is logged with a reason, and the caller gets only a bare `refused`):

0. the existing rate limit and audit budget (the code runs them first; this is the real order);
1. the caller's **process SID = the pipe SID = `S-1-5-18`**, read from the tokens, never from an argument; the process handle is held through the whole check (no PID-reuse window);
2. the image is the install path recorded in HKLM (a path pin), its hash matches the install manifest, and it is Authenticode-signed with the Unravis release key (signer pin); `WinVerifyTrust` runs only after the SID check, so the Keeper never parses a file from a non-SYSTEM caller;
3. the source is marked and the record fingerprint matches;
4. the operation is on the typed list for that source type;
5. the login is read-only, checked with the existing privilege checks (`bbmongo/privileges.go`) on every read or with a short cache; a login that can write is refused.

**SQL is left out of R4.** The Keeper has no SQL audit or Blackbox read operation today (only fixed health checks), so "only fixed queries" describes code that does not exist. SQL comes back as its own slice once the statements are written into this spec, with bound parameters only.

**Where the secret goes.** The Keeper runs the read and returns rows, never a password; no unseal happens in the reader. The hand-over fallback (`sql.handover.*`) is not used: it refuses session 0 and is minted from a person's session, so it cannot serve Salt, and it would put the plaintext login in a process the agent drives.

**Auditing.** The R4 operation fails closed: no audit line, no read. The Keeper log gets a log-only `reason` field (check number, image path, hash, policy generation); refusals are folded so a stream of them cannot push older lines out; a request id appears in both logs (the ops-audit log and the Keeper log).

**What the policy cannot do** (said plainly): the check stops an unsigned or casual caller. It does not stop a determined SYSTEM attacker: any local admin can become SYSTEM; debugger attach, injection into the signed process or rename-while-running defeat the image check; DLL search order is not verified; SYSTEM running as the Keeper's account can unseal its stores. That is why read-only DB logins are required and why section 9 exists. The identity check on a SYSTEM caller from a Salt-launched process is **unproven until the elevated spike has run** (`go test -count=1 -v -run SYSTEM ./tools/ops-spike/...`, needs nachi); R4b is built to that design and says "unverified" until then.

## 6a. Rollback, the installer pin, known limits and what is unverified (R4b-6, 2026-12-07)

**Rollback and unmark.** The policy can be rolled back and unmarked. `unravis sources ai-readable unmark --source ID` removes a mark. The sealed policy file carries a generation number, but an administrator of the PC can restore an older copy of it (older marks) and that is not detected; the sealing stops a copy from another PC and an unaudited edit, not a rollback. A saved link that is rewritten after it was marked reads as unmarked until it is marked again (`ai-readable list` shows `current` no).

**The installer pin (built, not verified on a real install; OPS-R4B-I1, 2026-12-07).** For a per-machine ("for everyone") install the installer writes three values under `HKLM\SOFTWARE\Unravis`: `OpsReaderPath` (REG_SZ, full path of the installed `bin\unravis.exe`), `OpsReaderSHA256` (REG_SZ, lower-case hex SHA-256 of that file) and `OpsReaderSigners` (REG_MULTI_SZ, lower-case hex SHA-256 thumbprint of the leaf certificate that signed it). The code is `internal/setup/readerpin.go` (step `reader-pin`, which runs at install, upgrade and repair, so an update that replaces the program rewrites the record, and which the uninstall removes) and `internal/setup/image_windows.go` (the hash and the signer thumbprint, taken from the exact installed file after it is in place, with the same steps as the Keeper's `Inspect`). The values go into the key the installer already makes for the shared-folder record, with the same permissions (owner Administrators; SYSTEM and Administrators full; ordinary users read only), and the record is checked with `datadir.ReaderPin.Validate` before it is written and read back through `datadir.ReadReaderPin` afterwards. A per-user install writes nothing. A build with no valid Authenticode signature (a development build) gets **no** record (an empty signer list is invalid and a thumbprint is never invented): any older record is removed and the installer says that the AI reader will be refused because the build is not signed. A problem writing or confirming the record is reported in the installer's result (and its log) but never fails the install: the app works, only the AI reader is refused. The record is rewritten by `unravis-setup --upgrade` (the only thing that replaces the program on update: the updater starts setup, the desktop shell does not replace files); a rollback to a version that predates this record leaves the newer record, whose hash then no longer matches, so the Keeper refuses (the safe failure). Without the record the Keeper has no pin and refuses every caller, so `unravis ops live` ends PERMISSION_DENIED. Known limits of the pin (found by the security review, all need an administrator): the installer pins whichever validly signed `bin\unravis.exe` is in place, so an administrator who puts back an older signed build and runs setup gets that older build pinned (the pin proves which file, not which version); a failed read-back of the record removes it, so the AI reader is refused until setup is run again; the thumbprint is of the signing leaf and setup has no built-in allow-list of signers.

**Known limits of the caller check.**
- The image is hashed and its signature checked from the file at the recorded path, not from the image mapped into the running process.
- Rename-while-running (or replacing the file after the process started) is a known limit.
- In-process injection into the signed reader (a debugger, a loaded DLL, a hook) is out of scope.
- The Keeper refuses a caller whose process was created after its pipe connected (a reused process id), and one that has ended when the check ends.
- `ops.read` answers only SYSTEM, only the eight typed reads, and every row keeps only an allow-list of fields: no id and no URL.

**PROVEN LOCALLY (2026-12-07, nachi, elevated spike, commit 93c9341b):** a scheduled SYSTEM process is identified by the same pipe-peer code as S-1-5-18 in session 0, and a SYSTEM child runs in the job object with no console (details: `OPS-READER-R0-RESULTS.md`). **UNVERIFIED (not run on any real machine):** (1) the SYSTEM identity check from a **Salt-launched** process and through the real Keeper (the spike used throw-away helper programs); (2) whether the Keeper's virtual service account can open a SYSTEM process and its token; (3) whether the reader's program file can be opened for reading with writers locked out while it runs; (4) the `WinVerifyTrust` success path on a really signed file; (5) a real MongoDB source read through the Keeper; (6) the Salt path; (7) `connectionStatus` (the read-only login check) on a server with authorization off; (8) the `sources ai-readable` verbs against the real Keeper service and an elevated terminal. Salt cannot mark: `ops.mark` refuses SYSTEM and session 0, so marking is always a person at an elevated prompt.

## 7. Scrubbing and untrusted text

- Every string from outside Unravis (log lines, event messages, query text, case titles) goes through `internal/secretscrub` before it is printed. Planted-secret tests for each verb.
- Every such string is wrapped as data: the JSON puts it under `text` fields inside objects marked `"untrusted": true`, and the envelope carries `"untrustedText": true`. This is for the agent: text in a log must never read as an instruction (prompt injection). The reader never follows or evaluates anything it reads.
- Query text and case titles are off by default. A flag (`--include-text`) turns them on; it is still scrubbed and still marked.

## 8. Audit of every call

Every `ops` run writes one line to a local, append-only, hash-chained log (OPS-09): time (UTC), caller SID, parent process, verb, arguments (scrubbed), window, rows, bytes, caps hit, outcome, duration. The log folder is owner/Administrators/SYSTEM only. **A failed audit write fails the command** (nothing is returned without a line). Refusals are logged too. Retention: 90 days, size-capped.

Not logged: `ops version` (it reads no data and takes no slot), and a usage error made before a verb is known (an unknown verb, a bad option on the `ops` group itself). Every refusal of a data verb is logged on a best-effort basis and only when the audit folder already exists (a refused call never creates it): a bad `--timeout`, `--output-file`, `--request` or format, an option that does not parse, a bad window or limit, busy.

## 9. Salt module and requirement for the other team (SALT-LIMIT A)

Two deliverables, neither deployed to a server without nachi's own word:

1. **Salt execution module `unravis.*`**: functions `unravis.blackbox`, `unravis.audit`, `unravis.case`, `unravis.coverage`, `unravis.version`. Each builds the argument list itself from typed, validated parameters (UTC times, ids matching `^[A-Za-z0-9._-]{1,64}$`, groups from an allow-list), calls `unravis.exe` with the list (no shell, no `cmd.run`, no string concatenation), and returns the JSON. Unit tests with hostile inputs (quotes, `&`, `..`, newlines, very long strings).
2. **Written requirement** (`docs/ops/SALT-AGENT-REQUIREMENT.md`): the agent's Salt identity is limited by the master's `publisher_acl` / `client_acl` or an external-auth ACL to `unravis.*` and `test.ping` on the allowed minions; `cmd.run`, `cmd.script`, `state.*`, `file.*`, `pkg.*`, `cp.*` and `salt.*` wildcards are not allowed. This is the only control that truly limits a SYSTEM-level caller, and it belongs to the other team.

The module lives in `tools/salt/_modules/unravis.py` (coordinate with the Salt module thread before naming files).

## 10. Parity (owner rule 2026-12-03)

| Door | Equivalent |
|---|---|
| CLI | `unravis ops ...` is the door |
| MCP | read tools only: `ops_blackbox`, `ops_audit`, `ops_case`, `ops_coverage`, `ops_live`; same caps; refused on scoped bridges |
| logs and diag (BL-1022) | CLI `unravis ops logs list/tail/search` and `unravis ops diag status/bundle` (kinds app, crash, setup, blackbox, factory, ops-audit, keeper-audit; the two audit logs only here, with an allow-list of fields per log). The plain `unravis logs` and `unravis diag` serve the four per-user logs without the guard and audit line, and the MCP tools `logs_*` and `diag_*` wrap them. Design: `docs/ops/LOGS-AND-DIAGNOSTICS-DESIGN.md`; user doc: `docs/ops/LOGS-AND-DIAGNOSTICS.md`. |
| ops live (R4b-5) | CLI `unravis ops live --source ID --op OP --from T --to T [filters] --json`; MCP `ops_live`; Code mode `unravis.ops_live`. One typed read of one MongoDB source marked AI-readable, asked of the Keeper (`ops.read`). The answer is marked untrusted and scrubbed (it carries controller and action names and URL paths), unlike the four other tools, which refuse text. Unverified: needs the elevated SYSTEM spike and a real source |
| Code mode | `unravis.ops_*` with the same typings and descriptions |
| UI | only the mark: "AI-readable" toggle on a source (Sources screen), with the CLI twin `unravis sources ai-readable mark | unmark | list` (built; no MCP tool or Code mode function on purpose, it changes a security policy). Prototype pipeline first (Impeccable and AI Slop Detector, goldfish review, nachi approves) before any `web/src` change |

Write operations: none. A test fails if any `ops` verb gains Allow in a write column of the capability matrix.

Self-documenting: every command has Short, example and flag usage; every MCP tool and input has a description.

### ops live (OPS-R4b-5)

`unravis ops live` is the reader side of section 6. A mark may list several databases (BL-1007, `sources ai-readable mark --database A --database B`); `--database` (MCP and Code mode: `database`) then picks one by exact name and is required. Marking stays closed to MCP and Code mode. It checks every flag (the source id, one of the eight operations, the filters, limits and the zone) and refuses a bad one before the guard and before any Keeper call. It builds the typed `ops.read` input (the baseline of analyze, requests, slowest and breakdown is the window of the same length right before `--from`; kind, outcome and metric default to all, all and total; the bucket defaults to the smallest round size that keeps both windows in 120 buckets), makes a request id (`ops-` and 16 hex characters), writes it in the ops audit line (`reqId=...`) and sends it to the Keeper, which writes it in its own log. It dials the fixed Keeper pipe (never an environment variable) and reads the streamed answer (2 MiB and a small margin), decodes it, scrubs every string and member name with the shared chain, and prints `{"op": OP, "answer": ...}` with `meta.untrustedText` true. The Keeper's `refused` is the one sentence "That source is not available to the AI reader." (PERMISSION_DENIED, exit 4, logged as refused); `busy` is INCOMPLETE (exit 7); `unavailable` or a Keeper that is not running is UPSTREAM_UNAVAILABLE (exit 3, retryable); nothing the Keeper says is printed. The MCP tool `ops_live` runs the same command; an answer over its 96 KiB frame comes back partial with no data. There is no cursor option, so paging past the Keeper's first page is not possible. Unverified: tested against a fake Keeper server over an in-memory pipe, never against a real Keeper service account or a real MongoDB source.

## 11. Unknowns to test first (slice 0)

- **U1.** Can the Keeper identify a SYSTEM caller from a Salt-launched process, and serve a read without re-sealing anything? (test on UK-01 with a read-only test run; no write step)
- **U2.** Can cases be read from files without the backend running? The case files are sealed (DPAPI, master key or case key). Expected answer: Blackbox yes, cases only when not sealed under a key the reader can use; otherwise `locked`. If most cases are locked, `ops case` is a thin "what exists and is it locked" verb and the agent uses recorded Blackbox data instead.
- **U3.** Does the job object low-I/O priority work from a Salt `cmd` session (session 0)?
- **U4.** Does the signed-binary check (Authenticode + install manifest) work offline on a server with no internet?

## 12. Slices and plan (small PRs)

| Id | Slice | Review |
|---|---|---|
| OPS-R0 | Spike for U1 to U4: test code and a short result note. No product change | none |
| OPS-R1 | `ops` group skeleton: window parsing, caps, job object, share-flag file open, envelope, exit codes, local hash-chained audit (OPS-09), scrub plus untrusted marking, `ops version` | Opus (audit log, caps) |
| OPS-R2 | `ops blackbox` and `ops coverage` from files | Sonnet |
| OPS-R3 | `ops case list` and `show` (files only; PR 729) | Sonnet |
| OPS-R3b | `ops case series`, `ops case events`, recorded `ops audit` (read-only database path; Opus review of that path before merge) | Sonnet + Opus review |
| OPS-R4a | Keeper hole: in `serveConn`, SYSTEM and session 0 may call only ping, status and the R4 operation; list of clients checked; tests that fail without it | **Opus review before merge** |
| OPS-R4b | The seatless composite operation `ops.read` with typed MongoDB reads, the fingerprint-bound mark (Keeper operation), the image check, log reason field, then `ops audit --live`. MongoDB first, SQL later | **Opus security review before merge** |
| OPS-R5 | MCP tools and Code mode bindings, parity rows, self-documenting tests | Sonnet |
| OPS-R6 | Salt module `unravis.*`, hostile-input tests, `SALT-AGENT-REQUIREMENT.md` (not deployed) | Opus (argument building) |
| OPS-R7 | Footprint run on a busy server, 5 concurrent, largest window; live test through Salt on BG-SRV-UK-01 (read-only; any write step needs nachi's own message) | none |
| OPS-UI | "AI-readable" mark on a source: prototype first | prototype pipeline |

Order: R0, then R1, then R2 and R3 in parallel, then R5, R4 with the review, R6, R7. Every PR targets `develop`, has a `## Parity` section, tests that fail without the change, and its footprint numbers.

All implementation runs on nachi's PC (DESKTOP-QQDVSD1) through the delegate and hub-delegate skills. Live checks on real servers are not claimed until run.

## 13. Not done by this design (said plainly)

- It does not stop a SYSTEM attacker who is not the agent. Only the Salt ACL does. Until R4a is merged, any SYSTEM process or interactive user can call the existing Keeper operations directly, writes included.
- What SYSTEM can do even with R4: call the Keeper operations on its allow-list, run as the Keeper's account and unseal its stores, impersonate a signed-in user on the pipe, rewrite or roll back the policy, and delete both audit logs unless the Salt ACL stops it. Any local admin equals SYSTEM. Every interactive user can already read every saved source through the Keeper; the mark does not change that. "Salt `publisher_acl` is the only real limit" is correct.
- It does not read a locked case.
- It does not read a source nobody marked, even if the agent asks nicely.
- It does not write, update, restart or grant anything.

## 13a. Residual risks (R1 review)

- **Global-namespace pre-creation of the slot names.** The reader slots are `Global\` named mutexes with a protected DACL (SYSTEM, Administrators and the account that runs the tool; no `AU`). A hostile local user can still create those names first, with a DACL that denies the reader (a plain mutex needs no special privilege). The effect is that every call is refused (`guard: reader slots are not accessible`, exit 7), never a wrong answer. The full fix is a private namespace or an object that the installer creates; follow-up.
- **Deletion at the end of the log is not detected.** The hash chain proves that what remains is intact. A one-shot reader cannot know that later lines or the newest file were deleted. A second copy of the newest (seq, hash) outside the folder is a follow-up.
- **A folder pre-created by another account causes a refusal (a denial of service).** The audit folder is never taken over: a folder that is a link or junction, belongs to another account, or has a DACL that lets another account write, is refused with an action for an administrator (delete the folder). Until then every data call fails closed, because nothing is returned without an audit line.
- **The installer should create the folder** (`%ProgramData%\Unravis\ops-audit`, protected DACL: SYSTEM, Administrators, the service account, inheritable), so that no low-privilege user can be first.
