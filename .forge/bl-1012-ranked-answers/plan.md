# BL-1012 Ranked answers: plan

**Mode: compact.** Deciding factor: backend-only, no recorder change, no screen, one new package plus four thin door edits. The cross-item edges are the only hard part, and they are listed below and in `.forge/bl-1009-fast-paths/plan.md` (the whole sub-wave table is there).

Owner decisions D-1 to D-4 are answered as recommended in this plan (order by time first; normal level from the quiet start; all groups on series and the asked groups on ops; opt-in `rank`). If an answer differs: D-1 B changes `TestBL1012Order` and two goldens in P-01; D-2 B/C is a new input and a spec change; D-3 changes P-02 and P-03 only; D-4 B removes the `rank` input from P-04, P-05, P-07 and P-03.

## Packets

| Packet | Name | Wave | Risk | Depends on |
|---|---|---|---|---|
| P-01 | ranker-core (`internal/bbrank`, 17 goldens) | W0-a | low | none |
| P-02 | series-route-ranking | W0-f | medium | P-01, BL-1009 P-03, P-11 |
| P-03 | ops-reader-ranking | W0-f | medium | P-01, BL-1009 P-03, P-09 |
| P-04 | mcp-doors | W0-g | medium | P-02, P-03, BL-1009 P-10, P-12 |
| P-05 | cli-series-rank | W0-g | low | P-02, BL-1009 P-12 |
| P-07 | salt-rank | W0-g | low | P-03, BL-1009 P-10 |
| P-06 | doors-equal-test | W0-h | low | P-04, P-05, P-07 |
| (BL-1009 P-17) | contract and generated files, both items | W0-i | low | P-04, P-05, P-06, P-07 and the BL-1009 doors |
| P-08 | live-tuning (this PC, UK-01 read-only) | W2 | medium | P-01 to P-07 installed; owner message for any remote write |

Why P-02 and P-03 wait until W0-f: the series hook sits in `internal/server/blackbox_series.go` and the ops flag in `internal/clicore/cmdtree/ops_blackbox.go`; BL-1009 P-11 and P-09 edit those files in W0-e. P-04, P-05 and P-07 wait until W0-g because BL-1009 P-12 and P-10 edit `internal/mcp/blackbox.go`, `internal/mcp/ops.go`, `blackbox_reads.go` and `unravis.py` in W0-f; BL-1009 P-14 edits the same MCP and CLI files again in W0-h, after them.

P-01 is the only packet that can start now: it needs nothing from BL-1009 (it defines its own input type; REQ-001).

## Shared-path check inside each sub-wave (this item's packets only)

- W0-a: `internal/bbrank/*`. Nothing else in W0-a touches it.
- W0-f: P-02 (`internal/server/blackbox_series*.go`), P-03 (`internal/clioffline/blackbox_rank*.go`, `blackbox_window.go`, `cmdtree/ops_blackbox.go`). Disjoint from each other and from BL-1009 P-10 and P-12 in the same sub-wave (`mcp/ops.go`, `mcp/blackbox.go`, `blackbox_reads.go`, `unravis.py`, `cmdtree/blackbox_reads.go`).
- W0-g: P-04 (`mcp/blackbox.go`, `mcp/ops.go`, `mcp/blackbox_record.go`), P-05 (`cmdtree/blackbox_reads.go`, two new files), P-07 (`unravis.py`, its test). BL-1009 P-13 in the same sub-wave edits `internal/server/*` only.
- W0-h: P-06 (`internal/capabilities/rank_parity_test.go` and a fixture). BL-1009 P-14 and P-16 edit MCP and CLI files; no overlap.
- Generated files: only BL-1009 P-17.

## Merge shape

P-04, P-05, P-07 change tool text and flags, so the generated-file drift tests stay red until P-17 (same as BL-1009 P-10 and P-12). The packets of W0-f to W0-i merge as one stacked group into an integration branch; the group goes to develop only when P-17 is green. The cut line of BL-1009 applies: if the handle and batch packets slip to rc.85, BL-1012 still ships in rc.84 with P-17 listing only `rank` and `ranked` and the `resolution` names.

## Verified and not verified

Verified by reading: where the onset run rule lives (`internal/investigate/hostlane.go:32-33,254-290`, `facts.go:665`), the line id format (`internal/mcp/blackbox.go:642`), how the series route reads and buckets, how `ops_blackbox` runs the child, the Salt module argument style, the contract bump rule (`docs/mcp/CHANGELOG.md:5`).

Not verified (UNVERIFIED, each has its grep in the packet): that `blackbox_get_record` accepts the line kind for a ranked item (P-04); the existing test name prefixes in `internal/server` and `internal/mcp` (P-02, P-04); the CLI binary path for the help check (P-05); that the repo remote tool does not need a `rank` argument (P-07); the accuracy of the thresholds on live data (P-08).

## Footprint

The ranker allocates under 8 MiB for 400 figures by 1,440 minutes (a test assertion, P-01) and runs inside a read that already exists. No collector, no recorder change, nothing written, no time limit added.

## Risks

1. Thresholds are guesses until P-08 runs on live data; the first live answers may list too many or too few figures.
2. "Changed first" can be read as "caused". Mitigation: the closing sentence of REQ-013, no cause words (tested), tool text saying order and size only.
3. If BL-1009 is slower than planned, P-02 and P-03 wait with it; P-01 can still ship alone as an unused package, which is not worth a release on its own.
4. Ranking uses the minute fold of BL-1009 P-03; if that fold changes its bin type, P-02 and P-03 convert in one place each.
