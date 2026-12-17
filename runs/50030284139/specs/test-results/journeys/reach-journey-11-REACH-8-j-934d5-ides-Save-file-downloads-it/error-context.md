# Instructions

- Following Playwright test failed.
- Explain why, be concise, respect Playwright best practices.
- Provide a snippet of code with the fix, if possible.

# Test info

- Name: reach-journey-11.spec.ts >> REACH-8: journey 11, Export > Preview export shows what the file holds and hides > Save file downloads it
- Location: journeys/reach-journey-11.spec.ts:11:5

# Error details

```
Test timeout of 120000ms exceeded.
```

```
Error: page.waitForEvent: Test timeout of 120000ms exceeded.
=========================== logs ===========================
waiting for event "download"
============================================================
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
      - generic [ref=e14]:
        - generic "Demo data. Reference time 20 Oct 09:00:00 UTC" [ref=e15]: Demo data
        - 'button "Audit sources: 2 sources" [ref=e16] [cursor=pointer]':
          - generic [ref=e18]: 2 sources
      - generic [ref=e19]:
        - 'button "More: a panel is open" [ref=e21] [cursor=pointer]':
          - generic [ref=e26]: More
        - generic "Every time on screen, and every time you type, is in this zone" [ref=e27]:
          - combobox "Show and type times in" [ref=e28]:
            - option "London"
            - option "Dublin"
            - option "UTC" [selected]
            - option "India"
            - option "Australia (Sydney)"
            - option "Dubai"
            - option "New York"
            - option "This computer (UTC)"
        - 'button "Theme: auto. Change theme" [ref=e29] [cursor=pointer]'
  - region "Scope" [ref=e33]:
    - generic [ref=e34]:
      - region "Comparison settings" [ref=e35]:
        - generic [ref=e36]:
          - group "Quick ranges" [ref=e37]:
            - generic [ref=e38]:
              - text: Range
              - button "What does Time window mean?" [ref=e40] [cursor=pointer]:
                - generic [aria-hidden] [ref=e41]: "?"
            - button "Last 15 min" [pressed] [ref=e42] [cursor=pointer]
            - button "Last hour" [ref=e43] [cursor=pointer]
            - button "Last 4 hours" [ref=e44] [cursor=pointer]
            - button "Last 24 hours" [ref=e45] [cursor=pointer]
            - button "Last 7 days" [ref=e46] [cursor=pointer]
          - group "Request type" [ref=e47]:
            - generic [ref=e48]:
              - text: Type
              - button "What does Synchronous mean?" [ref=e50] [cursor=pointer]:
                - generic [aria-hidden] [ref=e51]: "?"
            - generic [ref=e52]:
              - button "All" [ref=e53] [cursor=pointer]
              - button "Sync" [pressed] [ref=e54] [cursor=pointer]
              - button "Async" [ref=e55] [cursor=pointer]
              - button "Hangfire" [ref=e56] [cursor=pointer]
              - button "HTTP" [ref=e57] [cursor=pointer]
      - group [ref=e58]:
        - generic "More filters" [ref=e59] [cursor=pointer]
      - generic [ref=e60]:
        - status
        - button "Run analysis" [ref=e61] [cursor=pointer]
  - button "Close export" [ref=e62]
  - dialog [ref=e63]:
    - generic [ref=e64]:
      - generic [ref=e65]:
        - heading "Export evidence" [level=2] [ref=e66]
        - paragraph [ref=e67]: Build a file of the findings in this window. You see everything in it before anything is saved.
      - button "Close export" [ref=e68] [cursor=pointer]: ×
    - paragraph [ref=e70]:
      - text: The file holds this window's findings, plus your labels and theories if you tick them.
      - button "Explain in simple words" [ref=e71] [cursor=pointer]: "?"
    - region "Window" [ref=e72]:
      - generic [ref=e73]:
        - generic [ref=e74]:
          - term [ref=e75]: Sources
          - definition [ref=e76]: Demo West / demo.audit, Demo East / demo.audit
        - generic [ref=e77]:
          - term [ref=e78]: From
          - definition [ref=e79]: 20 Oct 08:45:00 UTC
        - generic [ref=e80]:
          - term [ref=e81]: To
          - definition [ref=e82]: 20 Oct 09:00:00 UTC
        - generic [ref=e83]:
          - term [ref=e84]: Time zone
          - definition [ref=e85]: UTC
    - group "Options" [ref=e86]:
      - generic [ref=e88]:
        - checkbox "Include user pseudonyms What does Pseudonym mean?" [ref=e89]
        - generic [ref=e90]:
          - text: Include user pseudonyms
          - button "What does Pseudonym mean?" [ref=e92] [cursor=pointer]:
            - generic [aria-hidden] [ref=e93]: "?"
      - paragraph [ref=e94]: "Adds labels such as user-3fa91c2e in place of user ids. A label holds only within this file: each preview uses a new key, and the key is never saved."
      - generic [ref=e95]:
        - checkbox "Include my theories" [ref=e96]
        - generic [ref=e97]: Include my theories
      - paragraph [ref=e98]: Adds your theory text, state and evidence references. Nothing else from the ledger is added.
    - generic [ref=e99]:
      - button "Preview again" [ref=e100] [cursor=pointer]
      - button "Cancel" [ref=e101] [cursor=pointer]
    - generic [ref=e102]:
      - paragraph [ref=e103]: No findings in this window, so there is nothing to export.
      - region "What is hidden" [ref=e104]:
        - generic [ref=e105]:
          - heading "What is hidden" [level=3] [ref=e106]
          - button "What does Thin cell mean?" [ref=e108] [cursor=pointer]:
            - generic [aria-hidden] [ref=e109]: "?"
        - list [ref=e110]:
          - listitem [ref=e111]: "Left out by default: request and response payloads, raw URLs, query text, IP addresses, user agents, raw user IDs and source ids. Sources are named by a human label only."
          - listitem [ref=e112]: Every count below 20 is shown as "<20", including counts inside headlines and known gaps. A finding with a count below 20 is marked low n.
          - listitem [ref=e113]: No user pseudonyms are included.
          - listitem [ref=e114]: The theory ledger is not included.
          - listitem [ref=e115]: The key that makes pseudonyms is not in this file.
          - listitem [ref=e116]: bodySha256 is the SHA-256 of this file's bytes with the bodySha256 value set to an empty string, so it covers the manifest and the body.
      - region "Manifest" [ref=e117]:
        - heading "Manifest" [level=3] [ref=e118]
        - generic [ref=e120]:
          - term [ref=e121]: Manifest and body SHA-256
          - definition [ref=e122]:
            - code [ref=e123]: 3826817bca53426179081552f839f117a42d140ba83a1ea4905635e8452f1a77
        - group [ref=e124]:
          - generic "Show the file content" [ref=e125] [cursor=pointer]
  - main [ref=e127]:
    - generic [ref=e128]:
      - region "Zoom" [ref=e129]:
        - heading "Zoom" [level=2] [ref=e130]
        - generic [ref=e131]:
          - navigation "Zoom steps" [ref=e133]:
            - list [ref=e134]:
              - listitem [ref=e135]: 15 minutes
          - generic [ref=e136]:
            - button "Back" [disabled] [ref=e137]
            - button "Zoom in" [ref=e138] [cursor=pointer]
            - button "Zoom out" [disabled] [ref=e139]
            - button "Reset" [disabled] [ref=e140]
        - paragraph [ref=e142]:
          - strong [ref=e143]: Whole period
          - text: "Showing 20 Oct 08:45 to 09:00 UTC. Interval: 10 seconds (automatic)."
        - generic [ref=e144]:
          - paragraph [ref=e146]:
            - text: The strip under the chart shows the whole period, and the highlighted part is what you are looking at.
            - button "Explain in simple words" [ref=e147] [cursor=pointer]: "?"
          - generic [ref=e148]:
            - button "Earlier" [disabled] [ref=e149]
            - group "Zoomed to 20 Oct 08:45 to 09:00 UTC of 15 minutes." [ref=e150] [cursor=pointer]:
              - slider "Start of the zoomed window" [ref=e243]
              - slider "End of the zoomed window" [ref=e244]
            - button "Later" [disabled] [ref=e245]
        - paragraph [ref=e246]:
          - text: Drag across a chart to zoom in.
          - button "More about zooming" [ref=e247] [cursor=pointer]: "?"
        - status [ref=e248]: Showing 20 Oct 08:45 to 09:00 UTC.
      - generic [ref=e250]:
        - region "Pulse" [ref=e251]:
          - paragraph [ref=e253]:
            - text: Five headline figures and one timeline give the quick picture of the period.
            - button "Explain in simple words" [ref=e254] [cursor=pointer]: "?"
          - heading "Key figures" [level=2] [ref=e255]
          - generic [ref=e256]:
            - button "Requests 508 in the selected period" [ref=e257] [cursor=pointer]:
              - generic [ref=e258]: Requests
              - generic [ref=e259]: "508"
              - generic [ref=e260]: in the selected period
              - generic [aria-hidden] [ref=e261]: Where is it? ›
            - button "Completion 98.4% 500 completed" [ref=e262] [cursor=pointer]:
              - generic [ref=e263]: Completion
              - generic [ref=e264]: 98.4%
              - generic [ref=e265]: 500 completed
              - generic [aria-hidden] [ref=e266]: Where is it? ›
            - button "Observed P95 256 ms 5.0x the earlier period Observed API time (AuditCreateTime + ApiTime)" [ref=e267] [cursor=pointer]:
              - generic [ref=e268]: Observed P95
              - generic [ref=e269]: 256 ms
              - generic [ref=e270]: 5.0x the earlier period
              - generic [ref=e271]: Observed API time (AuditCreateTime + ApiTime)
              - generic [aria-hidden] [ref=e272]: Where is it? ›
            - button "4xx 0 0.0% of requests" [ref=e273] [cursor=pointer]:
              - generic [ref=e274]: 4xx
              - generic [ref=e275]: "0"
              - generic [ref=e276]: 0.0% of requests
              - generic [aria-hidden] [ref=e277]: Where is it? ›
            - button "5xx 0 0.0% of requests" [ref=e278] [cursor=pointer]:
              - generic [ref=e279]: 5xx
              - generic [ref=e280]: "0"
              - generic [ref=e281]: 0.0% of requests
              - generic [aria-hidden] [ref=e282]: Where is it? ›
          - status [ref=e283]: P95 is about 5 times what it was in the previous 15 minutes. The biggest rise is in Payroll.Run. Open "Where is it?" to see which operations changed most.
          - generic [ref=e284]:
            - paragraph [ref=e285]:
              - text: 6 of 506 requests (1.2%) had no final result on 20 Oct, 08:45–09:00 UTC. Of these, 6 had no recorded finish. Of all 508 requests, 2 had a timing that could not be used, so they are left out of the 506 above.
              - button "What does Incomplete request mean?" [ref=e287] [cursor=pointer]:
                - generic [aria-hidden] [ref=e288]: "?"
            - button "More detail" [ref=e289] [cursor=pointer]
          - region "Requests over time" [ref=e290]:
            - generic [ref=e291]:
              - heading "Requests over time Times in UTC" [level=2] [ref=e292]
              - generic [ref=e293]:
                - generic [ref=e294]: Requests per interval
                - generic [ref=e296]:
                  - text: P95 · Observed API time (AuditCreateTime + ApiTime)
                  - button "What does P95 mean?" [ref=e299] [cursor=pointer]:
                    - generic [aria-hidden] [ref=e300]: "?"
                - generic [ref=e301]: No timed requests between
                - generic [ref=e303]: Slowest request in the interval
            - paragraph [ref=e306]:
              - text: Bars count the requests in each interval, and with one request type chosen a line shows how slow the slower ones were.
              - button "Explain in simple words" [ref=e307] [cursor=pointer]: "?"
            - 'img "Requests per interval with the 95th percentile and the slowest request of each interval, in UTC. Left axis: requests per interval, whole requests. Right axis: response time in milliseconds (the P95 line and the slowest request of each interval). Bottom axis: time, in UTC." [ref=e309]'
        - generic [ref=e312]:
          - button "Where is it?" [ref=e313] [cursor=pointer]
          - button "All operations" [ref=e314] [cursor=pointer]
          - button "Add files" [ref=e315] [cursor=pointer]
          - paragraph [ref=e316]: Tap a figure, or open the ranked list of operations. Add files to bring in SQL, Redis, IIS or server logs for the same period.
        - region "Daily and hourly view" [ref=e317]:
          - button "Daily and hourly view ▸" [ref=e319] [cursor=pointer]
      - status [ref=e320]:
        - text: Changes stay in this tab until it closes.
        - button "Reset investigation" [ref=e321] [cursor=pointer]
```

# Test source

```ts
  1  | // REACH-8, journey 11 of docs/prototypes/REAL-BUILD-JOURNEYS.md: "Give my manager a report of what I found."
  2  | // Expected clicks (journeys file): Home > More > Export > preview > confirm.
  3  | // Clicks as built (web/src, 2026-12-17): Home > Open case > Open the analysis > Run analysis > More > Export > Preview export > Save file.
  4  | // Export is in the More menu only while a case is being worked in.
  5  | import { test, expect } from '../support/fixtures';
  6  | import { startAtHome, openCaseFromHome, fromMore } from '../support/journeys';
  7  | 
  8  | // A case with an imported audit file, so the analysis has findings to export (the tracing case holds lanes only, and an export of no findings has no Save file).
  9  | const CASE = 'Checkout slowdown, 17 October';
  10 | 
  11 | test('REACH-8: journey 11, Export > Preview export shows what the file holds and hides > Save file downloads it', async ({ page }) => {
  12 |   test.setTimeout(120_000);
  13 |   await startAtHome(page);
  14 |   await openCaseFromHome(page, CASE);
  15 |   await page.getByRole('button', { name: 'Open the analysis' }).click();
  16 |   const run = page.getByRole('button', { name: 'Run analysis' });
  17 |   await expect(run).toBeEnabled();
  18 |   const analysed = page.waitForResponse((r) => r.url().includes('/api/analyze'));
  19 |   await run.click();
  20 |   await analysed;
  21 | 
  22 |   await fromMore(page, 'Export');
  23 |   const drawer = page.getByRole('dialog', { name: 'Export evidence' });
  24 |   await expect(drawer).toBeVisible();
  25 |   await drawer.getByRole('button', { name: 'Preview export' }).click();
  26 |   // What it contains and what it leaves out, before anything is saved.
  27 |   await expect(drawer.getByRole('heading', { name: 'What is hidden' })).toBeVisible({ timeout: 60_000 });
  28 |   await expect(drawer.getByRole('heading', { name: 'Manifest' })).toBeVisible();
  29 | 
> 30 |   const download = page.waitForEvent('download');
     |                         ^ Error: page.waitForEvent: Test timeout of 120000ms exceeded.
  31 |   await drawer.getByRole('button', { name: 'Save file', exact: true }).click();
  32 |   const file = await download;
  33 |   expect(file.suggestedFilename()).not.toBe('');
  34 |   await expect(drawer.getByText("Download started. Check your browser's downloads.")).toBeVisible();
  35 |   await expect(drawer.getByText('File name')).toBeVisible();
  36 | });
  37 | 
```