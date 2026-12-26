# On-demand captures: footprint (BL-823 Defender scan cost, BL-824 network bytes per program)

Built 26 December 2026. **Not run on a real Windows server yet**: every Windows number below is a bound set in code, not a measurement.
The only measured number is the cost of one event in the reader, on Linux.

## When anything runs

Never by itself. Nothing is added to the recorder service, its sampling loop or its settings. A capture exists only while a person
runs `unravis-blackbox capture network` or `capture defender` from an administrator console, for 5 to 300 seconds (default 30).

## Network capture (row 93)

| What | Bound | Where |
| --- | --- | --- |
| Time | 5 to 300 s, then the session is stopped whatever the reader does | `capture.ValidSeconds`, `etwSession.Run` |
| Stop when the process dies | a helper process stops the session when the capture process ends or 15 s after its time | `capture.RunWatchdog` |
| Left behind after a crash | stopped by the next capture, or by `capture cleanup` | `stopByName` |
| Windows buffers | 64 buffers of 64 KB: at most 4 MB, real-time, no file | `newProperties` |
| Reader memory | at most 256 program names and 8,192 process ids | `maxPrograms`, `maxPIDs` |
| Reader cost per event | 122 ns, 0 allocations (measured, Linux, `BenchmarkFeed`, 4 shared cores) | `Aggregator.Feed` |
| Process name lookups | one per process id, repeated at most once a second | `Aggregator.nameOf` |
| Result on disk | one JSON file, at most 51 rows; 20 kept per kind, 30 days | `Store.prune` |

What is not known: how many events per second a busy server produces and whether Windows drops any at that rate. A capture reports
`lostEvents` and `lostBuffers` and marks its totals as a lower bound when either is above zero.

Why it adds something: the recorder already has bytes per network interface (`netsum.go`) and connection counts per program
(BL-817, row 79). Neither says which program moved the bytes. Windows has no cheap counter for that; the kernel network events are
the only source, which is why this is a short capture and not a collector.

## Defender capture (row 92)

It uses Defender's own recorder through the two documented cmdlets (`New-MpPerformanceRecording`, `Get-MpPerformanceReport`), started
once in Windows PowerShell with a fixed script. The event layout of Defender's provider could not be established without a Windows
machine, so the cmdlets were chosen over reading its events directly.

| What | Bound | Where |
| --- | --- | --- |
| Time | 5 to 300 s of recording, then the report; the whole run is stopped after the recording time plus 3 minutes | `winDefender.Record` |
| Processes started | one (`powershell.exe` from the system folder); none when Defender's service is absent or stopped | `RunDefender` |
| Temporary file | Defender's recording, in a folder made for the run in the administrator's own temporary folder; deleted before the command ends, and again at the next capture | `winDefender.Record` |
| Output read | at most 1 MB | `maxDefenderOutput` |
| Result on disk | three lists of at most 50 rows | `ParseDefender` |

What is not known: the size of the temporary recording and the CPU cost of Defender's recorder on a busy server (it is Microsoft's
own tool; its cost is not ours to bound beyond the time), and whether the report's durations arrive as time spans on every Defender
version. When they do not, the durations are left out and the result says so.

## Tests

- Linux: `go test ./internal/blackbox/capture ./cmd/unravis-blackbox -run Capture` (decoder on synthetic payloads, cut-short and
  malformed input, process exit and id reuse, lost events, refusals, retention, the sentinel for paths and addresses).
- Windows, elevated: `go test ./internal/blackbox/capture -run Windows -v` (a real 8 MiB loopback transfer must be counted under the
  test program's name; a session left behind is taken over; a second capture is refused; the Defender run on whatever the machine
  has). They skip when not elevated. **Not run yet.**
