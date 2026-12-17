# Blackbox collection matrix (generated)

`collection-matrix.json` is a generated fact table: for every collection the code registries know about (a
recorder group, a standalone catalogue entry, a SQL service kind, or a SQL selector), which investigation doors
can actually read it today. It is produced by `internal/blackbox/matrix` from the registries themselves, never
typed by hand.

## Regenerating it

```
go test ./internal/blackbox/matrix -run TestMatrixFile -update
```

Run this after any change to a recorder group, the catalogue, the SQL kinds, a door's group list, or the Salt
module's group tuple. `go test ./internal/blackbox/matrix/...` fails on a stale file without `-update`, naming the
same command.

## The doors

- **chart** — the dashboard's chart series route (`internal/server/blackbox_series.go`).
- **mcp** — the MCP series tools (`internal/mcp/blackbox.go`).
- **codemode** — Code Mode's generated script bindings, which reuse the MCP tool schema directly, so this door is
  always "via mcp" rather than its own list.
- **cli** / **opsReader** — the one-shot ops reader (`unravis ops blackbox --group`), one list for both names.
- **coverage** — the coverage type map (`internal/blackbox/coverage`), which answers by whole group, not by one
  SQL kind or selector inside a group (hence `not_applicable` outside `kind: "group"` rows).
- **salt** — the Salt module's own group tuple (`tools/salt/_modules/unravis.py`), read as-is.

## What `yes` means, and does not mean

`yes` means the door's own list names this collection, in the exact form each row's `id` uses — nothing more.
It is not a claim that the door actually serves correct values, that anyone has read them, or that the name means
the same thing on every door. A `no` next to a collection that plainly reaches users through another name (a raw
SQL kind inside the `sqlDmv` wrapper, say) is still a literal, honest fact: that door's list does not name this
collection by this id. Deciding which `no`s are real gaps and which are expected is the job of the hand-written
expectations layer a later work order adds, not this file.

`withheld` overrides every door for a SQL kind the reader refuses to ever serve (see `bbsql.NotServedKinds`).
`gaps` lists only the doors with a `no` for a collection that is actually recorded (a group or a served SQL kind);
a catalogue-only entry or a SQL selector is never itself "recorded", so it carries no gaps of its own.

## Planned rows (kind `planned`)

Every PENDING row of `COLLECTIONS-STATUS.md` that no registry builds is a row of kind `planned` (`planned:<status row number>`, `implemented: false`, every door `not_applicable` with the reason "not built", no gaps). The list is `plannedCollections` in `internal/blackbox/matrix/planned.go`, the one hand-kept input of the matrix; `TestPlannedRowsMatchTheStatusTable` fails when a planned row is no longer PENDING or a PENDING row is missing. When a collection is built, its planned row leaves the list and the registry row takes over.
