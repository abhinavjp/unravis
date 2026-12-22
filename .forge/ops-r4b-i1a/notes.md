# OPS-R4B-I1a notes (workstream 3, external-3)

- Reserved in PR #1286 (package h3-7-installer-pin-followups).
- L1: `internal/setup/txn.go` DeleteValue removes a value of an unreadable type (GetString says ErrWrongType and none of the three getters read it) with an honest journal note; `journal.go` undo of a "not there" value treats ErrNotFound as done. Fake registry gains `Other` values and `SetOtherType`.
- T2: `internal/authenticode` (new) holds the one copy of Inspect, openLocked and the WinVerifyTrust signer code; `internal/setup/image_windows.go` and `internal/keeper/opscaller_windows.go` call it. The two old copies were textually identical from `var (` to the end (checked with diff before moving).
- T1: Windows test flips one byte of a signed program copy (pwsh, git, msedge); skips with a message when none is found.
- Not built: L3 (owner decision: which release signers to trust), L5 (uninstall is not journalled by design).
- Review round 1: no high or medium; lows fixed: DeleteValue reads the value once and returns a read error other than "not found" (no silent skip), the fake registry's DeleteValue says ErrNotFound like Windows (so the rollback test now fails without the journal fix, checked), comments fixed, the signer test compares the copy with the original, fails on a CI runner with no signed program, and explains the flip offset. The access-denied read is tested with a wrapped registry (TestOPSR4BI1aDeleteValueReportsAValueItCannotRead).
