# Blackbox coverage

The prototype uses the approved Blackbox status and charts prototype for the panel, fonts, colour tokens and outlined buttons. It keeps Open charts in the status view and offers Coverage from both status and charts.

The item spec and decisions support one table for the selected recorder, with seven kinds, status chips and the first reading in the last 24 hours. The prototype shows the recommended decisions D-1 A, D-2 A and D-3 A. Retention and SQL sit beneath the table. Refresh is manual. At 390 px the table stays within the panel and names wrap.

The [6 December live check](../../blackbox/LIVE-CHECK-2026-12-06.md) records that web’s Windows events were called stale at 600 seconds even though the host was recording. The prototype shows Quiet for that case. It keeps the documented 17 gaps on 2 December, 45–48 seconds each, and 7 gaps on 30 November in their own examples. The report also documents the remote SQL reporting limitation. Row times, retention amounts and the other scenarios are modelled where the report gives no values. The JSON fixture is the web example embedded in the HTML.

This pass used repository files only, including the item spec, decision log, UX checklist and live-check report. The owner-PC commands, current recorder data and external sources were unavailable.
