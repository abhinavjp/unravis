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

Not proven: not seen on a live recording. A recording with the process list off but programs selected still judges processes by the
proc10/procIO rhythm. iis_log, redis and mongo keep the CLI's 2x interval rule (the window uses at least 5 minutes); not changed here.
