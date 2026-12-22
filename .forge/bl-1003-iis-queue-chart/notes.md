# BL-1003 notes

## P-02, 2026-12-22 (external-3, branch external3/bl-1003-p02)

Found on develop (d0bb45c29):
- The cards were already built by BL-AUD-077 (web/src/lib/blackboxHttpPools.ts, web/src/components/BlackboxHttpPoolCards.svelte): D-1 A (two cards), D-2 (Integrated note on the ASP.NET line), D-3 (web copy "No line here: nothing was waiting."). Not touched here.
- Server labels: only the pool size line had a label, and only when sites were recorded (BL-1045, "Requests waiting in queue (pool X, used by site Y)"); every other per-pool queue line had its key as its label. Order was pool by pool.
- The web reads the sites back from the end of the size label (poolSites in blackboxHttpPools.ts) and shows the server label of an http line that holds "(pool " (siteLabel in blackboxSeries.ts).

Done:
- internal/server/blackbox_series.go: bbHTTPQueueFields, bbHTTPPoolKey, bbHTTPLess (field order across pools), bbHTTPPoolNames (control characters and surrounding spaces dropped, " (2)" for equal-looking names), bbHTTPPoolLabel; bbQueueLabel became bbQueueSites.
- Label without sites: "Requests waiting in the queue (CurrentQueueSize), pool P. 0 means nothing was waiting." With sites the size line keeps BL-1045's label exactly (see the REQ-005 exception below).
- The pool manager (APP_POOL_WAS) labels use the shown name too; they come after the four queue fields.
- blackbox_series_queue_test.go (BL-1045, outside the packet's write scope) updated to the new labels: its old expectation was the key as the label, which REQ-001 removes.
- Fixture internal/server/testdata/series-http-keys.json, fragment docs/mcp/contract-fragments/BL-1003-P-02.md, BACKLOG line.

Not done here: units (P-03), the gap for a recorded 0 age while empty (waits on P-01's live read), the MCP door test (P-04).

## Review findings, 2026-12-22 (external-3)

- REQ-005 exception, to keep BL-1045's screen: the size line of a pool whose sites the recorder knows keeps BL-1045's label
  exactly, "Requests waiting in queue (pool P, used by site S)" (P is the shown name of REQ-006/REQ-020). The charts screen
  shows the server's label of an http line holding "(pool " cut at 120 characters (siteLabel/lineTitle in
  web/src/lib/blackboxSeries.ts) and reads the sites from its end (poolSites in blackboxHttpPools.ts); the longer BL-1003
  start pushed the site past the cut, and no screen words change this way. Every other pool line, and the size line of a pool
  with no sites, keeps the BL-1003 label ending "0 means nothing was waiting.". The fake label of
  tools/e2e/specs/bb-charts-site-names.spec.ts is again what the server sends (TestBL1003QueueLabelKeepsSites checks the
  same string); the e2e spec is not changed.
- MCP door (internal/mcp/blackbox.go bbPoolsNeedingAttentionFirst, BL-1153 R-05): the 40-line cut kept all lines of a pool
  needing attention first, which pushed other pools' sizes out (9 of 37 sizes cut from the server's real order). Now every
  pool's size comes first (attention pools first), then the attention pools' other lines, then the rest, each part in the
  server's order. A strict "attention first inside each field" would cut the stopped pool's state line once there are more
  than about 8 pools, which R-05's test (all 10 lines of the stopped pool kept with 12 pools) forbids; this order keeps both.
  Test over the real route: internal/server/blackbox_series_http_test.go TestBL1003MCPKeepsEveryPoolSize (37 and 12 pools).
- Names: invisible format characters (unicode.Cf) are dropped too, so "Orders\u200b" is "Orders (2)"; a name made only of
  spaces is shown quoted ("   ") instead of as blank space. Test TestPoolNamesDropFormatCharactersBL1003.
