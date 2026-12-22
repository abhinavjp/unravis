# BL-713 notes (workstream 3, external-3)

- Reserved in PR #1283 (package h3-5-diag-resume).
- Fix in `internal/blackbox/diag.go`: `resumePending` (resumed event only after a line reaches the file), `asideNotePending` + `writeAsideNoteLocked` (one event line when the old `.1` stays at `.1.tmp`), restore-first at the start of a rotation, leftover side file dropped after a rotation that worked, `ReadDiagTail` reads `.1.tmp` when `.1` is missing, `diagFS` gains `OpenFile` and `Lstat` so tests can fail them.
- Tests: `internal/blackbox/diag_resume_test.go` (4 tests); the first two were mutation-checked against the old code.
- Review round 1: no high or medium; five lows. Fixed: tail reads the side copy, note waits for an open file, leftover side file dropped, Lstat through diagFS. Not tested: a stop while a resume is pending (hard to reach: the file must reach the cap while it cannot be opened).
- Not proven: a live recorder with a held-open log on Windows.
- Review round 2: no high or medium; lows fixed in 6496925cd: no note once the copy is back in place, the note never takes the file past its cap, tests for both and for the rotation after a failed put-back where rename cannot overwrite. Still not tested: a stop while a resume is pending.
