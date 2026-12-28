# BL-1007 "Let the AI agent read this": build plan

Approved for building 28 Dec 2026 (round `2026-12-28-unravis-bl1007-ai-switch-v2`): the screen, and one saved connection allowing several databases, **subject to a security review before merge**. Not approved: releasing. Fixed: on and off both ask the Windows administrator prompt, nothing pre-ticked, no administrator name, words kept.

## Reuse map

- Mark, unmark, list: `internal/keeper/opspolicy.go`, `opspolicy_ops.go` (sealed, fail-closed policy; administrator-only writes). Extended, not replaced.
- Read: `internal/keeper/opsread.go` `ops.read` (caller check, read-only login check, projection, audit). Extended by one database choice.
- CLI: `internal/clicore/cmdtree/sources_aireadable.go` (`sources ai-readable`), `ops_live.go`; MCP `ops_live`. BL-990 reader and Salt module stay the only AI door.
- Administrator prompt: `internal/blackbox/elevate_windows.go` `OSElevator.Run(..., elevated)`; the helper is this program's own `sources ai-readable` verb. No new helper binary.

## The key keeper change (PR 1)

- `ops.mark` takes `database` (one, as before) or `databases` (a list), never both. The new mark replaces the old one for that link, so the stored list is exactly the list sent.
- Stored: one database stays in `database` (same bytes as before); two or more go in `databases`, sorted. Policy version stays 1.
- `ops.read` gains `database`. It may be empty only when the mark has one database. Otherwise it must match a listed name exactly (same case).
- `ops.marks` answers `databases` for a several-database mark (`database` is then empty).
- Limits: 100 databases per mark; 64 marks still counts saved connections; one collection and one set of reads per mark; a policy over 256 KiB is refused as full and not written.
- Audit: each mark writes policy generation, database count, a digest of the whole list and the names to the key keeper log. The log cuts the line at 300 bytes. Each read's start line names its one database.

### Security properties

1. Default deny: unnamed (of several), unlisted, other case, pattern or removed database is refused with the same bare sentence, before anything is opened. No "all databases"; a new database is never added.
2. Only an elevated, interactive, non-SYSTEM caller changes a list (unchanged check).
3. The key keeper checks every name itself (no path, operator or space characters; no control or direction characters; no duplicates, any case; no `system.` or `$` collection).
4. Migration: a single-database mark reads as a list of one, is not rewritten in a new form and is not widened.
5. Rollback: an older keeper still reads a policy of single marks. With any several-database mark it reads the whole policy as unavailable: nothing served, and it cannot unmark either (recovery: delete the policy file and mark again). An older keeper refuses a `databases` request.
6. Fingerprint, read-only login check, caller pin and answer projection are unchanged.

### Threats

| Threat | Answer | Left open |
|---|---|---|
| Non-administrator widens a list | Refused by the key keeper | - |
| The prompt does not name the databases; a tampered unprivileged app passes a longer list to the elevated helper | List shown on screen; names in the log | Review: should the helper show the list before writing? |
| Agent guesses other databases | Exact list only; bare refusal | - |
| Database dropped and another made with the same name | None: a mark binds names and the saved link | Review: accept |
| Administrator marks `admin`, `local` or `config` | Refused by the key keeper, any letter case, when marking and when reading | - |
| Damaged or hand-made policy | Whole policy unavailable | - |
| Old copy of the policy restored by an administrator | Not detected (spec 6a) | Unchanged |
| Saved login can read unlisted databases | The list is enforced by the keeper, not by MongoDB | Advise a login limited to the listed databases |

## CLI and the other doors (PR 2)

- `sources ai-readable mark --database A --database B` (repeatable; no comma splitting is assumed for names). `list` shows every database (until PR 2 the column is blank for a several-database mark).
- `ops live --database NAME`; MCP `ops_live` and Code mode get the same optional input. Until then a several-database mark cannot be read by the reader (fails closed).
- Mark and unmark stay closed to MCP and Code mode.
- Open: how the agent learns the allowed names. Today only the administrator tells it; a listing for SYSTEM would be a new disclosure and needs the review.

## Routes (PR 3 and 4)

Proposed, each with its line in `internal/server/testdata/parity-routes.txt`:

- `GET /api/ai-readable`: saved connections, marks, key keeper state.
- `GET /api/ai-readable/{id}/databases?collection=`: databases and whether each has the collection (names only, saved sign-in stays in the keeper; to be checked that an existing keeper read can do this).
- `PUT /api/ai-readable/{id}` and `DELETE /api/ai-readable/{id}`: start the elevated helper; a cancelled prompt changes nothing; then re-read and report what is stored.

The prototype shows a change number per allowance. The key keeper keeps one policy generation only, so PR 3 must either show that or add a per-mark field (which would end property 5's rollback for single marks).

## Order of pull requests

1. Key keeper several databases, tests, this plan and the prototype. Security review before merge.
2. CLI, `ops live`, MCP, Code mode, help texts and spec `docs/ops/OPS-READER-SPEC.md`.
3. Read routes.
4. Administrator helper and switch routes. Security review. Before writing, the helper shows the saved link and the full database list, and sends the expected link fingerprint and policy generation, so that a delete or re-import during the prompt is refused.
5. Screen, journey spec, fidelity fixtures (BUILD-FIDELITY GATE).
6. Live proof on a real PC: the Windows prompt, a real MongoDB read per database.
