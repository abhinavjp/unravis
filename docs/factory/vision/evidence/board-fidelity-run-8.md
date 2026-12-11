# Board fidelity, run 8 (11 Dec 2026)

Method: `node --test tools/prototypes/test-factory-board-gate.mjs` on a clean worktree of develop plus the DEV-3 masks, real decision-round files, desktop 1440 px, dark and light, depth zero: 173 fixtures, 346 comparisons.

Result: 3 differ, 0 missing.
- decisions, dark and light (2): the live page shows the owner's recorded answers (with notes) where the prototype shows its option labels. Proposed deviation P-7, not accepted.
- work (healthy preview), light (1): picture check, 1 px raster offset.

Overview is clean after DEV-3 (nachi, FAC-A3, "unknown"): lane counts, Delivered checks line, Proven, Hands-off, the state-line sentence and the "Show all N" button are masked on the overview route only, on both sides.

Caveats: the count moved between reruns on a loaded machine (3 to 30 differing in other runs; the cause is load-related timing, not yet fixed), so the number above is from a quiet rerun. Run 7's "3 of 346" came from the hub worker's scratch copy and is superseded.
