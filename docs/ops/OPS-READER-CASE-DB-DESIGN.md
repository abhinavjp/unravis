# Design: reading the case database without writing (for `ops case series`, `ops case events`, recorded `ops audit`)

Status: DRAFT for the owner's go, 2026-12-06. Nothing here is built. Context: `docs/ops/OPS-READER-R3-NOTES.md` (R3 built `ops case list` and `ops case show` from manifests only). The reader is read-only: a read must not create, change or lock anything in the case folder (the spike below shows that an ordinary read-only SQLite open does).

## 1. What the three verbs need

- `ops case series ID --from T --to T` and `ops case events ID --from T --to T`: rows of the `events` table (`evidence_id, import_id, source, kind, host, ts_ms, te_ms, duration_ms, value, unit, severity, line, tz_rule, attrs_json`) in a window, and counts/series over it. Same allow-list idea as the MCP case tools: no import content, no ledger text, no query text.
- recorded `ops audit --source ID --from T --to T`: the audit events that were imported into a case. It reads the same `events` table, filtered by `source`. (The spec also says "and the history store". `internal/history` holds saved connections with their passwords: it must not be read by this reader. I read "recorded audit" as the case events only. Please confirm.)

All three need the case DATABASE: an SQLite file under the Adiantum encrypting VFS, opened with a 32-byte key (`keys.DB`) that comes out of `case.key`. The key is readable by SYSTEM only for `dpapi` cases (machine-scope DPAPI); `masterkey` and `casekey` cases stay `locked`, as in R3.

## 2. What the case store does today, and why it cannot be reused

`Store.Open` -> `load`: takes the folder lock (a named mutex), may heal a half re-wrap (writes), opens `case.db` with `mode=rw` and `PRAGMA journal_mode=WAL` (creates `case.db-wal` and `case.db-shm`), may start background index builds (writes), and `New` itself rewrites the root ACL. None of that is acceptable for the reader.

## 3. Spike (2026-12-06, Windows, a real case built with the production code, a throw-away test, not committed)

A read-only connection with the case key, three ways to open it, with a writer connection open or closed. "Folder" is the list of names, sizes and times of the case folder before and after the read.

| Open | Writer open, rows only in the WAL | Writer closed (nothing pending) | Folder after the read |
|---|---|---|---|
| `mode=ro` | correct, sees WAL rows | correct | **new `case.db-shm` and `case.db-wal`; an existing `-wal` grew** (it wrote) |
| `mode=ro&immutable=1` | **misses WAL-only rows** (a table committed in the WAL was invisible) | correct | **no change at all** |
| `mode=ro&nolock=1` | cannot open | cannot open | no change |

So: a plain read-only open is not read-only on disk; `immutable=1` writes nothing but is only right when nothing is pending in the WAL and nobody is writing (SQLite documents `immutable` as "the file cannot change"; if a writer checkpoints during the read the answer can be wrong).

## 4. Options

1. **Quiescent read (recommended).** Open with `mode=ro&immutable=1` only when the case is at rest, and say "in use" otherwise:
   - no `case.db-wal` or `case.db-shm` in the folder, or both empty (a clean close of the last connection removes them; the app closes idle connections after a short idle time), and
   - the folder lock (the named mutex that imports hold for their whole run) is free (`Lock` with a short wait): a held lock means an import is running;
   - checked again after the read (the same files, sizes, times and the lock): if anything changed during the read, the answer is discarded and reported as busy.
   When not quiescent the answer is the existing "incomplete" shape: `meta.coverage: partial`, reason `case-in-use`, exit 7. It never reads a half state and never writes. The cost: while the app has a case open for work, the reader cannot read its rows. On a server where the app is only used now and then, that is the normal state; where it is not, the agent gets a clear "in use, try later".
2. **Read through the running app.** The app already serves these reads (`cases_show` etc.). But the app pipe accepts only the owner's logon SID, and SYSTEM through Salt is refused (`docs/ops/CLI-PARITY-PLAN.md`). Opening a second door for SYSTEM is a security change of its own, and it needs the app running. Not recommended.
3. **Copy then read.** Copy `case.db` and its WAL to a temp folder and open the copy. Rejected: it writes a copy of customer data to disk, and a copy taken while a writer works can be torn.
4. **Plain `mode=ro`.** Rejected by the spike: it writes `-shm` and `-wal`.

## 5. Recommended build (OPS-R3b, small packets)

- `sqlite.ReadOnly.OpenEvents(ctx, id, window, budget)`: new, in `internal/casestore/sqlite/readonly_db.go`. Steps: id must be in the list from `ReadOnly.List` (never a path); `dpapi` kind only (else `locked`); read `case.key` with the machine protector (`casestore.ReadKeyFileAny`, no heal, no lock file, no write); quiescence check; open `file:<path>?vfs=adiantum&mode=ro&immutable=1` with `PRAGMA hexkey` and `PRAGMA query_only=ON` (no `journal_mode`, no other pragma that writes); fixed, parameterised `SELECT`s only (no SQL text from the caller), ordered, with `LIMIT` from the row budget and a read budget; second quiescence check; close. The key bytes are zeroed after use.
- Tests that must fail without the change: the folder tree (names, sizes, mtimes, SHA-256, DACL) is identical after a read; a case with a non-empty `-wal` answers `case-in-use` and the open is never attempted; a held folder lock answers `case-in-use`; a case changed between the two checks is discarded; `masterkey` and `casekey` cases answer `locked` with no key use; rows come back newest-window correct against the writer's own count; a planted `password=` in an event attribute is scrubbed and marked untrusted; the SQL is a fixed list (a test fails if the package builds SQL from caller text).
- Verbs: `ops case series` (counts per bucket for a kind or source), `ops case events` (rows, allow-listed fields, text fields untrusted), `ops audit` (recorded: events of one `source` of the case). Same window rules as R1 (24 h, caps 5000 rows / 256 MiB read / 2 MiB out / 60 s), the same audit line and the same footprint report.

## 6. Open questions for the owner

1. Quiescent read accepted (option 1), knowing the reader answers "in use" while the app has the case open?
2. "Recorded audit" = the events of a case only (not the history store, which holds saved connections)?
3. The shared install's cases are `dpapi` only for SYSTEM; `masterkey`/`casekey` cases stay locked for good (the reader never gets a key). Confirm that is the intended limit.
4. Should the R4 Opus review also cover this read path (it opens an encrypted customer database as SYSTEM)? My suggestion: yes, a short one, before R3b merges.
