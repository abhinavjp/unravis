# T1 Reader reports covered boundary
risk: high

## Outcome
A read says from which time it is complete.

## Write scope
internal/blackbox/reader.go and its tests.

## Must not change
Budgets, file order, admission, other callers' results.

## Changes
Add CoveredFrom to ReadReport (from when not limited; oldest kept file's hour when limited or capped; to when nothing complete).

## Proof
Tests with tightened budgets: boundary cases, newest-file-over-budget, capped files; go test ./internal/blackbox.

## Depends on
T0
