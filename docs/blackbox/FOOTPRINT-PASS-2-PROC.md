# Footprint pass 2, packet C2: `procIO` and `proc10` read the metric counters of the target processes only

Superseded 17 Dec 2026 (BL-1184): `procscope.go` and the PDH reads of `proc10` and `procIO` are gone. Both now read the watched processes from the system process read (`internal/blackbox/procread.go`). The text below is the history of the earlier pass.

Why: `FOOTPRINT-PASS-2.md` measured `procIO` and `proc10` as 70 % of the recorder's steady CPU. Each formatted five or six counters for every one of about 700 `\Process` instances every round, to follow a handful of target processes.

## What changed

- Same PDH source, same counters, same values, same output fields and units. Nothing is read less often, no interval changed, no core group touched, no new reason word.
- `NewPDHSourceScoped` (`pdh_windows.go`) expands every `\Process(*)` pattern once, as before, but adds handles only for the **identity** counters (`ID Process`, `Elapsed Time`) of every instance. The metric counters (proc10: `% Processor Time`, `Working Set`, `Private Bytes`; procIO: `IO Read Bytes/sec`, `IO Write Bytes/sec`, `Page File Bytes`, `Virtual Bytes`) get a handle only for the instances in the source's scope. The last expansion is kept (English path to localized path), so changing the scope adds handles without expanding the wildcards again.
- The groups (`procscope.go`, used by `proc10.go` and `procio.go`) join each round exactly as before: identity (PID, creation) from the identity readings of that same collect, never PID alone. The instances that joined a target become the scope (`SetMetricInstances`). While that set is unchanged nothing is touched, so a stable target keeps its PDH handles and its engine baselines.
- The engine specs are still generated for every instance (metric paths are built from the `ID Process` paths), so the spec set is the one the all-instance read produces and `reconcileEngine` behaves as before: on `ProcessSetChanged()` it rebuilds exactly as it did (volatile paths drop their baselines, as they always did), between those events nothing is re-primed.

## Instance whose `#N` index changes

When the process set changes, `ProcessSetChanged()` is true: the wildcards are expanded again (the existing `RefreshInstances`, which now also refreshes the kept expansion and keeps the identity handles for every instance and the metric handles for the instances still in scope). The join of that round uses the new identity readings, so a target that moved from `svc#2` to `svc#1` joins `svc#1`. The scope then moves to the new name: the old name's metric handles are removed, the new name's added and primed. The target has no metric figures in that round and the next one has them (see "Lag"). A scope name that points at another process after a change is harmless: figures are only taken for the instance the join selected in the same collect.

## Lag, stated plainly

A metric handle added in round k is valid from round k+1 (PDH needs two samples for a rate and one primed collect for a gauge). So the first time a target joins (or after its `#N` name moves) its figures come **one round later than the all-instance read gave them** (gauges in round 3 instead of 2, CPU/IO rates in round 4 instead of 3, counting from the first round of the group). Every value that is emitted is the value the all-instance read gives for the same raw readings. At 15 s that is one round once, not a lasting loss. Pinned by `TestProcScopeFiguresLagExactlyOneRoundAtFirstSight`: no figure is ever more than one round late, and at least one is exactly one round late; if that changes, this line is out of date.

## Failure falls back to the old read

If changing the scope fails (a handle cannot be added, the cap is hit, an instance is missing from the kept expansion), the group switches the source to the all-instance read (`SetScoped(false)`, then `RefreshInstances`): the next round has every instance's figures, as before this change. This round keeps what it already read; when it has no figures `proc10` says `no-valid-figures`, the existing reason word (`procIO` has no reason words and returns nothing, as before). If the fallback refresh itself fails the error is returned and recorded as any PDH error was. The target-only read is tried again when the process set next changes. No new words, no free text.

## Proof of equal values

- `TestProcScopeRowsEqualAllInstanceRead` (both groups, `procscope_test.go`): a scripted fake source with four processes, a target set of two, a non-target process that exits in round 7 so two targets change their `#N` name while `ProcessSetChanged()` is true. The all-instance fake returns every metric of every process; the scoped fake returns identity for all and metrics only for the scope, and a handle added in round k is valid from k+1. The same raw figures feed both. It asserts: every field the target-only read emits equals the all-instance field of the same round and the row never has a field the old read does not; from three rounds after a first sight or a rename (the primed handle plus the two baselines) the emitted rows are identical in full; the metric counters of a process that is no target are never formatted (the fake returns none).
- `TestProcScopeFallbackToAllInstances`: the scope change always fails; after the fallback the rows equal the all-instance rows.
- `TestProcScopeLiveParity` (`procscope_live_windows_test.go`, Windows, `UNRAVIS_PROC_PARITY=1`): two ordinary PDH sources and two scoped sources side by side on real PDH for this test process and a running `svchost.exe`, seven rounds 1 s apart, rows logged side by side. Two separate PDH queries are read microseconds apart, so rates differ by a few percent; gauges match, and the target-only read shows the one-round lag. Output of the run is in the packet report.

## Before and after (this PC, measured)

Measurement: `TestGroupCPUProfile` from `FOOTPRINT-PASS-2.md` (copied in only for the run, not part of this change), same method, 40 calls per group, CPU by cycles (the figure the first document uses). Two changes to the copy, so that the groups do the work for a matched target at all: it passes real time to `Collect` (the earlier test passed 15 s of simulated time per call, so the Elapsed Time join never matched and the groups returned `no-matching-process`; that is the "why the targets did not confirm" question of the first document) and it picks a `svchost.exe` whose start time is readable without elevation. Targets: this test process and one `svchost.exe`. Machine: 32 logical cores, 717 to 739 processes, other work running; the PC is not quiet, so two runs per side are shown.

| Group | CPU ms/call before (run 1, run 2) | CPU ms/call after (run 1, run 2) | Allocs/call before | Allocs/call after | Bytes/call before | Bytes/call after |
|---|---|---|---|---|---|---|
| `proc10` | 23.3, 24.4 | 15.7, 19.8 | 7,194 to 7,259 | 2,991 to 3,046 | 529,571 to 547,453 | 297,792 to 299,148 |
| `procIO` | 24.0, 25.7 | 15.2, 15.5 | 8,556 to 8,679 | 2,953 to 3,066 | 611,925 to 615,114 | 297,254 to 300,552 |

Before is about 23 to 26 ms, after about 15 to 20 ms: roughly 8 to 10 ms saved per group per round on this PC (the noisiest figure is the second `proc10` after run, 19.8). The 40 calls all returned figures on both sides (`40/0`).

What remains is the part this change does not touch: the `\Process` object read by `PdhCollectQueryData` and the two identity counters for every instance (a machine-wide read is needed for the identity join). The first document estimated about 14 ms saved each; this change reached 8 to 10 ms on this PC. Why was not isolated (the object read and the two machine-wide identity counters are the likely floor). Moving to the process table (ideas 1 and 2 of that document) is the remaining step and is not part of this change.

## Not known

- The server's process count is unknown. The saving scales with it: about 3 ms per formatted counter per 724 instances, so a server with more processes saves more and one with fewer saves less. The 24-core server's figures were not measured.
- The merged `proc10` + `procIO` query was not built (the cap of 8,192 counters per source is untouched; the scoped sources need fewer handles, about 2 per instance plus the metrics of the targets).
- The allocation budgets in `budget_pergroup_test.go` (`pgBudgets`) were not tightened: that test reads these groups through a fake counter source, which does not run the scoped PDH path, so a tighter row would test nothing real (see note 3 in `LOAD-NOT-DURATION.md`).

## Review notes (5 Dec, fresh reviewer)

- A fallback whose own refresh fails is retried the next round (`retryNext`), not only on a process-set change.
- After a fallback, an empty choice still removes the handles of every instance (`force`).
- Known and not changed: `SetMetricInstances` primes with one extra whole-object collect on each scope change, so a target whose join flaps pays it each round; `PDHSource` scope add/remove is covered only by the opt-in live parity test (`UNRAVIS_PROC_PARITY=1`), not by CI.
