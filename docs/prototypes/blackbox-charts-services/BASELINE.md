# Baseline: Blackbox Charts pop-up, Windows services
Baseline commit: 14c3e8b5d
Scope: enhancement

## Baseline verified
Written on 2026-12-28, after the owner's approval on 27 Dec 2026, from the source at the commit above (origin/develop). The source was read; the running build was not opened in this pass, so no render of today's screen is listed here yet. A render of the Charts pop-up with a services recording is still to be taken on the PC, before the build is compared.
Source: `web/src/components/BlackboxCharts.svelte`, `web/src/lib/blackboxSeries.ts`, `web/src/components/BlackboxLanes.svelte`, `web/src/lib/copy/bbLanesCopy.ts`.
Today, from the source:
- The Charts pop-up is `dialog.bbc` (`web/src/components/BlackboxCharts.svelte:787`); the SQL Server cards are mounted in its body (`web/src/components/BlackboxCharts.svelte:1036`).
- The group title "Windows services" already exists (`web/src/lib/blackboxSeries.ts:196`).
- A services line is drawn like any other figure, named "Service state (1 stopped, 4 running)", "Service restarts" or "Service last exit code" (`web/src/lib/blackboxSeries.ts:350`). There is no lane of state words, no change mark, no note and no empty state for services.
- The Investigation timeline has its own "Blackbox lanes" and "Choose lanes" picker (`web/src/components/BlackboxLanes.svelte:178`, `web/src/lib/copy/bbLanesCopy.ts:11`) with no Windows services group.

## Delta
| Change | Today | Reason |
|---|---|---|
| A "Windows services" card: one bar per service with the state word in it, each state with its own fill and pattern | a numeric line "Service state (1 stopped, 4 running)" | Owner decision lane look A, 25 Dec 2026 (cmsg_01DwkXosespyiK2P96Piv7XHJ5tRLr5enQohmrZZdF2XET); a number for a state is not readable |
| Change, restart and grouped marks above the bar, with Details (time, UTC, stop code) | none | REQ-019 to REQ-021: when it changed and whether it crashed (D-4 A) |
| A gap drawn as a hatched band; "could not be read" and "not installed" have their own look | not told apart | D-3 A: a missing reading is never a stop |
| Count chips and one status line | none | REQ-019 first-screen sentence |
| Notes for names not found and names left out (16-row cap) | none | REQ-020, D-2 A |
| Empty, not recorded, loading and error states | none for services | REQ-020 |
| "All changes" table and "Use it from the command line" folds | none | The same answer as the CLI, MCP and Code mode (parity) |
| A "Windows services" group in Choose lanes | none | Lane question 7 of "Waits for prototype", answered in the approved prototype |

Backend: yes

## Backend trace
- `internal/server/blackbox_series.go:46` lists the `services` group in the series route.
- `internal/server/blackbox_series.go:345` answers `serviceChanges`, `serviceChangesTruncated` and `serviceNotes`.
- `internal/server/blackbox_series_services.go:89` builds the services lines from the typed rows; `internal/server/blackbox_series_services.go:255` the state line, `internal/server/blackbox_series_services.go:274` the restarts line, `internal/server/blackbox_series_services.go:310` the plain names.
- `internal/blackbox/services_model.go:18` holds the state numbers 0 to 7.

## Unverified
- Today's screen with a real services recording (no render taken; no Live server records services yet, packet P-12).
- The answer caps the change list at 100 (`serviceChangesTruncated`); the prototype shows no truncated list.
