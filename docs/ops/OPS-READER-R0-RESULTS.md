# OPS-R0 spike results: `unravis ops` reader (U1 to U4)

Date: 2026-12-06. Spec: `docs/ops/OPS-READER-SPEC.md` (PR 712). Code: `tools/ops-spike/` (tests only, no product change). Run on nachi's PC (Windows 11, not elevated). No server, no installed Unravis, no owner data was touched; every test uses `t.TempDir`.

Re-run: `go test -count=1 -v ./tools/ops-spike/...` (skips name their reason).

**The SYSTEM step was run later:** the first run (this file's tables) was not elevated, so `schtasks /Create /RU SYSTEM` was refused and the two SYSTEM tests skipped. nachi ran them elevated on 2026-12-07: both passed (see "Elevated run, 2026-12-07" at the end).

## Exit codes (decision for R1, not an unknown)

The spec says "existing exit codes" and also "3 = not found, 7 = busy". In `internal/clicore/codes.go`, `NOT_FOUND` is exit 5 and `OWNER_BUSY` is exit 3 (retryable). Changing that table would change every command and golden. R1 keeps the table and maps the spec's intents onto it: denied = `PERMISSION_DENIED` (4); locked case = `CASE_LOCKED` (4); not found = `NOT_FOUND` (5); a cap cut the answer = `INCOMPLETE` (7); busy = `INCOMPLETE` with reason `busy` (7, as the spec says "exit 7 busy"), not `OWNER_BUSY`. The PR says so.

## U2: can cases be read from files without the backend?

Test: `casespike` (a case store built with the production code in a temp folder, one case sealed per kind, then read by a fresh handle with no keyring, no profile, no backend).

- Cases live under `<data>\cases\<id>\` with `case.key`, `manifest.dat`, `.index` and the journal files. The offline reader (`clioffline`) refuses any folder that holds these (`LIVE_CASE_REFUSED`), so `ops case` is a new code path, not `blackbox inspect`.
- Three case kinds exist: `dpapi`, `masterkey`, `casekey`.
  - `dpapi` uses `sealedfile.LocalMachine()`: DPAPI with `CRYPTPROTECT_LOCAL_MACHINE`. **Any account on the PC, SYSTEM included, can unseal it.** Positive control passed: a fresh machine-scope reader recovered 1 import and 1 event from the files.
  - `masterkey` needs the owner's master key (passphrase derived); `casekey` needs the case key. A reader without them gets the case id only.
- With no key the reader finds: the case id (from the folder), and that the case is sealed. It does not get state, times, import data or counts. Observed label of a keyless row: `(locked)` or `(unreadable case)`.
- Verdict: **works with change.** Cases of kind `dpapi` can be read from files by SYSTEM; the others answer `locked` and nothing else. The reader must never ask for a key. Expect the owner's real cases to be mostly `masterkey`/`casekey`, so `ops case` will often be "what exists and is it locked"; the agent should rely on recorded Blackbox data. Counting how many of the owner's real cases are each kind needs a read of the real case folder: not done (owner data).

## U3: job object, priorities, concurrency, share flags

Test: `jobspike` with a helper exe built in the test. All below observed.

| Check | Result |
|---|---|
| Job memory limit (256 MiB, a **commit** limit) | A child touching 400 MiB failed ("out of memory"; exit 2, or 0xc00000fd when the Go crash handler hit the limit too). A Go stream with `debug.SetMemoryLimit` set below the limit stayed under it. R1 must set both: the job limit as the hard wall, the GC limit lower. |
| Kill on close, job created by the reader for itself | **Does not kill the reader when the parent dies** (still running after the parent was killed). |
| Parent watch (reader opens the parent PID with SYNCHRONIZE, waits, exits) | Reader exited within 34 ms of the parent's death. **R1 uses this.** |
| Job created by the parent (Salt side) | Works (65 ms) but the reader cannot rely on its launcher doing it. |
| `PROCESS_MODE_BACKGROUND_BEGIN` via `SetPriorityClass` on the current process, then `BELOW_NORMAL_PRIORITY_CLASS` set again | Stuck. I/O priority read back 0 (very low; it was 2, normal, before). While in background mode `GetPriorityClass` reports 0x20 (normal); after the explicit below-normal call it reads 0x4000 (below normal) and the I/O priority stays low. Background mode is a process setting, not a job one: R1 calls both on itself. |
| No console, stdin redirected, `DETACHED_PROCESS` | Works, same values. |
| Started from a Scheduled Task for the current user | Works, same values (session 1). |
| Started as SYSTEM, session 0 | Works (elevated run 2026-12-07, `TestWindowsReader/scheduled-SYSTEM`): `session=0 consoleProcesses=0 elevated=true job=assigned stdin=redirected backgroundCPU=0x20 cpu=0x4000 ioBefore=1 io=0`, `consoleStatus=The handle is invalid`. A scheduled SYSTEM child has no console, takes the job object and the background priority. The `ioBefore=1 io=0` pair is printed by the test as is; whether it shows low I/O priority is judged in `job_windows_test.go`, not claimed here. |
| Limit of 2 readers: one `Global\` **semaphore**, count 2 | Third taker waited 10.0 s, then `busy`. **A killed holder never releases its slot**: after the kill the semaphore stayed at one free slot permanently. Unusable alone. |
| Limit of 2 readers: two `Global\` **mutexes** (`...-slot-0`, `...-slot-1`), try each | Third taker `busy` after the wait. A killed holder's mutex is returned as abandoned (`WAIT_ABANDONED`, 0x80) and the next reader takes it. **R1 uses two named mutexes.** Mutex modify-state is bit 0x1 (a semaphore's is 0x2): the SDDL and access mask must use the right one (SYSTEM and Administrators full, Authenticated Users synchronize plus modify, so session 0 and a user share the objects). |
| Share flags | `os.Open` holds the file so that the recorder's delete fails ("used by another process"). Opening through `CreateFile` with `FILE_SHARE_READ|WRITE|DELETE` and `os.NewFile`: the other side can append, rename and delete while the reader still reads the original 8 bytes. **R1 must route the Blackbox file open through this.** |

Verdict: **works with changes** (parent watch, GC limit under the job limit, two mutexes, `CreateFile` share flags). The session-0/SYSTEM leg of U3 now ran and passed locally (see the elevated run at the end); what it does not cover is a Salt-launched reader.

## U4: offline signed-binary check

Test: `trustspike`: `WinVerifyTrust` with revocation off and cache-only URL retrieval.

| Case | Result code | Time |
|---|---|---|
| Embedded signature (PuTTY, `C:\Program Files\PuTTY\putty.exe`) | `0x00000000` valid; subject and SHA-256 of the leaf certificate read | 69 ms |
| Unsigned exe | `0x800B0100` (no signature) | 20 ms |
| Signed exe with one bit flipped | `0x80096010` (digest mismatch) | 28 ms |
| Pinned leaf thumbprint: right pin accepted, wrong pin rejected | as expected | |
| Install-manifest hash (SHA-256 of the file against a JSON manifest) | match true; flipped copy false | 23 ms and 1 ms |

The check needs no network (cache-only flags; nothing disabled on this PC). It finishes in well under a second. Not tested: the real Unravis release signature (the local `dist\unravis.exe` build is unsigned) and a machine with no root-store cache; R4 must pin the SignPath leaf or its subject and keep the manifest-hash check as the second factor. See `docs/` for the SignPath plan.

Verdict: **works.**

## U1: can the Keeper identify a SYSTEM caller?

- Code: the Keeper reads the caller on every request after the first frame (`serveConn`: `c.Identify()`, refused with `CodeRefused` if the SID is empty) and uses the SID for rate limits and the audit line. The Keeper's pipe already allows `SY` and `BA` (`internal/keeper/pipe_windows.go`: `D:P(D;;GA;;;NU)(A;;GA;;;SY)(A;;GA;;;BA)...`). So **no pipe ACL change** is needed for a SYSTEM caller to connect.
- Test: a throw-away pipe server (random name, current-user ACL, none of the real Keeper) reads the client token SID and the client image path through the same `pipesec` peer code: SID matched, PID, session and image path correct for the current user.
- SYSTEM caller: **proven locally on 2026-12-07** (`TestKeeperCaller/SYSTEM`, elevated run): the same `pipesec` peer code reported `SID match=true`, PID 2880, `session=0`, `elevated=true` and the client image path. Still unproven: that a **Salt-launched** SYSTEM process is reported the same way, and the real Keeper service account.
- Whether the Keeper can serve a read without re-sealing anything: it hosts `AuditRouter`/`AddHeldSource` reads today, so a "run this read on a marked source" operation is a new op in the same table, not a new listener. It does not exist yet (R4).

Verdict: **proven locally, including the SYSTEM leg (2026-12-07); the Salt-launched case and the real Keeper service are still open.**

## Found in R1: a crashed helper under background I/O can hold its slot for a while

A helper that runs in background mode (`PROCESS_MODE_BACKGROUND_BEGIN`) and then dies on the commit limit can take 4 to 15 seconds or more to be torn down. Its reader slot (a named mutex) is released only then. In the guard test the helper is waited on for at most 20 s and then killed, and the test only asserts that the allocation never succeeded. Effect for the reader: after an out-of-memory kill, the next call may answer `busy` (INCOMPLETE, exit 7) for a few seconds. That is the safe answer and needs no code change.

## What this means for R1 to R4

- R1: parent watch; process-background mode; job object with a commit limit and `debug.SetMemoryLimit` below it; two `Global\` mutexes; `CreateFile` share-flag opener; exit-code mapping above.
- R2: Blackbox folder through the share-flag opener; keep the `holdsCaseData` refusal in mind (R2 chooses the folder itself, never from an argument).
- R3: `ops case` answers `locked` for `masterkey` and `casekey` cases; `dpapi` cases are readable by SYSTEM.
- R4: signed-image check works offline; the SYSTEM caller leg is now confirmed locally (2026-12-07).

## Elevated run, 2026-12-07 (done by nachi)

Command: `powershell -ExecutionPolicy Bypass -File D:\Scratch\Run-SystemSpike.ps1`, elevated. Commit 93c9341b, go1.27.4 windows/amd64, `go test` exit code 0, output in `D:\Scratch\ops-system-run-output.txt`.

| Test | Result | What it proves |
|---|---|---|
| `jobspike` `TestWindowsReader/scheduled-SYSTEM` | PASS (0.53 s) | A detached child started by a scheduled task as SYSTEM runs in session 0, has no console, is assigned to the job object, stdin is redirected, background CPU priority applies. Closes the SYSTEM leg of U3. |
| `sidspike` `TestKeeperCaller/SYSTEM` | PASS (0.40 s) | A SYSTEM client of a throw-away pipe server is identified through the `pipesec` peer code as SID S-1-5-18, session 0, elevated, with its image path. Closes the SYSTEM leg of U1. |
| `casespike` `TestOfflineCaseMetadata`, `trustspike` `TestOfflineAuthenticode` | PASS | Re-run, same as the first run (not SYSTEM tests). |

**What this does not prove:** a process launched by the Salt minion (its own identity, job and session setup), the real `UnravisKeeper` service under its virtual service account opening a SYSTEM process and token, the `ops.read` caller check with the installer pin (not written yet), WinVerifyTrust on a signed release file, a real MongoDB source, or any footprint on a server. The tests use the spike's own helper programs, not the Keeper or the reader.
