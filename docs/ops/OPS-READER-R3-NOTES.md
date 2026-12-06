# OPS-R3 notes: what `ops case` reads, and what it cannot yet

Date: 2026-12-06. Spec: `docs/ops/OPS-READER-SPEC.md`. R0 result U2: `docs/ops/OPS-READER-R0-RESULTS.md`.

## Built

`unravis ops case list` and `unravis ops case show ID`. They read, per case folder, only the sealed `case.key` header, the sealed `manifest.dat` and the `.index` record, through `sqlite.NewReadOnly` (`internal/casestore/sqlite/readonly.go`). It reuses `Store.List` and `Store.Entry` (which only read) and leaves out `sqlite.New`, which makes the root and rewrites its ACL, and `Store.Open`, which opens the database. A test (`TestReadOnlyWritesNothing`) snapshots a real tree (path, size, time in ns, SHA-256, DACL) before and after and also runs the two commands. Kinds: `dpapi` is unsealed with the machine-scope key (any account on the PC can); `masterkey` and `casekey` always answer `locked`, with the id and kind and nothing more.

## Built in OPS-R3b (database verbs)

`ops case series`, `ops case events` and recorded `ops audit` read the events table through `sqlite.ReadOnly.ReadEvents` (`internal/casestore/sqlite/readonly_db.go`). The owner decisions of 2026-12-06 on the design questions: (1) accept that a case the app has open is not read ("case-in-use", partial, exit 7); (2) recorded audit means case events only, never the history store; (3) `masterkey` and `casekey` cases stay locked for good; (4) the R4 Opus review also covers this read path (done: `docs/ops/OPS-R4-REVIEW-RESULT.md`). What it does and why it writes nothing: `docs/ops/OPS-READER-CASE-DB-DESIGN.md` (status and refinements at the top).

## Where the cases are (owner decision 2026-12-06)

The reader reads only the SHARED install: the cases folder the installer set up, found from the installer's record (`HKLM\SOFTWARE\Unravis`: `SharedRoot`, `SharedRootID`, `SharedCasesID`) with the same trust check the app and the key keeper use (`datadir.Resolve` with an empty environment, `TrustInstalled`). The caller gives no path, user or environment variable. No shared folder at all: NOT_FOUND ("No shared Unravis install was found on this PC ..."). A shared folder that is present but has no installer record, or is not trusted: PERMISSION_DENIED (the datadir check treats both the same). There is no fallback to a person's own cases folder.

### What I found

- On this PC (the owner's development PC, checked as the normal user, not elevated) there is **no installer record**: `HKLM\SOFTWARE\Unravis` does not exist, and `C:\ProgramData\Unravis` holds only the `ops-audit` folder that the reader itself made. So `ops case list` here answers PERMISSION_DENIED (exit 4: the folder exists but has no installer record) by design, and the 10 real cases of this PC (all `dpapi`, in the per-user folder of a development layout) are NOT read by the reader any more. They were read by an earlier build of R3 that used the per-user folder: that live check is evidence that the file reading itself works (10 listed = 10 folders, the whole tree and its ACL identical afterwards), not of the final rule.
- **SYSTEM:** I could not run as SYSTEM (this shell is not elevated). What SYSTEM does is decided by code, not by the account: the lookup never reads a user profile or the caller's environment, so SYSTEM and an ordinary account get the same answer on the same PC: the installer record and the trust check decide. On a PC with a shared install (record present, folder owned by an administrator, access list trusted) the cases there are `dpapi` (readable by SYSTEM: machine-scope key) or master-key/case-key (answered `locked`). A real shared install, read as SYSTEM, is NOT verified on live data: no PC I can reach has one. It needs one elevated run on a PC with the shared install.
- The reader makes `C:\ProgramData\Unravis\ops-audit`. On a PC where the installer has not made the shared folder yet, that folder then exists without a record. It does not turn the shared layout on (existence alone never does; the record decides), but the installer should create `C:\ProgramData\Unravis` first (spec section 13a).
