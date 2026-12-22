# BL-1187 notes

Root cause: `unravis ops coverage` (internal/clicore/cmdtree/ops_coverage.go, opsCoverageRun) gave each sample its kinds only from
the sample groups (GroupsPresent + TypeOfGroup) and counted every kind's gaps with the host rule (a stretch over twice the recorder
interval). The process list ("procs") maps to host there, so processes were judged only by the selected-program figures (proc10, procIO),
which come only on rounds where a selected program was confirmed; Windows events are written only when something happened. Both
rhythms read as holes. The Coverage window route (internal/server/blackbox_coverage.go + coverage.JudgeWindow, which MCP
blackbox_get_coverage asks) judges processes by the process list and makes events follow the host's minutes.

Fix: the window route's per-sample rule moved to internal/blackbox/coverage/sample.go (SampleKinds); the route and ops coverage both use
it. ops coverage adds those kinds (host stays every sample, as before), and a sparse kind (coverage.ClassOf == Sparse: events) takes the
host's gap count, as JudgeWindow copies the host row for events. A stretch with no sample at all is still a host gap, so still an events
and processes gap.

Tests: TestBL1187OpsCoverageReadsEachTypesRhythmNotAsHoles (internal/clicore/cmdtree/ops_coverage_bl1187_test.go): an hour at 15 s with
the process list every round, proc10 every 4th round and events every 5 min. Before: processes 60 gaps, events 12 (healthy). After: 0;
with a 10 minute hole host, processes and events each count 1.

Review pass (same branch): what is now the same as the Coverage window
- Hole limit: coverage.HoleLimit (exported from window.go, the limit JudgeWindow uses) is the gap limit of every ops coverage type but sql:
  twice the interval for host_metrics and processes, at least 5 minutes for iis_log, queue, services, redis and mongo.
- Processes: only the process list (coverage.SampleKinds) counts; proc10/procIO no longer make processes recorded. With the process list
  off, processes is not recorded, as in the window.
- Events: the host's gap count whenever the host was recorded in the window, also with no event (JudgeWindow copies the host row).
- The host's count is taken before the types are judged (no reliance on host being first in the list).
Tests: TestBL1187OpsCoverageAgreesWithCoverageWindowPerType (ops coverage and coverage.JudgeWindow, fed by SampleKinds as the window route
feeds it, agree on gaps per type: healthy with Redis at 60 s and the IIS log at 45 s, process list off with no event, a host hole plus an
8 minute Redis hole) and TestBL1187HoleLimitIsTheWindowsLimit. Before the review fix the first fails (redis 60, iis_log 80, processes 60
gaps, events 0 instead of 1).

Still not the same (not changed, on purpose): sql keeps its own documented rule (2x the SQL service's 60 s for its rows, 2x the interval
for host SQL counters; the window uses at least 5 minutes and reads no host SQL counters). The CLI's host counts every sample, the window
skips a sample whose host read was slow or busy. A window that starts before the recording: the CLI counts from the first sample, the
window counts the minutes before it as missing. The MCP tool blackbox_get_coverage counts gaps from its stored summaries; unchanged.
Not proven: not seen on a live recording.
