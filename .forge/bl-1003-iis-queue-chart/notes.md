# BL-1003 notes

## P-02, 2026-12-22 (external-3, branch external3/bl-1003-p02)

Found on develop (d0bb45c29):
- The cards were already built by BL-AUD-077 (web/src/lib/blackboxHttpPools.ts, web/src/components/BlackboxHttpPoolCards.svelte): D-1 A (two cards), D-2 (Integrated note on the ASP.NET line), D-3 (web copy "No line here: nothing was waiting."). Not touched here.
- Server labels: only the pool size line had a label, and only when sites were recorded (BL-1045, "Requests waiting in queue (pool X, used by site Y)"); every other per-pool queue line had its key as its label. Order was pool by pool.
- The web reads the sites back from the end of the size label (poolSites in blackboxHttpPools.ts) and shows the server label of an http line that holds "(pool " (siteLabel in blackboxSeries.ts).

Done:
- internal/server/blackbox_series.go: bbHTTPQueueFields, bbHTTPPoolKey, bbHTTPLess (field order across pools), bbHTTPPoolNames (control characters and surrounding spaces dropped, " (2)" for equal-looking names), bbHTTPPoolLabel; bbQueueLabel became bbQueueSites.
- Label without sites: "Requests waiting in the queue (CurrentQueueSize), pool P. 0 means nothing was waiting." With sites the size line keeps the sites at the end so the web parser still reads them: "Requests waiting in the queue (CurrentQueueSize). 0 means nothing was waiting (pool P, used by site S)". This is the one place the label does not end with "0 means nothing was waiting.".
- The pool manager (APP_POOL_WAS) labels use the shown name too; they come after the four queue fields.
- blackbox_series_queue_test.go (BL-1045, outside the packet's write scope) updated to the new labels: its old expectation was the key as the label, which REQ-001 removes.
- Fixture internal/server/testdata/series-http-keys.json, fragment docs/mcp/contract-fragments/BL-1003-P-02.md, BACKLOG line.

Not done here: units (P-03), the gap for a recorded 0 age while empty (waits on P-01's live read), the MCP door test (P-04).
