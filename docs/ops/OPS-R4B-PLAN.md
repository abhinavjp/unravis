# OPS-R4b plan: typed MongoDB live read through the Keeper (2026-12-06)

Status: plan. Nothing built. Spec: `OPS-READER-SPEC.md` section 6 (revised after `OPS-R4-REVIEW-RESULT.md`). R4a (the Keeper refuses SYSTEM and session 0 except ping and status) is PR 739 and must be merged first. Owner decision (nachi, asleep, coordinator's recommendation taken 2026-12-06): typed reads only, MongoDB first, SQL later.

## Packets, in dependency order (each a small PR to develop, tests that fail without the change)

| Id | Packet | Depends | Review |
|---|---|---|---|
| R4b-1 | Policy store in the Keeper: a sealed file with a generation number; entries bind (saved-link id, fingerprint of host + username + authSource, database, collection, allowed typed operations). Read whole on every call and fail closed. Keeper operations `ops.mark`, `ops.unmark` (refuse SYSTEM, session 0 and a caller that is not elevated in an interactive session; audited) and `ops.marks` (list, for the person). A saved link that was rewritten no longer matches its fingerprint: reads as unmarked. | R4a | Opus (secret and policy handling) |
| R4b-2 | The seatless composite operation `ops.read` and its class (1 run, 1 waiter, not the audit budget): resolve the marked source, check, open the hosted repository, run ONE typed read (analyze, requests, activity, breakdown, coverage, stats, slowest, rollup), close. Caps inside the Keeper: limit 5000, answer 2 MiB, 60 s. Payload and record never returned; field names only when asked. The MCP field allow-list is applied before streaming; the URL query string is dropped. Added to `systemOps` (R4a) as the only secret-related operation SYSTEM may call. A hook `CallerCheck` runs first (R4b-3 fills it). | R4b-1 | Opus |
| R4b-3 | The caller check for `ops.read`: process SID = pipe SID = `S-1-5-18`; process handle held through the check (no PID-reuse window); image path equals the install path recorded in HKLM; hash equals the install manifest; Authenticode signer pin; `WinVerifyTrust` only after the SID check. Read-only login check (`bbmongo/privileges.go`) on every read or with a short cache. | R4b-2 | Opus; **unverified until nachi runs the elevated SYSTEM spike** (`go test -count=1 -v -run SYSTEM ./tools/ops-spike/...`) |
| R4b-4 | The Keeper log: `ops.read` fails closed (no audit line, no read); a log-only `reason` field (check number, image path, hash, policy generation); refusals folded; one request id in both logs (the ops-audit log and the Keeper log). | R4b-2 | Sonnet |
| R4b-5 | The reader side: `unravis ops audit --live --source ID` (typed, windowed, capped like the other verbs, answer marked untrusted where it carries text) and its parity twins (MCP tool, Code mode), plus `unravis sources ai-readable mark | unmark | list` as the CLI twin of the mark (built as R4b-5B, see below; the first name in this plan, `sources mark-ai-readable`, was dropped; UI is a separate prototype-first item, OPS-UI). | R4b-2, R4b-4 | Sonnet + parity check |
| R4b-6 | Docs and Salt: `docs/ops` notes, the Salt module verb, `SALT-AGENT-REQUIREMENT.md` unchanged in meaning; a live check through Salt on BG-SRV-UK-01 (read-only; needs nachi). | R4b-5 | none |

## Rules for every packet
- The Keeper never takes query text and never returns a secret. A refusal answers a bare `refused`; the reason goes only to the Keeper log.
- Nothing is claimed verified on a real server until it has run there. Proven locally on 2026-12-07 (elevated spike): a scheduled SYSTEM process is seen as S-1-5-18 in session 0 and runs in the job object. Unverified today: the SYSTEM identity check from a Salt-launched process, a Keeper under its real virtual service account, a real MongoDB source through the Keeper, the Salt path.
- The marking UI ("AI-readable" on a source) needs the prototype pipeline first (owner UI rule); R4b has no UI.
- Footprint: the composite operation holds one run slot at most 60 s and one connection; numbers are measured in R4b-2 and stated in its PR.

## What shipped for R4b-5 (reader side, 2026-12-07)

`unravis ops live --source ID --op OP --from T --to T [--kind K] [--outcome O] [--controller C] [--action A] [--metric M] [--bucket-seconds N] [--limit N] [--dim D] [--top N] [--zone TZ] [--slow-ms N] --json` (the verb name and shape of the packet brief won over `ops audit --live`), its MCP tool `ops_live` (contract 8, 31 tools) and the Code mode function `unravis.ops_live`, with the capability row `ops.live`, the schema `ops.live.json` and the docs and goldens the parity gates demand. It validates every option before the guard, asks the Keeper's `ops.read` over the fixed pipe with a request id that is also in the ops audit line, maps the Keeper's `refused`, `busy` and `unavailable` to fixed sentences and exit codes (4, 7, 3), scrubs every string of the answer and marks it untrusted. The CLI twin of the mark was not part of this packet; it is R4b-5B below. There is no cursor option, so a second page of a long list cannot be asked for. Unverified: needs the elevated SYSTEM spike and a real source; tests use a fake Keeper (a real keeper server over an in-memory pipe) and a fake reader, so the real identity check, the real service account and a real MongoDB are untouched.


## What shipped for R4b-5B (the CLI twin of the mark, 2026-12-07)

`unravis sources ai-readable mark --source ID --database NAME --collection NAME --ops OP[,OP...]`, `unravis sources ai-readable unmark --source ID` and `unravis sources ai-readable list`. It is in the `sources` group, not under `ops` (the `ops` group is read only and a test keeps every `ops.*` capability row a read verb). The operations are `sources.aireadable.mark`, `.unmark` and `.list`; the capability rows are open to the person's own command line and closed to the window, an automation profile, the MCP and Code mode.

- **Who can mark.** The command dials the fixed Keeper pipe as the person and sends `ops.mark`, `ops.unmark`, `ops.marks` (and `mongo.list` for `list`). The Keeper refuses SYSTEM, session 0 and a caller that is not an elevated administrator in a signed-in session. So an administrator must run it in a terminal opened with Run as administrator; Salt, a service and a plain terminal are refused (exit 4, one fixed sentence). The command never reads, takes or prints a password or an address and prints no word the Keeper says.
- **Checks before any Keeper call.** The saved link id (the shape `ops live --source` takes), `--database` and `--collection` (the rules of a list file of `sources import-list`), and `--ops` (one or more of the eight typed reads, none twice). A bad value is exit 2 and is never echoed.
- **list.** Joins `mongo.list` and `ops.marks`: each saved MongoDB link by id and label (never its address, user or password), whether it is marked, its database, collection, reads and time, and `current` (no means the link was saved again, or removed, after it was marked: the reader is refused until it is marked again). This is also how a person finds the id to mark: no other command line door prints the id of a saved MongoDB link.
- **Audit.** The Keeper writes its own audit line for every `ops.mark` and `ops.unmark` (the link id and the caller's SID). These commands do not open the ops audit folder, which belongs to SYSTEM reads (an administrator who made it first would make every read fail, `OPS-READER-SPEC.md` section 13a).
- **No MCP tool, no Code mode function, on purpose.** Marking changes which saved logins an AI may use, so it must not be reachable by an AI tool. The reason is in the matrix rows (`internal/clicap/matrix.go`), in `docs/ui/entrypoints.json` (a command, no tool) and in the help of the command; a test fails if an MCP tool with `mark` or `ai_readable` in its name appears.
- **Unverified.** Tested against a fake Keeper (a real keeper server over an in-memory pipe whose fake handlers refuse a caller that is not elevated, as the real ones do). Not run against the real Keeper service, the real elevation check or a real saved link.

## R4b-6: rollback, the installer pin, limits and what is unverified (2026-12-07)

**The policy can be rolled back and unmarked.** `ai-readable unmark` removes a mark at any time. The marks live in a sealed file with a generation number; the sealing stops a copy from another PC and an unaudited edit, not a rollback: an administrator of this PC can put an older copy of the file back (an older generation, with older marks), and that is not detected. A saved link that is rewritten after it was marked reads as unmarked (the fingerprint no longer matches).

**The installer writes the reader pin (built 2026-12-07, OPS-R4B-I1; not verified on a real install). Without it every caller is refused.** The Keeper serves `ops.read` only to a SYSTEM process that is the reader program recorded by the installer under `HKLM\SOFTWARE\Unravis`, three values (`internal/datadir/readerpin.go`):

| Value | Type | Content |
|---|---|---|
| `OpsReaderPath` | REG_SZ | full path of the reader `.exe` |
| `OpsReaderSHA256` | REG_SZ | lower-case hex SHA-256 of that file |
| `OpsReaderSigners` | REG_MULTI_SZ | lower-case hex SHA-256 thumbprints of the leaf certificates it may be signed with |

Written by `internal/setup/readerpin.go` (step `reader-pin`) for per-machine installs at install, upgrade and repair, removed at uninstall; the file hash and signer thumbprint come from `internal/setup/image_windows.go`, the same steps the Keeper's `Inspect` takes. A per-user install writes nothing. A build with no valid Authenticode signature gets no record (older record removed, the result says the AI reader will be refused because the build is not signed); a failure to write is reported, never fails the install. The key keeps the shared-folder record's permissions (owner Administrators, users read only). Tests: `internal/setup/readerpin_test.go` (fake registry; install, update, rollback, uninstall, per-user, unsigned, bad key permissions, write and read-back failures) and `image_windows_test.go` (real hash and signer read on files on the PC). Still to prove on a real elevated install: the real HKLM permissions result, a signed build, an update on a real PC.

**Known limits of the caller check** (also `OPS-READER-SPEC.md` section 6a):
- The image is hashed and its signature checked from the FILE at the recorded path (opened for reading with writers locked out), not from the image mapped into the running process. A file replaced after the process started is not seen.
- Renaming or replacing the file while the process runs is a known limit.
- In-process injection into the signed reader (a debugger, a DLL loaded into it, a hooked process) is out of scope: the check proves which program was started, not that nobody changed it in memory.
- The Keeper refuses a caller whose process was created after the pipe connected (a reused process id) and refuses one that is no longer running when the check ends.
- `ops.read` answers only SYSTEM, only the eight typed reads, and every row keeps only an allow-list of fields: no id and no URL.

**UNVERIFIED (nothing below has run on a real machine):**
1. The SYSTEM identity check from a **Salt-launched** process and through the real Keeper. The elevated spike ran on 2026-12-07 (nachi, commit 93c9341b, both SYSTEM tests passed) with throw-away helper programs, so a SYSTEM caller as such is proven locally; a Salt-launched one is not.
2. Whether the Keeper's virtual service account can open a SYSTEM process and its token.
3. Whether the reader's program file can be opened for reading with writers locked out while the process is running.
4. The `WinVerifyTrust` success path on a really signed Unravis build (the Keeper tests use fakes; the installer's copy of the thumbprint code was run on a real signed Edge file and matched PowerShell, but the Keeper's own copy was not run and no signed Unravis build exists yet).
5. A real MongoDB source read through the Keeper (`ops.read` end to end).
6. The Salt path (`unravis.*` module calling `unravis ops live`).
7. `connectionStatus` (the read-only login check) on a server with authorization turned off.
8. The new `sources ai-readable` verbs against the real Keeper service and a real elevated terminal.
9. The installer pin on a real elevated install: the real HKLM permissions result on `HKLM\SOFTWARE\Unravis`, the value types as the Keeper reads them, a rewrite on a real update, and an unsigned-build install (no record, a clear message). Verified by reading only: `bin\unravis.exe` is built from `cmd/unravis` and `ops live` dials the Keeper in that process (`internal/clicore/cmdtree/ops_live.go`), so the recorded path is the image the Keeper sees; the Keeper compares paths case-insensitively for ASCII letters (`samePathOrdinal`); the desktop shell has no updater (no updater entry in `desktop/src-tauri/Cargo.toml` or `tauri.conf.json`) and `unravis-setup --upgrade` is the only thing that replaces the program.
