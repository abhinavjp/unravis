# Instructions

- Following Playwright test failed.
- Explain why, be concise, respect Playwright best practices.
- Provide a snippet of code with the fix, if possible.

# Test info

- Name: ui-tour.spec.ts >> UIT-TOUR-10: What happened with no events says so plainly (390)
- Location: specs/ui-tour.spec.ts:526:7

# Error details

```
Test timeout of 60000ms exceeded.
```

```
Error: page.evaluate: Test timeout of 60000ms exceeded.
```

# Page snapshot

```yaml
- generic [ref=e3]:
  - heading "Analysis" [level=1] [ref=e4]
  - link "Skip to main content" [ref=e5] [cursor=pointer]:
    - /url: "#main-content"
  - banner [ref=e6]:
    - generic [ref=e7]: Unravis
    - generic [ref=e13]:
      - 'button "Audit sources: 2 sources" [ref=e15] [cursor=pointer]':
        - generic [ref=e17]: 2 sources
      - generic [ref=e18]:
        - 'button "More: a panel is open" [ref=e20] [cursor=pointer]':
          - generic [ref=e25]: More
        - generic "Every time on screen, and every time you type, is in this zone" [ref=e26]:
          - combobox "Show and type times in" [ref=e27]:
            - option "London"
            - option "Dublin"
            - option "UTC" [selected]
            - option "India"
            - option "Australia (Sydney)"
            - option "Dubai"
            - option "New York"
            - option "This computer (UTC)"
        - 'button "Theme: auto. Change theme" [ref=e28] [cursor=pointer]'
  - region "Scope" [ref=e32]:
    - generic [ref=e33]:
      - region "Comparison settings" [ref=e34]:
        - generic [ref=e35]:
          - group "Quick ranges" [ref=e36]:
            - generic [ref=e37]:
              - text: Range
              - button "What does Time window mean?" [ref=e39] [cursor=pointer]:
                - generic [aria-hidden] [ref=e40]: "?"
            - button "Last 15 min" [pressed] [ref=e41] [cursor=pointer]
            - button "Last hour" [ref=e42] [cursor=pointer]
            - button "Last 4 hours" [ref=e43] [cursor=pointer]
            - button "Last 24 hours" [ref=e44] [cursor=pointer]
            - button "Last 7 days" [ref=e45] [cursor=pointer]
          - group "Request type" [ref=e46]:
            - generic [ref=e47]:
              - text: Type
              - button "What does Synchronous mean?" [ref=e49] [cursor=pointer]:
                - generic [aria-hidden] [ref=e50]: "?"
            - generic [ref=e51]:
              - button "All" [ref=e52] [cursor=pointer]
              - button "Sync" [pressed] [ref=e53] [cursor=pointer]
              - button "Async" [ref=e54] [cursor=pointer]
              - button "Hangfire" [ref=e55] [cursor=pointer]
              - button "HTTP" [ref=e56] [cursor=pointer]
      - group [ref=e57]:
        - generic "More filters" [ref=e58] [cursor=pointer]
      - generic [ref=e59]:
        - status
        - button "Run analysis" [ref=e60] [cursor=pointer]
  - button "Close the Blackbox panel" [ref=e61]
  - dialog [ref=e62]:
    - generic [ref=e63]:
      - generic [ref=e64]:
        - heading "Blackbox" [level=2] [ref=e65]
        - paragraph [ref=e66]: A recorder you place on a server. It is not part of any case.
      - button "Close the Blackbox panel" [ref=e67] [cursor=pointer]: ×
    - generic [ref=e68]:
      - generic [ref=e69]: In a nutshell Think of the black box in an aeroplane. It records quietly all the time. When something goes wrong, you open the recording and look. Unravis reads what it has recorded. It never changes your server.
      - generic [ref=e70]:
        - button "Place a Blackbox" [ref=e71] [cursor=pointer]
        - button "Scan this PC" [ref=e72] [cursor=pointer]
        - button "Add one by folder, share or address" [ref=e73] [cursor=pointer]
        - button "Start the tutorial" [ref=e74] [cursor=pointer]
      - paragraph [ref=e75]: Unravis reads your servers. It never changes them. On this PC it can start, stop, change or remove its own Blackbox, and Windows asks you first.
      - paragraph [ref=e76]: A recorder is the small program that watches a server's databases.
      - list "Blackbox" [ref=e77]:
        - listitem [ref=e78]:
          - generic [ref=e79]:
            - strong [ref=e80]: web-a
            - generic [ref=e81]: this PC
            - generic [ref=e82]: Nothing needs you
            - generic [ref=e86]: Recording
          - paragraph [ref=e90]: Last reading 20 Oct, 08:59. 1.3 MB of 5 GB used.
          - generic [ref=e92]:
            - 'button "Open status: web-a" [ref=e93] [cursor=pointer]': Open status
            - 'button "Open charts: web-a" [ref=e94] [cursor=pointer]': Open charts
          - group [ref=e98]:
            - generic "More about this recorder" [ref=e99] [cursor=pointer]
        - listitem [ref=e100]:
          - generic [ref=e101]:
            - strong [ref=e102]: web-b
            - generic [ref=e103]: another server
            - generic [ref=e104]: View only
            - generic [ref=e105]: Nothing needs you
            - generic [ref=e109]: Recording
          - paragraph [ref=e113]: Last reading 20 Oct, 08:58.
          - generic [ref=e115]:
            - 'button "Open status: web-b" [ref=e116] [cursor=pointer]': Open status
            - 'button "Open charts: web-b" [ref=e117] [cursor=pointer]': Open charts
          - group [ref=e121]:
            - generic "More about this recorder" [ref=e122] [cursor=pointer]
        - listitem [ref=e123]:
          - generic [ref=e124]:
            - strong [ref=e125]: web-old
            - generic [ref=e126]: another server
            - generic [ref=e127]: View only
            - generic [ref=e128]: Recorder stopped
          - paragraph [ref=e131]: Recording is stopped. Nothing was deleted.
          - generic [ref=e132]:
            - generic [ref=e133]:
              - 'button "Open status: web-old" [ref=e134] [cursor=pointer]': Open status
              - 'button "Open charts: web-old" [disabled] [ref=e135]': Open charts
            - paragraph [ref=e139]: Charts appear after the first reading, within about 15 s.
          - group [ref=e140]:
            - generic "More about this recorder" [ref=e141] [cursor=pointer]
        - listitem [ref=e142]:
          - generic [ref=e143]:
            - strong [ref=e144]: web-c
            - generic [ref=e145]: another server
            - generic [ref=e146]: View only
            - generic [ref=e147]: Disk space needs you
            - generic [ref=e150]: Recording
          - paragraph [ref=e154]: Last reading 20 Oct, 08:59. 459 KB of 5 GB used.
          - generic [ref=e156]:
            - 'button "Open status: web-c" [ref=e157] [cursor=pointer]': Open status
            - 'button "Open charts: web-c" [ref=e158] [cursor=pointer]': Open charts
          - group [ref=e162]:
            - generic "More about this recorder" [ref=e163] [cursor=pointer]
        - listitem [ref=e164]:
          - generic [ref=e165]:
            - strong [ref=e166]: web-d
            - generic [ref=e167]: another server
            - generic [ref=e168]: View only
            - generic [ref=e169]: Nothing needs you
            - generic [ref=e173]: Recording
          - paragraph [ref=e177]: Last reading 20 Oct, 08:59. 459 KB of 5 GB used.
          - generic [ref=e179]:
            - 'button "Open status: web-d" [ref=e180] [cursor=pointer]': Open status
            - 'button "Open charts: web-d" [ref=e181] [cursor=pointer]': Open charts
          - group [ref=e185]:
            - generic "More about this recorder" [ref=e186] [cursor=pointer]
        - listitem [ref=e187]:
          - generic [ref=e188]:
            - strong [ref=e189]: web-e
            - generic [ref=e190]: another server
            - generic [ref=e191]: View only
            - generic [ref=e192]: Recorder stopped
          - paragraph [ref=e195]: Nothing answered at http://web-e:7788. The server may be off, or the port is blocked.
          - generic [ref=e196]:
            - generic [ref=e197]:
              - 'button "Open status: web-e" [ref=e198] [cursor=pointer]': Open status
              - 'button "Open charts: web-e" [disabled] [ref=e199]': Open charts
            - paragraph [ref=e203]: Charts appear after the first reading.
          - group [ref=e204]:
            - generic "More about this recorder" [ref=e205] [cursor=pointer]
        - listitem [ref=e206]:
          - generic [ref=e207]:
            - strong [ref=e208]: web-f
            - generic [ref=e209]: another server
            - generic [ref=e210]: View only
            - generic [ref=e211]: Recorder stopped
          - paragraph [ref=e214]: 1 recording file could not be read to the end. What was read is used; the rest counts as a gap, never as zero.
          - generic [ref=e216]:
            - 'button "Open status: web-f" [ref=e217] [cursor=pointer]': Open status
            - 'button "Open charts: web-f" [ref=e218] [cursor=pointer]': Open charts
          - group [ref=e222]:
            - generic "More about this recorder" [ref=e223] [cursor=pointer]
        - listitem [ref=e224]:
          - generic [ref=e225]:
            - strong [ref=e226]: web-g
            - generic [ref=e227]: this PC
            - generic [ref=e228]: Recorder stopped
          - paragraph [ref=e231]: No Blackbox has been placed on this PC yet. Place one to record the host while a slowdown happens.
          - generic [ref=e232]:
            - generic [ref=e233]:
              - 'button "Open status: web-g" [ref=e234] [cursor=pointer]': Open status
              - 'button "Open charts: web-g" [disabled] [ref=e235]': Open charts
            - paragraph [ref=e239]: Charts appear after the first reading.
          - group [ref=e240]:
            - generic "More about this recorder" [ref=e241] [cursor=pointer]
        - listitem [ref=e242]:
          - generic [ref=e243]:
            - strong [ref=e244]: old-box
            - generic [ref=e245]: another server
            - generic [ref=e246]: View only
            - generic [ref=e247]: Recorder stopped
          - paragraph [ref=e250]: There is no Blackbox at E:\OldBox.
          - generic [ref=e251]:
            - generic [ref=e252]:
              - 'button "Open status: old-box" [ref=e253] [cursor=pointer]': Open status
              - 'button "Open charts: old-box" [disabled] [ref=e254]': Open charts
            - paragraph [ref=e258]: Charts appear after the first reading.
          - group [ref=e259]:
            - generic "More about this recorder" [ref=e260] [cursor=pointer]
  - dialog [ref=e261]:
    - banner [ref=e262]:
      - generic [ref=e263]:
        - 'heading "Charts: web-c" [level=2] [ref=e264]'
        - paragraph [ref=e265]: Recorded from 2026-10-20 05:00 UTC to 2026-10-20 08:59 UTC. Times are in UTC. Same counters as Perfmon. Names in brackets are what Perfmon calls them.
      - generic [ref=e266]:
        - 'button "Start the tutorial: this screen" [active] [ref=e267] [cursor=pointer]'
        - button "Close charts" [ref=e268] [cursor=pointer]: ×
    - region [ref=e269]:
      - heading "How to read these charts" [level=3] [ref=e270]
      - list [ref=e271]:
        - listitem [ref=e272]: Pick a time range at the top. The newest recording is on the right.
        - listitem [ref=e273]: Tick the counters you want in the list, or press a question to pick them for you.
        - listitem [ref=e274]: Point at a chart, or touch it, to read the values. The table under the chart gives the last, average, lowest and highest.
      - button "Got it" [ref=e275] [cursor=pointer]
    - generic [ref=e276]:
      - group "Time range" [ref=e277]:
        - button "Last 15 min" [ref=e278] [cursor=pointer]
        - button "Last hour" [ref=e279] [cursor=pointer]
        - button "Last 6 hours" [pressed] [ref=e280] [cursor=pointer]
        - button "Last 24 hours" [ref=e281] [cursor=pointer]
        - button "Last 7 days" [ref=e282] [cursor=pointer]
      - group "View" [ref=e283]:
        - button "Charts" [ref=e284] [cursor=pointer]
        - button "What happened" [pressed] [ref=e285] [cursor=pointer]
        - button "Latest compared" [ref=e286] [cursor=pointer]
        - button "Everything" [ref=e287] [cursor=pointer]
    - 'region "Charts: web-c" [ref=e289]':
      - paragraph [ref=e290]: "Disk low: The recordings drive has 6% free, under 10%. The Blackbox will pause when it runs out of room."
      - paragraph [ref=e291]: This is about the recorder only. For the server itself, read the charts and the Windows events.
      - paragraph [ref=e292]: Nothing is recorded before 05:00 UTC, so earlier hours, such as overnight, cannot be checked here.
      - region "What this shows" [ref=e293]:
        - paragraph [ref=e294]:
          - strong [ref=e295]: What this shows
          - text: · Blackbox, the flight recorder, records how this server behaves.
      - heading "Recorder notes" [level=3] [ref=e296]
      - paragraph [ref=e297]: No events were recorded in this time range.
      - heading "Timeline of this time range" [level=3] [ref=e298]
      - paragraph [ref=e299]: Diamonds are crash dumps, bars are restarts, dots are Windows events and hatched blocks are time with no recording.
      - group "Timeline of this time range" [ref=e300]:
        - group [ref=e301]:
          - generic "Timeline lanes (all empty)" [ref=e302] [cursor=pointer]
        - generic [ref=e303]: Windows events
        - generic [ref=e306]:
          - generic [ref=e307]: 20 Oct 05:00 UTC
          - generic [ref=e308]: 20 Oct 09:00 UTC
      - group [ref=e309]:
        - heading "Windows events in this range" [level=3] [ref=e311] [cursor=pointer]
      - heading "Recording health" [level=3] [ref=e312]
      - table [ref=e313]:
        - rowgroup [ref=e314]:
          - row [ref=e315]:
            - rowheader "Blackbox state" [ref=e316]
            - 'cell "Disk low: The recordings drive has 6% free, under 10%. The Blackbox will pause when it runs out of room." [ref=e317]'
          - row [ref=e319]:
            - rowheader "Samples in this range" [ref=e320]
            - cell "960 of about 960 (100 %)" [ref=e321]
          - row [ref=e323]:
            - rowheader "Time with no recording" [ref=e324]
            - cell "None" [ref=e325]
          - row [ref=e327]:
            - rowheader "Recording files" [ref=e328]
            - cell "4 read" [ref=e329]
  - main [ref=e331]:
    - generic [ref=e332]:
      - region "Zoom" [ref=e333]:
        - heading "Zoom" [level=2] [ref=e334]
        - generic [ref=e335]:
          - navigation "Zoom steps" [ref=e337]:
            - list [ref=e338]:
              - listitem [ref=e339]: 15 minutes
          - generic [ref=e340]:
            - button "Back" [disabled] [ref=e341]
            - button "Zoom in" [ref=e342] [cursor=pointer]
            - button "Zoom out" [disabled] [ref=e343]
            - button "Reset" [disabled] [ref=e344]
        - paragraph [ref=e346]:
          - strong [ref=e347]: Whole period
          - text: "Showing 20 Oct 08:45 to 09:00 UTC. Interval: 10 seconds (automatic)."
        - generic [ref=e348]:
          - paragraph [ref=e350]:
            - text: The strip under the chart shows the whole period, and the highlighted part is what you are looking at.
            - button "Explain in simple words" [ref=e351] [cursor=pointer]: "?"
          - generic [ref=e352]:
            - button "Earlier" [disabled] [ref=e353]
            - group "Zoomed to 20 Oct 08:45 to 09:00 UTC of 15 minutes." [ref=e354] [cursor=pointer]:
              - slider "Start of the zoomed window" [ref=e447]
              - slider "End of the zoomed window" [ref=e448]
            - button "Later" [disabled] [ref=e449]
        - paragraph [ref=e450]:
          - text: Drag across a chart to zoom in.
          - button "More about zooming" [ref=e451] [cursor=pointer]: "?"
        - status [ref=e452]: Showing 20 Oct 08:45 to 09:00 UTC.
      - generic [ref=e453]:
        - generic [ref=e454]:
          - region "Pulse" [ref=e455]:
            - paragraph [ref=e457]:
              - text: Five headline figures and one timeline give the quick picture of the period.
              - button "Explain in simple words" [ref=e458] [cursor=pointer]: "?"
            - heading "Key figures" [level=2] [ref=e459]
            - generic [ref=e460]:
              - button "Requests 508 in the selected period" [ref=e461] [cursor=pointer]:
                - generic [ref=e462]: Requests
                - generic [ref=e463]: "508"
                - generic [ref=e464]: in the selected period
                - generic [aria-hidden] [ref=e465]: Where is it? ›
              - button "Completion 98.4% 500 completed" [ref=e466] [cursor=pointer]:
                - generic [ref=e467]: Completion
                - generic [ref=e468]: 98.4%
                - generic [ref=e469]: 500 completed
                - generic [aria-hidden] [ref=e470]: Where is it? ›
              - button "Observed P95 256 ms 5.0x the earlier period Observed API time (AuditCreateTime + ApiTime)" [ref=e471] [cursor=pointer]:
                - generic [ref=e472]: Observed P95
                - generic [ref=e473]: 256 ms
                - generic [ref=e474]: 5.0x the earlier period
                - generic [ref=e475]: Observed API time (AuditCreateTime + ApiTime)
                - generic [aria-hidden] [ref=e476]: Where is it? ›
              - button "4xx 0 0.0% of requests" [ref=e477] [cursor=pointer]:
                - generic [ref=e478]: 4xx
                - generic [ref=e479]: "0"
                - generic [ref=e480]: 0.0% of requests
                - generic [aria-hidden] [ref=e481]: Where is it? ›
              - button "5xx 0 0.0% of requests" [ref=e482] [cursor=pointer]:
                - generic [ref=e483]: 5xx
                - generic [ref=e484]: "0"
                - generic [ref=e485]: 0.0% of requests
                - generic [aria-hidden] [ref=e486]: Where is it? ›
            - status [ref=e487]: P95 is about 5 times what it was in the previous 15 minutes. The biggest rise is in Payroll.Run. Open "Where is it?" to see which operations changed most.
            - generic [ref=e488]:
              - paragraph [ref=e489]:
                - text: 6 of 506 requests (1.2%) had no final result on 20 Oct, 08:45–09:00 UTC. Of these, 6 had no recorded finish. Of all 508 requests, 2 had a timing that could not be used, so they are left out of the 506 above.
                - button "What does Incomplete request mean?" [ref=e491] [cursor=pointer]:
                  - generic [aria-hidden] [ref=e492]: "?"
              - button "More detail" [ref=e493] [cursor=pointer]
            - region "Requests over time" [ref=e494]:
              - generic [ref=e495]:
                - heading "Requests over time Times in UTC" [level=2] [ref=e496]
                - generic [ref=e497]:
                  - generic [ref=e498]: Requests per interval
                  - generic [ref=e500]:
                    - text: P95 · Observed API time (AuditCreateTime + ApiTime)
                    - button "What does P95 mean?" [ref=e503] [cursor=pointer]:
                      - generic [aria-hidden] [ref=e504]: "?"
                  - generic [ref=e505]: No timed requests between
                  - generic [ref=e507]: Slowest request in the interval
              - paragraph [ref=e510]:
                - text: Bars count the requests in each interval, and with one request type chosen a line shows how slow the slower ones were.
                - button "Explain in simple words" [ref=e511] [cursor=pointer]: "?"
              - 'img "Requests per interval with the 95th percentile and the slowest request of each interval, in UTC. Left axis: requests per interval, whole requests. Right axis: response time in milliseconds (the P95 line and the slowest request of each interval). Bottom axis: time, in UTC." [ref=e513]'
          - generic [ref=e516]:
            - button "Where is it?" [ref=e517] [cursor=pointer]
            - button "All operations" [ref=e518] [cursor=pointer]
            - button "Add files" [ref=e519] [cursor=pointer]
            - paragraph [ref=e520]: Tap a figure, or open the ranked list of operations. Add files to bring in SQL, Redis, IIS or server logs for the same period.
          - region "Daily and hourly view" [ref=e521]:
            - button "Daily and hourly view ▸" [ref=e523] [cursor=pointer]
        - text: Operation Request type Completion % Incomplete Pending async Unusable Kind and outcome Current requests Extra waiting (total) P95 vs reference P95 difference (ms) 4xx % 5xx % Completion % P50 P90 P99 Comparison Kind and outcome Current requests Extra waiting (total) P95 vs reference P95 difference (ms) 4xx % 5xx % Completion % P50 P90 P99 Comparison Kind and outcome Current requests Extra waiting (total) P95 vs reference P95 difference (ms) 4xx % 5xx % Completion % P50 P90 P99 Comparison Kind and outcome Current requests Extra waiting (total) P95 vs reference P95 difference (ms) 4xx % 5xx % Completion % P50 P90 P99 Comparison Kind and outcome Current requests Extra waiting (total) P95 vs reference P95 difference (ms) 4xx % 5xx % Completion % P50 P90 P99 Comparison Kind and outcome Current requests Extra waiting (total) P95 vs reference P95 difference (ms) 4xx % 5xx % Completion % P50 P90 P99 Comparison Kind and outcome Current requests Extra waiting (total) P95 vs reference P95 difference (ms) 4xx % 5xx % Completion % P50 P90 P99 Comparison Kind and outcome Current requests Extra waiting (total) P95 vs reference P95 difference (ms) 4xx % 5xx % Completion % P50 P90 P99 Comparison
      - status [ref=e524]:
        - text: Changes stay in this tab until it closes.
        - button "Reset investigation" [ref=e525] [cursor=pointer]
```

# Test source

```ts
  1   | // UI packet A: the Blackbox first-run tour and the "What happened" view, each at 1440x900 and 390x844.
  2   | // Live demo path: the demo Blackbox "web-a" (a crash dump, a restart, Windows events) and "web-c" (nothing unusual recorded).
  3   | // Where the demo cannot give a shape (held-back notes, by-design cadence notes, 130 events, one very long text, a failed read) the
  4   | // test answers ONLY the series route (POST /api/blackbox/<id>/series) from the real answer with the extra rows added, or with an
  5   | // error; the tour, the view and every other call are the real ones. Those tests say MOCK in their first comment line.
  6   | // Every scenario saves a full-page screenshot per width (dark, and `-light` with the light theme) in report/ui-shots/.
  7   | import { test, expect, type Locator, type Page } from '../support/fixtures';
  8   | import type { ApiFn } from '../support/api';
  9   | import { mkdirSync } from 'node:fs';
  10  | import { join } from 'node:path';
  11  | 
  12  | test.use({ demoOptions: { cases: false } });
  13  | 
  14  | const SHOTS = join(__dirname, '..', 'report', 'ui-shots');
  15  | const VIEWPORTS = [{ width: 1440, height: 900 }, { width: 390, height: 844 }];
  16  | const SERIES = /\/api\/blackbox\/[^/]+\/series$/;
  17  | const STORE = 'unravis.bbCharts.';
  18  | const LONG_NAME = 'web-' + 'a'.repeat(59);
  19  | 
  20  | // ---------------------------------------------------------------- helpers
  21  | 
  22  | const tourOf = (page: Page) => page.locator('section.tour-pop[role="dialog"]');
  23  | const countOf = (tour: Locator) => tour.getByText(/^\d+ of \d+$/);
  24  | const charts = (page: Page) => page.getByRole('dialog', { name: /^Charts: / });
  25  | 
  26  | /** The Blackbox drawer; on a phone the header button is folded into the More menu. */
  27  | async function openDrawer(page: Page) {
  28  |   const drawer = page.getByRole('dialog', { name: 'Blackbox', exact: true });
  29  |   if (!(await drawer.isVisible())) {
  30  |     const button = page.getByRole('button', { name: 'Blackbox', exact: true });
  31  |     if (await button.isVisible()) await button.click();
  32  |     else {
  33  |       await page.getByRole('button', { name: /^More(?! detail)/ }).first().click();
  34  |       await page.getByRole('menuitem', { name: 'Blackbox', exact: true }).click();
  35  |     }
  36  |   }
  37  |   await expect(drawer.getByRole('list', { name: 'Blackbox', exact: true })).toBeVisible();
  38  |   return drawer;
  39  | }
  40  | 
  41  | async function openChartsDialog(page: Page, name: string) {
  42  |   const drawer = await openDrawer(page);
  43  |   await drawer.getByRole('listitem').filter({
  44  |     has: page.getByRole('button', { name: 'Open status: ' + name, exact: true })
  45  |   }).getByRole('button', { name: 'Open charts: ' + name, exact: true }).click();
  46  |   const box = page.getByRole('dialog', { name: 'Charts: ' + name, exact: true });
  47  |   await expect(box).toBeVisible();
  48  |   return box;
  49  | }
  50  | 
  51  | async function openCharts(page: Page, name = 'web-a') {
  52  |   const box = await openChartsDialog(page, name);
  53  |   await expect(box.locator('canvas').first()).toBeVisible();
  54  |   return box;
  55  | }
  56  | 
  57  | async function openHappened(page: Page, box: Locator) {
  58  |   await box.getByRole('button', { name: 'What happened', exact: true }).click();
  59  |   await expect(box.getByRole('heading', { name: 'Timeline of this time range' })).toBeVisible();
  60  | }
  61  | 
  62  | /** Charts open directly from the drawer, so one Escape returns to the recorder list. */
  63  | async function backToDrawer(page: Page) {
  64  |   await page.keyboard.press('Escape');
  65  |   await expect(charts(page)).toHaveCount(0);
  66  |   await expect(page.locator('dialog.pop[open]')).toHaveCount(0);
  67  |   await expect(page.getByRole('dialog', { name: 'Blackbox', exact: true })).toBeVisible();
  68  | }
  69  | 
  70  | /** What the page remembers about the tour: the saved first-reading time per server (null: not seen). */
  71  | const seenMap = (page: Page) => page.evaluate((prefix) => {
  72  |   const out: Record<string, string | null> = {};
  73  |   for (let i = 0; i < localStorage.length; i++) {
  74  |     const k = localStorage.key(i)!;
  75  |     if (!k.startsWith(prefix)) continue;
  76  |     try { out[k.slice(prefix.length)] = JSON.parse(localStorage.getItem(k) ?? '{}')?.tourSeen?.recordingStart ?? null; } catch { out[k.slice(prefix.length)] = null; }
  77  |   }
  78  |   return out;
  79  | }, STORE);
  80  | 
  81  | async function expectNoSideScroll(page: Page) {
  82  |   const wide = await page.evaluate(() => ({
  83  |     page: document.documentElement.scrollWidth - innerWidth,
  84  |     dialogs: [...document.querySelectorAll<HTMLElement>('dialog[open]')].map((d) => {
  85  |       // the widest descendant says what pushes the dialog wide
  86  |       let culprit = '';
  87  |       for (const el of d.querySelectorAll<HTMLElement>('*')) if (!culprit && el.getBoundingClientRect().right > d.getBoundingClientRect().right + 1 && el.offsetParent) culprit = el.tagName + '.' + el.className + ' ' + (el.textContent ?? '').slice(0, 40);
  88  |       return { by: d.scrollWidth - d.clientWidth, name: d.getAttribute('aria-label') ?? d.className, culprit };
  89  |     })
  90  |   }));
  91  |   expect(wide.page, 'sideways scroll on the page').toBeLessThanOrEqual(0);
  92  |   for (const d of wide.dialogs) expect(d.by, 'sideways scroll inside dialog ' + d.name + ' by ' + d.culprit).toBeLessThanOrEqual(1);
  93  | }
  94  | 
  95  | /** A full-page picture in the dark theme and in the light theme. The sideways-scroll check lives in UIT-TOUR-15 so one overflow does not hide the other checks. */
  96  | async function frame(page: Page, id: string, width: number) {
  97  |   mkdirSync(SHOTS, { recursive: true });
  98  |   const was = await page.evaluate(() => document.documentElement.getAttribute('data-theme'));
  99  |   const set = (t: string | null) => page.evaluate((v) => (v === null ? document.documentElement.removeAttribute('data-theme') : document.documentElement.setAttribute('data-theme', v)), t);
> 100 |   const endTransitions = () => page.evaluate(() => Promise.all(document.getAnimations().filter((a) => Number.isFinite(a.effect?.getComputedTiming().endTime ?? Infinity)).map((a) => a.finished.catch(() => undefined))));
      |                                     ^ Error: page.evaluate: Test timeout of 60000ms exceeded.
  101 |   try {
  102 |     await set('dark');
  103 |     await endTransitions();
  104 |     await page.screenshot({ path: join(SHOTS, id + '-' + width + '.png'), fullPage: true });
  105 |     await set('light');
  106 |     await endTransitions();
  107 |     await page.screenshot({ path: join(SHOTS, id + '-' + width + '-light.png'), fullPage: true });
  108 |   } finally {
  109 |     await set(was);
  110 |     // the theme flip starts colour transitions on the whole page: let them end before the test goes on
  111 |     await endTransitions();
  112 |   }
  113 | }
  114 | 
  115 | async function expectInside(page: Page, box: Locator) {
  116 |   const b = (await box.boundingBox())!;
  117 |   const vp = page.viewportSize()!;
  118 |   expect(b.x).toBeGreaterThanOrEqual(0);
  119 |   expect(b.y).toBeGreaterThanOrEqual(0);
  120 |   expect(b.x + b.width).toBeLessThanOrEqual(vp.width + 0.5);
  121 |   expect(b.y + b.height).toBeLessThanOrEqual(vp.height + 0.5);
  122 | }
  123 | 
  124 | /** The control has the keyboard focus and the focus is drawn (an outline or a ring). */
  125 | async function expectFocusDrawn(target: Locator) {
  126 |   await expect(target).toBeFocused();
  127 |   const drawn = await target.evaluate((el) => {
  128 |     const cs = getComputedStyle(el);
  129 |     return { visible: el.matches(':focus-visible'), line: cs.outlineStyle !== 'none' && parseFloat(cs.outlineWidth) > 0, ring: cs.boxShadow !== 'none' };
  130 |   });
  131 |   expect(drawn.visible, 'focus-visible').toBe(true);
  132 |   expect(drawn.line || drawn.ring, 'a focus outline or ring is drawn').toBe(true);
  133 | }
  134 | 
  135 | /** Tab (at most `max` times) until the control has the focus, then check the focus is drawn. */
  136 | async function tabTo(page: Page, target: Locator, max = 90) {
  137 |   for (let i = 0; i < max && !(await target.evaluate((el) => el === document.activeElement).catch(() => false)); i++) await page.keyboard.press('Tab');
  138 |   await expectFocusDrawn(target);
  139 | }
  140 | 
  141 | /**
  142 |  * Press Next and wait for the counter. In about one run in three the step 2 -> 3 click of the held-back tour is not acted on (the pop-up stays on
  143 |  * "2 of 3" with nothing in the console): the press is repeated once and the lost press is written into the report as an annotation (OPEN POINT).
  144 |  */
  145 | async function goNext(tour: Locator, counter: string) {
  146 |   const next = tour.getByRole('button', { name: 'Next', exact: true });
  147 |   await next.click();
  148 |   try {
  149 |     await expect(countOf(tour)).toHaveText(counter, { timeout: 3000 });
  150 |   } catch {
  151 |     test.info().annotations.push({ type: 'lost-next-press', description: 'Next did not advance to ' + counter + ' within 3 s; pressed again' });
  152 |     await next.click();
  153 |     await expect(countOf(tour)).toHaveText(counter);
  154 |   }
  155 | }
  156 | 
  157 | /** A key press that should move the counter to `counter`; repeated once, with an annotation, under the same rule as goNext. */
  158 | async function goKey(page: Page, tour: Locator, key: string, counter: string) {
  159 |   await page.keyboard.press(key);
  160 |   try {
  161 |     await expect(countOf(tour)).toHaveText(counter, { timeout: 3000 });
  162 |   } catch {
  163 |     test.info().annotations.push({ type: 'lost-next-press', description: key + ' did not advance to ' + counter + ' within 3 s; pressed again' });
  164 |     await page.keyboard.press(key);
  165 |     await expect(countOf(tour)).toHaveText(counter);
  166 |   }
  167 | }
  168 | 
  169 | /** One Next press on the long tour: wait until the counter has moved on by one (the same repeat-once rule as goNext). */
  170 | async function advance(tour: Locator) {
  171 |   const at = async () => Number((await countOf(tour).innerText()).split(' of ')[0]);
  172 |   const before = await at();
  173 |   const next = tour.getByRole('button', { name: 'Next', exact: true });
  174 |   await next.click();
  175 |   // a step on the long tour (it opens the panel, the status, the charts) can take a few seconds to show; it can also skip a step whose place is missing
  176 |   try {
  177 |     await expect.poll(at, { timeout: 8000 }).toBeGreaterThan(before);
  178 |   } catch {
  179 |     test.info().annotations.push({ type: 'lost-next-press', description: 'Next on step ' + before + ' did not advance within 8 s; pressed again' });
  180 |     await next.click();
  181 |     await expect.poll(at).toBeGreaterThan(before);
  182 |   }
  183 | }
  184 | 
  185 | /** MOCK helper: the real series answer for the same request, with `edit` applied. Installed before the charts open. */
  186 | async function mockSeries(page: Page, api: ApiFn, edit: (a: any) => void) {
  187 |   await page.route(SERIES, async (route) => {
  188 |     const answer = await api('POST', new URL(route.request().url()).pathname, route.request().postDataJSON());
  189 |     const a = answer.json;
  190 |     a.markers = a.markers ?? [];
  191 |     a.gaps = a.gaps ?? [];
  192 |     a.dumps = a.dumps ?? [];
  193 |     edit(a);
  194 |     await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(a) });
  195 |   });
  196 | }
  197 | 
  198 | const iso = (ms: number) => new Date(ms).toISOString();
  199 | /** Held-back and by-design notes: one reading held back twice for two reasons, and two parts read less often. */
  200 | function richNotes(a: any) {
```