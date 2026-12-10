# BL-1045 screen part: site names on the Blackbox screens (desktop only)

Owner words (nachi, 2026-12-10): "IIS site names - where all did you fix it? Case and Blackbox both?" then "add that in next rc too". Audit at rc.87 showed the web charts, the queue legend and the target picker still show the raw id or the pool only.

## Screens and text (one gate run with BL-999's registered screens)

1. **IIS request log chart** (BL-1002 prototype `rc84-proto-iis-log`, approved): every site card title reads `Shop (W3SVC12)`; a site with no name of its own reads `W3SVC12`. The legend and the picker row use the same text. Chart titles come from the server's series label, never rebuilt from the key in the page (one source for CLI, MCP, Code mode and the screen). Add group name "IIS requests per site" and plain field names (requests, slow over 1 s, p95, errors 5xx) in the shared copy file.
2. **Waiting requests chart** (BL-1003 prototype, approved): legend `Orders queue (pool OrdersPool, used by site Shop (W3SVC2))`; a pool shared by several sites lists up to 3 then "and N more"; a pool no site uses says "no site uses this pool". Decision taken: names per pool shown (the recommended answer to the open question).
3. **Target picker, app pools**: each pool row gets a quiet second line "used by Shop (W3SVC12)".
4. **Find folders** (done in slice 1): `IIS site Shop (W3SVC12)`.
5. **What's new** line (notes.json highlight, no ids in the text).

## States for the gate
site with name / without name / long name (64 bytes, cut with ellipsis and full name in the tooltip) / two sites on one pool / pool with no site / four or more sites on one pool.

## Backend first (small PRs, before the screens)
- Series answer: label for `http.<pool>.*` lines carries "used by site ..." (pool-to-site map from applicationHost.config, read-only, already parsed by `ParseAppHost` with `Site.Pools`; the recorder needs to read pools too).
- Code mode text: names in the series label (done), selectors keep taking ids only.
- `web/src/lib/discover.ts` display cap: cut with an ellipsis and keep the full text in the tooltip.

## Cannot be fixed (the name is not in the data)
Scan fallback with no applicationHost.config; dropped or picked log files; imported log attributes. Exports keep the site as a pseudonym on purpose.

## Live check owed
Real IIS host (UK-01): names in Find folders, the series labels, the chart titles.
