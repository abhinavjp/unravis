# OPS-R3 notes: what `ops case` reads, and what it cannot yet

Date: 2026-12-06. Spec: `docs/ops/OPS-READER-SPEC.md`. R0 result U2: `docs/ops/OPS-READER-R0-RESULTS.md`.

## Built

`unravis ops case list` and `unravis ops case show ID`. They read, per case folder, only the sealed `case.key` header, the sealed `manifest.dat` and the `.index` record, through `sqlite.NewReadOnly` (`internal/casestore/sqlite/readonly.go`). It reuses `Store.List` and `Store.Entry` (which only read) and leaves out `sqlite.New`, which makes the root and rewrites its ACL, and `Store.Open`, which opens the database. A test (`TestReadOnlyWritesNothing`) snapshots a real tree (path, size, time in ns, SHA-256, DACL) before and after and also runs the two commands. Kinds: `dpapi` is unsealed with the machine-scope key (any account on the PC can); `masterkey` and `casekey` always answer `locked`, with the id and kind and nothing more.

## Not built, and why

`ops case series`, `ops case events` and recorded `ops audit` need the case database (SQLite on an encrypted file system layer). The case store opens it with `mode=rw`, and `Store.Open` also takes the folder lock, may heal a half re-wrap and may start index builds in the background. That is not "reads only". Options for a later slice (needs the owner's go, and a design of its own):

1. a read-only open of the database (`mode=ro`, possibly `immutable=1` when no writer is active) behind a new `sqlite.OpenReadOnly`, with a test that the folder is byte-identical afterwards, including with a live writer in another process (WAL files);
2. or ask the running app (it already serves these reads) when it is up, and answer `locked`/not available when it is not.

## Where the cases are (limit, not a bug)

The root is `%LOCALAPPDATA%\APIAuditExplorer\cases` of the account that runs the reader. For a reader run as SYSTEM that is the system profile, where there are normally no cases: the answer is NOT_FOUND ("No cases were found for the account this reader runs as."). Which user's cases a server reader should read is an owner decision; the reader never takes a path or a user from its caller.
