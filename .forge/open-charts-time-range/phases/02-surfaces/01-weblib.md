# T3 Range, chunk planner, merge
risk: high

## Outcome
Pure functions turn a range into chunks and merge answers.

## Write scope
web/src/lib/blackboxSeries.ts, a new lib file if it grows, tests.

## Must not change
Existing preset results for spans that fit one read, apart from completeness.

## Changes
Parse From/To; one bucket size; chunk edges on bucket edges; alignedRequest stops capping by MAX_SPAN_MS; define merge per field: lines and gaps (join across edges), group counts, process peaks and starts, events, markers, dumps, rows, top-N re-picked over the union; continue from coveredFrom.

## Proof
Merged chunks equal the single read on a range that fits one read, listing any field that cannot; limited-chunk and failed-chunk cases; npm test.

## Depends on
T2
