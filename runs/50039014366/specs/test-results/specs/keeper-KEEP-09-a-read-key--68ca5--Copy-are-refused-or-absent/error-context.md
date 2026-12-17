# Instructions

- Following Playwright test failed.
- Explain why, be concise, respect Playwright best practices.
- Provide a snippet of code with the fix, if possible.

# Test info

- Name: keeper.spec.ts >> KEEP-09: a read key held by the keeper is never shown, and Show and Copy are refused or absent
- Location: specs/keeper.spec.ts:95:5

# Error details

```
Error: the key must not reach the page while the keeper holds it

expect(received).toBe(expected) // Object.is equality

Expected: false
Received: true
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
      - button "All cases" [ref=e14] [cursor=pointer]
      - button "Patterns" [ref=e15] [cursor=pointer]
      - button "Ledger" [ref=e16] [cursor=pointer]
      - button "Export" [ref=e17] [cursor=pointer]
      - button "Add files" [ref=e18] [cursor=pointer]
    - generic [ref=e19]:
      - generic [ref=e20]:
        - generic "Demo data. Reference time 20 Oct 09:00:00 UTC" [ref=e21]: Demo data
        - generic [ref=e22]:
          - text: Data reference time
          - time [ref=e23]: 20 Oct 09:00:00 UTC
        - 'button "Audit sources: 2 sources" [ref=e24] [cursor=pointer]':
          - generic [ref=e26]: 2 sources
      - generic [ref=e27]:
        - generic [ref=e28] [cursor=pointer]:
          - checkbox "Explain simply" [ref=e29]
          - generic [ref=e30]: Explain simply
        - button "Blackbox" [expanded] [ref=e31] [cursor=pointer]
        - button "Servers" [ref=e32] [cursor=pointer]
        - button "AI access" [ref=e33] [cursor=pointer]
        - button "Glossary" [ref=e34] [cursor=pointer]
        - generic "Every time on screen, and every time you type, is in this zone" [ref=e35]:
          - generic [ref=e36]: Times in
          - combobox "Show and type times in" [ref=e37]:
            - option "London"
            - option "Dublin"
            - option "UTC" [selected]
            - option "India"
            - option "Australia (Sydney)"
            - option "Dubai"
            - option "New York"
            - option "This computer (UTC)"
        - 'button "Theme: auto. Change theme" [ref=e38] [cursor=pointer]'
  - region "Scope" [ref=e42]:
    - generic [ref=e43]:
      - region "Comparison settings" [ref=e44]:
        - generic [ref=e45]:
          - group "Quick ranges" [ref=e46]:
            - generic [ref=e47]:
              - text: Range
              - button "What does Time window mean?" [ref=e49] [cursor=pointer]:
                - generic [aria-hidden] [ref=e50]: "?"
            - button "Last 15 min" [pressed] [ref=e51] [cursor=pointer]
            - button "Last hour" [ref=e52] [cursor=pointer]
            - button "Last 4 hours" [ref=e53] [cursor=pointer]
            - button "Last 24 hours" [ref=e54] [cursor=pointer]
            - button "Last 7 days" [ref=e55] [cursor=pointer]
          - group "Request type" [ref=e56]:
            - generic [ref=e57]:
              - text: Type
              - button "What does Synchronous mean?" [ref=e59] [cursor=pointer]:
                - generic [aria-hidden] [ref=e60]: "?"
            - generic [ref=e61]:
              - button "All" [ref=e62] [cursor=pointer]
              - button "Sync" [pressed] [ref=e63] [cursor=pointer]
              - button "Async" [ref=e64] [cursor=pointer]
              - button "Hangfire" [ref=e65] [cursor=pointer]
              - button "HTTP" [ref=e66] [cursor=pointer]
      - group [ref=e67]:
        - generic "More filters" [ref=e68] [cursor=pointer]
      - generic [ref=e69]:
        - status
        - button "Run analysis" [ref=e70] [cursor=pointer]
  - button "Close the Blackbox panel" [ref=e71]
  - dialog [ref=e72]:
    - generic [ref=e73]:
      - generic [ref=e74]:
        - heading "Blackbox" [level=2] [ref=e75]
        - paragraph [ref=e76]: A recorder you place on a server. It is not part of any case.
      - button "Close the Blackbox panel" [ref=e77] [cursor=pointer]: ×
    - generic [ref=e78]:
      - generic [ref=e79]: In a nutshell Think of the black box in an aeroplane. It records quietly all the time. When something goes wrong, you open the recording and look. Unravis reads what it has recorded. It never changes your server.
      - generic [ref=e80]:
        - button "Place a Blackbox" [ref=e81] [cursor=pointer]
        - button "Scan this PC" [ref=e82] [cursor=pointer]
        - button "Add one by folder, share or address" [ref=e83] [cursor=pointer]
        - button "Start the tutorial" [ref=e84] [cursor=pointer]
      - paragraph [ref=e85]: Unravis reads your servers. It never changes them. On this PC it can start, stop, change or remove its own Blackbox, and Windows asks you first.
      - paragraph [ref=e86]: A recorder is the small program that watches a server's databases.
      - list "Blackbox" [ref=e87]:
        - listitem [ref=e88]:
          - generic [ref=e89]:
            - strong [ref=e90]: web-a
            - generic [ref=e91]: this PC
            - generic [ref=e92]: Nothing needs you
            - generic [ref=e96]: Recording
          - paragraph [ref=e100]: Last reading 20 Oct, 08:59. 1.3 MB of 5 GB used.
          - generic [ref=e102]:
            - 'button "Open status: web-a" [ref=e103] [cursor=pointer]': Open status
            - 'button "Open charts: web-a" [ref=e104] [cursor=pointer]': Open charts
          - group [ref=e108]:
            - generic "More about this recorder" [ref=e109] [cursor=pointer]
            - generic [ref=e110]:
              - paragraph [ref=e111]:
                - text: Running
                - strong [ref=e112]: Ready
                - text: Recording every 15 seconds.
              - paragraph [ref=e113]: Checked 11:15 UTC.
              - generic [ref=e114]:
                - generic [ref=e115]:
                  - term [ref=e116]: Reached by
                  - definition [ref=e117]: "Address and port: http://127.0.0.1:7788"
                - generic [ref=e118]:
                  - term [ref=e119]: Last sample
                  - definition [ref=e120]: 58 days ago (2026-10-20 08:59 UTC)
                - generic [ref=e121]:
                  - term [ref=e122]: Samples every
                  - definition [ref=e123]: Recording every 15 seconds
                - generic [ref=e124]:
                  - term [ref=e125]: Recorded
                  - definition [ref=e126]: 4 files and 954 samples
                - generic [ref=e127]:
                  - term [ref=e128]: Gaps
                  - definition [ref=e129]: 1 gap of 105 seconds. This is a warning only. Missing minutes are never counted as zero
                - generic [ref=e130]:
                  - term [ref=e131]: Recordings drive free
                  - definition [ref=e132]: 62%
                - generic [ref=e133]:
                  - term [ref=e134]: Host
                  - definition [ref=e135]: WEB-A, Version 0.9.0
              - paragraph [ref=e136]: A gap is a stretch of time with no readings. A case never counts the missing minutes as zero. A gap of 2 minutes or less only warns. For a longer gap, the case says "Cannot test yet" for its minutes. A gap in the past needs no fix. Check the service only if the last sample is old or gaps keep growing.
              - paragraph [ref=e137]: A read key is saved on this PC. Unravis made the read key and sealed it on this PC. It shows only when you press Show or Copy, and never goes in a case file.
              - paragraph [ref=e138]: Nothing to do. It is recording.
              - paragraph [ref=e140]:
                - strong [ref=e141]: Why you see this.
                - text: This Blackbox runs on this PC, so Unravis can control it. You can start, stop and set it up here.
                - button "See the rule table" [ref=e142] [cursor=pointer]
              - paragraph [ref=e143]:
                - generic [ref=e144]: "Connection marks:"
                - generic [ref=e145]: ✓ passed
                - generic [ref=e146]: ✕ failed
                - generic [ref=e147]: ○ not checked yet
                - generic [ref=e148]: – not set up
              - group "Connections:" [ref=e149]:
                - generic [aria-hidden] [ref=e150]: "Connections:"
                - 'button "SQL Server: not set up. Open connections of web-a" [ref=e151] [cursor=pointer]':
                  - generic [aria-hidden] [ref=e152]: –
                  - text: SQL
                - 'button "Redis: not checked yet. Open connections of web-a" [ref=e153] [cursor=pointer]':
                  - generic [aria-hidden] [ref=e154]: ○
                  - text: Redis
                - 'button "MongoDB: not checked yet. Open connections of web-a" [ref=e155] [cursor=pointer]':
                  - generic [aria-hidden] [ref=e156]: ○
                  - text: MongoDB
              - region [ref=e157]:
                - generic [ref=e158]:
                  - heading "Connections" [level=3] [ref=e159]
                  - button "Check all three" [ref=e160] [cursor=pointer]
                - paragraph [ref=e161]: Check connection tests the sign-in to each database. It only reads and never changes the server. Nothing is checked on its own.
                - group [ref=e162]:
                  - generic "Words used here" [ref=e163] [cursor=pointer]
                - generic [ref=e164]:
                  - generic [ref=e165]:
                    - generic [ref=e167]:
                      - generic [ref=e168]: SQL Server
                      - generic [ref=e169]:
                        - generic [aria-hidden] [ref=e170]: –
                        - text: Not set up
                    - generic [ref=e171]:
                      - paragraph [ref=e172]: This database is not set up yet, so there is nothing to check.
                      - paragraph [ref=e173]:
                        - generic [ref=e174]: "Fix:"
                        - generic [ref=e175]: Add the connection details first.
                      - generic [ref=e176]:
                        - button "Set it up" [ref=e177] [cursor=pointer]
                        - button "What was checked" [ref=e178] [cursor=pointer]
                  - generic [ref=e179]:
                    - generic [ref=e180]:
                      - generic [ref=e181]:
                        - generic [ref=e182]: Redis
                        - generic [ref=e183]:
                          - generic [aria-hidden] [ref=e184]: ○
                          - text: Not checked yet
                      - generic [ref=e185]: Server 127.0.0.1, port 6379
                    - 'button "Check connection: Redis" [ref=e187] [cursor=pointer]': Check connection
                  - generic [ref=e188]:
                    - generic [ref=e189]:
                      - generic [ref=e190]:
                        - generic [ref=e191]: MongoDB
                        - generic [ref=e192]:
                          - generic [aria-hidden] [ref=e193]: ○
                          - text: Not checked yet
                      - generic [ref=e194]: The recorder's own saved MongoDB login
                    - 'button "Check connection: MongoDB" [ref=e196] [cursor=pointer]': Check connection
              - generic [ref=e197]:
                - paragraph [ref=e198]:
                  - strong [ref=e199]: SQL Server
                  - text: "Off"
                - paragraph [ref=e200]: The SQL service is not set up on this PC. Collect SQL data below turns it on.
                - button "Change SQL Server" [ref=e201] [cursor=pointer]: Change
              - generic [ref=e202]:
                - paragraph [ref=e203]:
                  - strong [ref=e204]: Redis
                  - text: Recording
                - paragraph [ref=e205]: Port 6379, Standard set · Last good read 2026-10-20 08:59 UTC
                - paragraph [ref=e206]: Redis is being recorded.
                - button "Manage" [ref=e207] [cursor=pointer]
                - button "Change Redis" [ref=e208] [cursor=pointer]: Change
              - generic [ref=e209]:
                - paragraph [ref=e210]:
                  - strong [ref=e211]: MongoDB
                  - text: Recording
                - paragraph [ref=e212]: Last good read 2026-10-20 08:59 UTC
                - paragraph [ref=e213]: MongoDB is being recorded.
                - button "Manage" [ref=e214] [cursor=pointer]
              - paragraph [ref=e215]: 1.3 MB used of 5 GB · Recording since 2026-10-20 05:00 UTC · Kept for 14 days
              - paragraph [ref=e216]:
                - strong [ref=e217]: Sites and programs
                - text: Nothing is picked for per-site detail. The whole server is recorded together.
              - paragraph [ref=e218]: Windows asks for administrator approval for service changes. If you choose No in that prompt, nothing changes.
              - generic [ref=e219]:
                - button "Apply settings" [ref=e220] [cursor=pointer]
                - button "Snapshot now" [ref=e221] [cursor=pointer]
                - button "Check again" [ref=e222] [cursor=pointer]
                - button "Collect SQL data" [ref=e223] [cursor=pointer]
                - button "Read key" [ref=e224] [cursor=pointer]
                - button "Remove" [ref=e225] [cursor=pointer]
                - button "Use in a case" [ref=e226] [cursor=pointer]
                - 'button "Step 9: Host and network" [ref=e227] [cursor=pointer]'
                - button "Diagnostics" [ref=e228] [cursor=pointer]
                - button "Start the tutorial" [ref=e229] [cursor=pointer]
        - listitem [ref=e230]:
          - generic [ref=e231]:
            - strong [ref=e232]: web-b
            - generic [ref=e233]: another server
            - generic [ref=e234]: View only
            - generic [ref=e235]: Nothing needs you
            - generic [ref=e239]: Recording
          - paragraph [ref=e243]: Last reading 20 Oct, 08:58.
          - generic [ref=e245]:
            - 'button "Open status: web-b" [ref=e246] [cursor=pointer]': Open status
            - 'button "Open charts: web-b" [ref=e247] [cursor=pointer]': Open charts
          - group [ref=e251]:
            - generic "More about this recorder" [ref=e252] [cursor=pointer]
        - listitem [ref=e253]:
          - generic [ref=e254]:
            - strong [ref=e255]: web-old
            - generic [ref=e256]: another server
            - generic [ref=e257]: View only
            - generic [ref=e258]: Recorder stopped
          - paragraph [ref=e261]: Recording is stopped. Nothing was deleted.
          - generic [ref=e262]:
            - generic [ref=e263]:
              - 'button "Open status: web-old" [ref=e264] [cursor=pointer]': Open status
              - 'button "Open charts: web-old" [disabled] [ref=e265]': Open charts
            - paragraph [ref=e269]: Charts appear after the first reading, within about 15 s.
          - group [ref=e270]:
            - generic "More about this recorder" [ref=e271] [cursor=pointer]
        - listitem [ref=e272]:
          - generic [ref=e273]:
            - strong [ref=e274]: web-c
            - generic [ref=e275]: another server
            - generic [ref=e276]: View only
            - generic [ref=e277]: Disk space needs you
            - generic [ref=e280]: Recording
          - paragraph [ref=e284]: Last reading 20 Oct, 08:59. 459 KB of 5 GB used.
          - generic [ref=e286]:
            - 'button "Open status: web-c" [ref=e287] [cursor=pointer]': Open status
            - 'button "Open charts: web-c" [ref=e288] [cursor=pointer]': Open charts
          - group [ref=e292]:
            - generic "More about this recorder" [ref=e293] [cursor=pointer]
        - listitem [ref=e294]:
          - generic [ref=e295]:
            - strong [ref=e296]: web-d
            - generic [ref=e297]: another server
            - generic [ref=e298]: View only
            - generic [ref=e299]: Nothing needs you
            - generic [ref=e303]: Recording
          - paragraph [ref=e307]: Last reading 20 Oct, 08:59. 459 KB of 5 GB used.
          - generic [ref=e309]:
            - 'button "Open status: web-d" [ref=e310] [cursor=pointer]': Open status
            - 'button "Open charts: web-d" [ref=e311] [cursor=pointer]': Open charts
          - group [ref=e315]:
            - generic "More about this recorder" [ref=e316] [cursor=pointer]
        - listitem [ref=e317]:
          - generic [ref=e318]:
            - strong [ref=e319]: web-e
            - generic [ref=e320]: another server
            - generic [ref=e321]: View only
            - generic [ref=e322]: Recorder stopped
          - paragraph [ref=e325]: Nothing answered at http://web-e:7788. The server may be off, or the port is blocked.
          - generic [ref=e326]:
            - generic [ref=e327]:
              - 'button "Open status: web-e" [ref=e328] [cursor=pointer]': Open status
              - 'button "Open charts: web-e" [disabled] [ref=e329]': Open charts
            - paragraph [ref=e333]: Charts appear after the first reading.
          - group [ref=e334]:
            - generic "More about this recorder" [ref=e335] [cursor=pointer]
        - listitem [ref=e336]:
          - generic [ref=e337]:
            - strong [ref=e338]: web-f
            - generic [ref=e339]: another server
            - generic [ref=e340]: View only
            - generic [ref=e341]: Recorder stopped
          - paragraph [ref=e344]: 1 recording file could not be read to the end. What was read is used; the rest counts as a gap, never as zero.
          - generic [ref=e346]:
            - 'button "Open status: web-f" [ref=e347] [cursor=pointer]': Open status
            - 'button "Open charts: web-f" [ref=e348] [cursor=pointer]': Open charts
          - group [ref=e352]:
            - generic "More about this recorder" [ref=e353] [cursor=pointer]
        - listitem [ref=e354]:
          - generic [ref=e355]:
            - strong [ref=e356]: web-g
            - generic [ref=e357]: this PC
            - generic [ref=e358]: Recorder stopped
          - paragraph [ref=e361]: No Blackbox has been placed on this PC yet. Place one to record the host while a slowdown happens.
          - generic [ref=e362]:
            - generic [ref=e363]:
              - 'button "Open status: web-g" [ref=e364] [cursor=pointer]': Open status
              - 'button "Open charts: web-g" [disabled] [ref=e365]': Open charts
            - paragraph [ref=e369]: Charts appear after the first reading.
          - group [ref=e370]:
            - generic "More about this recorder" [ref=e371] [cursor=pointer]
        - listitem [ref=e372]:
          - generic [ref=e373]:
            - strong [ref=e374]: old-box
            - generic [ref=e375]: another server
            - generic [ref=e376]: View only
            - generic [ref=e377]: Recorder stopped
          - paragraph [ref=e380]: There is no Blackbox at E:\OldBox.
          - generic [ref=e381]:
            - generic [ref=e382]:
              - 'button "Open status: old-box" [ref=e383] [cursor=pointer]': Open status
              - 'button "Open charts: old-box" [disabled] [ref=e384]': Open charts
            - paragraph [ref=e388]: Charts appear after the first reading.
          - group [ref=e389]:
            - generic "More about this recorder" [ref=e390] [cursor=pointer]
      - dialog [ref=e391]:
        - generic [ref=e392]:
          - generic [ref=e393]:
            - button "Close this Blackbox" [ref=e394] [cursor=pointer]: ×
            - heading "web-a Running this PC" [level=2] [ref=e397]:
              - text: web-a
              - generic [ref=e398]: Running
              - generic [ref=e399]: this PC
            - region "Read key" [ref=e402]:
              - heading "Read key" [level=3] [ref=e403]
              - paragraph [ref=e404]:
                - code [ref=e405]: ubk-demo-a-NOT-A-REAL-KEY
              - paragraph [ref=e406]: Shown here only for a Blackbox that is on this PC.
              - generic [ref=e407]:
                - button "Hide" [active] [ref=e408] [cursor=pointer]
                - button "Copy" [ref=e409] [cursor=pointer]
              - status [ref=e410]: Read key shown.
            - button "Close" [ref=e412] [cursor=pointer]
          - status [ref=e413]
  - main [ref=e414]:
    - generic [ref=e415]:
      - region "Zoom" [ref=e416]:
        - heading "Zoom" [level=2] [ref=e417]
        - generic [ref=e418]:
          - navigation "Zoom steps" [ref=e420]:
            - list [ref=e421]:
              - listitem [ref=e422]: 15 minutes
          - generic [ref=e423]:
            - button "Back" [disabled] [ref=e424]
            - button "Zoom in" [ref=e425] [cursor=pointer]
            - button "Zoom out" [disabled] [ref=e426]
            - button "Reset" [disabled] [ref=e427]
        - paragraph [ref=e429]:
          - strong [ref=e430]: Whole period
          - text: "Showing 20 Oct 08:45 to 09:00 UTC. Interval: 10 seconds (automatic)."
        - generic [ref=e431]:
          - paragraph [ref=e433]:
            - text: The strip under the chart shows the whole period, and the highlighted part is what you are looking at.
            - button "Explain in simple words" [ref=e434] [cursor=pointer]: "?"
          - generic [ref=e435]:
            - button "Earlier" [disabled] [ref=e436]
            - group "Zoomed to 20 Oct 08:45 to 09:00 UTC of 15 minutes." [ref=e437] [cursor=pointer]:
              - slider "Start of the zoomed window" [ref=e530]
              - slider "End of the zoomed window" [ref=e531]
            - button "Later" [disabled] [ref=e532]
        - paragraph [ref=e533]:
          - text: Drag across a chart to zoom in.
          - button "More about zooming" [ref=e534] [cursor=pointer]: "?"
        - status [ref=e535]: Showing 20 Oct 08:45 to 09:00 UTC.
      - generic [ref=e537]:
        - region "Pulse" [ref=e538]:
          - paragraph [ref=e540]:
            - text: Five headline figures and one timeline give the quick picture of the period.
            - button "Explain in simple words" [ref=e541] [cursor=pointer]: "?"
          - heading "Key figures" [level=2] [ref=e542]
          - generic [ref=e543]:
            - button "Requests 508 in the selected period" [ref=e544] [cursor=pointer]:
              - generic [ref=e545]: Requests
              - generic [ref=e546]: "508"
              - generic [ref=e547]: in the selected period
              - generic [aria-hidden] [ref=e548]: Where is it? ›
            - button "Completion 98.4% 500 completed" [ref=e549] [cursor=pointer]:
              - generic [ref=e550]: Completion
              - generic [ref=e551]: 98.4%
              - generic [ref=e552]: 500 completed
              - generic [aria-hidden] [ref=e553]: Where is it? ›
            - button "Observed P95 256 ms 5.0x the earlier period Observed API time (AuditCreateTime + ApiTime)" [ref=e554] [cursor=pointer]:
              - generic [ref=e555]: Observed P95
              - generic [ref=e556]: 256 ms
              - generic [ref=e557]: 5.0x the earlier period
              - generic [ref=e558]: Observed API time (AuditCreateTime + ApiTime)
              - generic [aria-hidden] [ref=e559]: Where is it? ›
            - button "4xx 0 0.0% of requests" [ref=e560] [cursor=pointer]:
              - generic [ref=e561]: 4xx
              - generic [ref=e562]: "0"
              - generic [ref=e563]: 0.0% of requests
              - generic [aria-hidden] [ref=e564]: Where is it? ›
            - button "5xx 0 0.0% of requests" [ref=e565] [cursor=pointer]:
              - generic [ref=e566]: 5xx
              - generic [ref=e567]: "0"
              - generic [ref=e568]: 0.0% of requests
              - generic [aria-hidden] [ref=e569]: Where is it? ›
          - status [ref=e570]: P95 is about 5 times what it was in the previous 15 minutes. The biggest rise is in Payroll.Run. Open "Where is it?" to see which operations changed most.
          - generic [ref=e571]:
            - paragraph [ref=e572]:
              - text: 6 of 506 requests (1.2%) had no final result on 20 Oct, 08:45–09:00 UTC. Of these, 6 had no recorded finish. Of all 508 requests, 2 had a timing that could not be used, so they are left out of the 506 above.
              - button "What does Incomplete request mean?" [ref=e574] [cursor=pointer]:
                - generic [aria-hidden] [ref=e575]: "?"
            - button "More detail" [ref=e576] [cursor=pointer]
          - region "Requests over time" [ref=e577]:
            - generic [ref=e578]:
              - heading "Requests over time Times in UTC" [level=2] [ref=e579]
              - generic [ref=e580]:
                - generic [ref=e581]: Requests per interval
                - generic [ref=e583]:
                  - text: P95 · Observed API time (AuditCreateTime + ApiTime)
                  - button "What does P95 mean?" [ref=e586] [cursor=pointer]:
                    - generic [aria-hidden] [ref=e587]: "?"
                - generic [ref=e588]: No timed requests between
                - generic [ref=e590]: Slowest request in the interval
            - paragraph [ref=e593]:
              - text: Bars count the requests in each interval, and with one request type chosen a line shows how slow the slower ones were.
              - button "Explain in simple words" [ref=e594] [cursor=pointer]: "?"
            - 'img "Requests per interval with the 95th percentile and the slowest request of each interval, in UTC. Left axis: requests per interval, whole requests. Right axis: response time in milliseconds (the P95 line and the slowest request of each interval). Bottom axis: time, in UTC." [ref=e596]'
        - generic [ref=e599]:
          - button "Where is it?" [ref=e600] [cursor=pointer]
          - button "All operations" [ref=e601] [cursor=pointer]
          - button "Add files" [ref=e602] [cursor=pointer]
          - paragraph [ref=e603]: Tap a figure, or open the ranked list of operations. Add files to bring in SQL, Redis, IIS or server logs for the same period.
        - region "Daily and hourly view" [ref=e604]:
          - button "Daily and hourly view ▸" [ref=e606] [cursor=pointer]
      - status [ref=e607]:
        - text: Remembered in this tab. Changes stay until this tab closes.
        - button "Reset investigation" [ref=e608] [cursor=pointer]
```

# Test source

```ts
  7   | /** Name a preview in the address, then open the case home, where the Saved connections block lives. */
  8   | async function withPreview(page: Page, preview: string): Promise<void> {
  9   |   await page.evaluate((x) => {
  10  |     location.hash = '#keeper=' + x;
  11  |   }, preview);
  12  |   await page.getByRole('button', { name: 'All cases', exact: true }).click();
  13  |   await page.getByRole('button', { name: 'Open case ' + CASE }).click();
  14  |   await expect(page.locator('#home-sources')).toBeVisible();
  15  | }
  16  | 
  17  | test('KEEP-01: with the keeper running, held sources say the password is held and no password shows', async ({ page }) => {
  18  |   await withPreview(page, 'saved');
  19  |   await expect(page.locator('#conn-head')).toHaveText('Saved connections');
  20  |   const held = page.locator('[data-keeper-held]');
  21  |   await expect(held.first()).toHaveText('Password held by the key keeper');
  22  |   expect(await held.count()).toBeGreaterThan(0);
  23  |   const body = await page.locator('body').innerText();
  24  |   expect(body).not.toMatch(/password\s*[:=]\s*\S+/i);
  25  |   expect(body).not.toContain('ubk-');
  26  | });
  27  | 
  28  | test('KEEP-01a: a made up preview name is ignored and the normal screen shows', async ({ page }) => {
  29  |   await withPreview(page, 'bogus');
  30  |   await expect(page.locator('[data-keeper-held]')).toHaveCount(0);
  31  |   await expect(page.locator('[data-keeper]')).toHaveCount(0);
  32  | });
  33  | 
  34  | test('KEEP-02: with the keeper stopped, the page explains and held sources cannot be used', async ({ page }) => {
  35  |   await withPreview(page, 'stopped');
  36  |   const card = page.locator('[data-keeper=stopped]');
  37  |   await expect(card.locator('[data-keeper-head]')).toHaveText('The key keeper is not running');
  38  |   await expect(page.locator('[data-keeper-held]').first()).toHaveText('Password held by the key keeper, which cannot be used until it runs again');
  39  |   const check = card.locator('[data-keeper-retry]');
  40  |   await expect(check).toHaveText('Check again');
  41  |   for (let i = 0; i < 5; i++) await check.click();
  42  |   await expect(card.locator('[data-keeper-head]')).toHaveText('The key keeper is not running');
  43  |   await expect(page.locator('body')).not.toContainText(/password\s*[:=]\s*\S+/i);
  44  | });
  45  | 
  46  | test('KEEP-02a: with the keeper stopped, the sources list says held sources stay unticked', async ({ page }) => {
  47  |   await page.evaluate(() => {
  48  |     location.hash = '#keeper=stopped';
  49  |   });
  50  |   await page.getByRole('button', { name: /Audit sources/ }).click();
  51  |   await expect(page.locator('[data-keeper-sources-stopped]')).toHaveText('Held sources are unticked until the key keeper runs again. Sources whose password you typed still work.');
  52  | });
  53  | 
  54  | test('KEEP-04: the move card counts what waits, and Not now moves nothing and can be undone', async ({ page }) => {
  55  |   await withPreview(page, 'migrate');
  56  |   const card = page.locator('[data-keeper=migrate]');
  57  |   await expect(card.locator('[data-keeper-head]')).toHaveText('Move your saved connections to the key keeper');
  58  |   await expect(card.locator('[data-pending]')).toHaveText('2 SQL Server connections, 1 MongoDB link and 1 Blackbox read key wait to be moved.');
  59  |   const later = card.locator('[data-keeper-not-now]');
  60  |   await expect(later).toHaveText('Not now');
  61  |   await later.dblclick();
  62  |   await expect(page.locator('[data-keeper-show-move]')).toHaveText('Show the move again');
  63  |   await expect(page.locator('[data-keeper=moved]')).toHaveCount(0);
  64  |   await page.locator('[data-keeper-show-move]').click();
  65  |   await expect(page.locator('[data-keeper=migrate] [data-pending]')).toBeVisible();
  66  | });
  67  | 
  68  | test('KEEP-05: Move them ends in the moved state, and pressing it twice quickly is one move', async ({ page }) => {
  69  |   await withPreview(page, 'migrate');
  70  |   await expect(page.locator('[data-keeper-move]')).toHaveText('Move them');
  71  |   await page.locator('[data-keeper-move]').dblclick();
  72  |   const moved = page.locator('[data-keeper=moved]');
  73  |   await expect(moved.locator('[data-keeper-head]')).toHaveText('Your saved connections are in the key keeper');
  74  |   await expect(moved.getByRole('button', { name: 'Remove old copies' })).toBeVisible();
  75  | });
  76  | 
  77  | test('KEEP-06: Remove old copies asks first; Esc and Keep them remove nothing; Yes, remove does', async ({ page }) => {
  78  |   await withPreview(page, 'moved');
  79  |   const ask = page.locator('[data-remove-old]');
  80  |   await expect(ask).toHaveText('Remove old copies');
  81  |   await ask.click();
  82  |   const question = page.getByRole('alertdialog');
  83  |   await expect(question).toContainText('Remove the old copies from your own folder?');
  84  |   await page.keyboard.press('Escape');
  85  |   await expect(question).toHaveCount(0);
  86  |   await expect(page.getByText('The old copies were removed.')).toHaveCount(0);
  87  |   await ask.click();
  88  |   await page.locator('[data-keep]').click();
  89  |   await expect(page.getByText('The old copies were removed.')).toHaveCount(0);
  90  |   await ask.click();
  91  |   await page.locator('[data-keeper-remove-yes]').click();
  92  |   await expect(page.getByText('The old copies were removed.')).toBeVisible();
  93  | });
  94  | 
  95  | test('KEEP-09: a read key held by the keeper is never shown, and Show and Copy are refused or absent', async ({ page }) => {
  96  |   await page.evaluate(() => {
  97  |     location.hash = '#keeper=saved';
  98  |   });
  99  |   const region = await openRecorderTool(page, 'web-a', 'read-key');
  100 |   const show = region.getByRole('button', { name: 'Show', exact: true });
  101 |   if (await show.count()) {
  102 |     await show.click();
  103 |     // Either the key appears (Hide shows up) or the app refuses in words (an alert). Wait for one of them.
  104 |     await expect(region.getByRole('button', { name: 'Hide', exact: true }).or(region.getByRole('alert'))).toBeVisible();
  105 |   }
  106 |   const text = await page.locator('body').innerText();
> 107 |   expect(text.includes('ubk-'), 'the key must not reach the page while the keeper holds it').toBe(false);
      |                                                                                              ^ Error: the key must not reach the page while the keeper holds it
  108 | });
  109 | 
```