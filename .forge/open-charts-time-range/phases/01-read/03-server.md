# T2 Series route accepts chunked long ranges
risk: high

## Outcome
Route answers any valid chunk with coveredFrom, oldest saved reading, keepDays when known.

## Write scope
internal/server/blackbox_series.go, blackbox.go, tests.

## Must not change
bbMaxSpan and its other users; limits; rate and admission.

## Changes
Own series window rule (From<To, years 1970-9999, To clamped to now, one request at most 7 days); add coveredFrom, oldestSaved, keepDays (nil for folder sources), recorder gaps only over the covered part; Stop cancels via request context.

## Proof
Route tests: invalid, reversed, future, limited, folder source; old <=24h golden unchanged apart from new fields.

## Depends on
T1
