# BL-AUD-077 notes (external-2, package 1)

Goal: build on real recorder data what web/prototype/blackbox-charts-iisqueue-PROTOTYPE.html shows (BL-1003 cards), and raise
minPct for blackbox-charts-iisqueue only to what is measured.

Current behaviour (before): the http group's queue lines are plain lines in the counter list; no pool cards, no status line,
no chooser, no machine-wide card.

Behaviour (after): under the main chart, "Waiting requests per pool" draws the busiest five pools on four strips (requests
waiting, oldest waiting request, requests turned away, requests arriving), with a plain status line, a legend that marks one
pool, "Choose pools (n of N)" and "Show all as thin lines" past five pools, "Show only queueing pools", a help box, flat-zero
strips folded behind "Show chart", the Numbers table, "No line here: nothing was waiting." for an empty oldest-age strip.
A second card holds the three machine-wide lines (D-1 A). The doors box names CLI, MCP and Code mode. Not readable and no IIS
have their own sentences. The counter list keeps every http line as before (nothing removed there).

Acceptance: web/tests/bl1003.httppools.model.test.cjs green; tools/e2e/specs/bb-charts-httpqueue.spec.ts written from home;
button coverage gate ok; measured coverage recorded.

Failure states: recording not readable (charts' own error), http group not read (Not read: waiting requests), no IIS pools
(No web server queues here), a pool with no reading at the end (no reading now), a gap (line breaks, never 0).

Reuse map:
- series answer: internal/server/blackbox_series.go (http.<pool>.<field>, bbQueueLabel for sites); no server change.
- model: web/src/lib/blackboxHttpPools.ts (new), copy web/src/lib/copy/blackboxHttpPoolsCopy.ts (new).
- cards: web/src/components/BlackboxHttpPoolCards.svelte (new), placed by BlackboxCharts.svelte after the IIS log cards.
- doors: blackbox_get_series / unravis blackbox series --group http / unravis.blackbox_get_series, unchanged.

Not built: the lane picker (BL-1003 P-07), live proof on UK-01 (P-10), the units check (P-03): oldest age is shown with the
unit the series answer gives (ms), the prototype says seconds.
