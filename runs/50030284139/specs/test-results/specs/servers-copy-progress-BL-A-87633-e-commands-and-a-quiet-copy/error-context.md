# Instructions

- Following Playwright test failed.
- Explain why, be concise, respect Playwright best practices.
- Provide a snippet of code with the fix, if possible.

# Test info

- Name: servers-copy-progress.spec.ts >> BL-AUD-084: the Servers wizard uses the approved prototype words for the address, the commands and a quiet copy
- Location: specs/servers-copy-progress.spec.ts:89:5

# Error details

```
Test timeout of 60000ms exceeded.
```

```
Error: locator.innerText: Test timeout of 60000ms exceeded.
Call log:
  - waiting for getByRole('dialog', { name: 'Get data from a server' }).getByRole('button', { name: 'Copy a note for your IT admin' }).locator('xpath=ancestor::details[1]').locator('pre')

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
        - button "Blackbox" [ref=e31] [cursor=pointer]
        - button "Servers" [expanded] [ref=e32] [cursor=pointer]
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
  - dialog [ref=e71]:
    - banner [ref=e72]:
      - navigation "Breadcrumb" [ref=e73]:
        - text: Servers/
        - strong [ref=e74]: Get data from a server
      - button "Close" [ref=e75] [cursor=pointer]
    - main [ref=e76]:
      - navigation "Steps" [ref=e77]:
        - list [ref=e78]:
          - listitem [ref=e79]:
            - button "Connect" [ref=e80] [cursor=pointer]:
              - generic [aria-hidden] [ref=e81]: ✓
              - text: Connect
          - listitem [ref=e82]:
            - button "Trust the key" [ref=e83] [cursor=pointer]:
              - generic [aria-hidden] [ref=e84]: ✓
              - text: Trust the key
          - listitem [ref=e85]:
            - generic [ref=e86]:
              - generic [aria-hidden] [ref=e87]: "3"
              - text: Choose machines
          - listitem [ref=e88]:
            - generic [ref=e89]:
              - generic [aria-hidden] [ref=e90]: "4"
              - text: Reach them
          - listitem [ref=e91]:
            - generic [ref=e92]:
              - generic [aria-hidden] [ref=e93]: "5"
              - text: See what they have
          - listitem [ref=e94]:
            - generic [ref=e95]:
              - generic [aria-hidden] [ref=e96]: "6"
              - text: Copy to your PC
          - listitem [ref=e97]:
            - generic [ref=e98]:
              - generic [aria-hidden] [ref=e99]: "7"
              - text: In your timeline
      - region [ref=e100]:
        - generic [ref=e101]:
          - heading "Which machines do you want data from?" [level=1] [ref=e103]
          - paragraph [ref=e104]: Choose one or more machines.
        - generic [ref=e105]:
          - checkbox "Run the commands on the Salt master with sudo" [ref=e106]
          - text: Run the commands on the Salt master with sudo
        - paragraph [ref=e107]: Tick this if your user needs sudo on a Linux master.
        - paragraph [ref=e108]: 1 accepted, 1 online, 0 off, 0 not accepted or refused.
        - generic [ref=e109]:
          - generic [ref=e110]:
            - generic [ref=e111]: Find a machine
            - searchbox "Find a machine" [ref=e112]
          - group "Show" [ref=e113]:
            - button "All 1" [pressed] [ref=e114] [cursor=pointer]
            - button "Online 1" [ref=e115] [cursor=pointer]
            - button "Used before 0" [ref=e116] [cursor=pointer]
            - button "Has Blackbox 0" [ref=e117] [cursor=pointer]
          - generic [ref=e118]:
            - button "Choose all shown" [ref=e119] [cursor=pointer]
            - button "Clear shown" [ref=e120] [cursor=pointer]
        - status [ref=e121]: 1 of 1 shown. 1 chosen.
        - generic [ref=e122]:
          - heading "Machines" [level=4] [ref=e124]
          - table "Machines" [ref=e125]:
            - rowgroup [ref=e126]:
              - row [ref=e127]:
                - columnheader "Choose" [ref=e128]
                - columnheader "Machine" [ref=e129]
                - columnheader "Right now" [ref=e130]
                - columnheader "Note" [ref=e131]
            - rowgroup [ref=e132]:
              - row [ref=e133]:
                - cell [ref=e134]:
                  - checkbox "web-1" [checked] [ref=e135]
                - cell [ref=e136]:
                  - strong [ref=e137]: web-1
                - cell "Online" [ref=e138]
                - cell "–" [ref=e140]
        - group [ref=e141]:
          - generic "Not sure you have access? Check first." [ref=e142] [cursor=pointer]
          - group [ref=e143]:
            - generic "Commands to check the list yourself" [ref=e144] [cursor=pointer]
            - group "Commands to run" [ref=e145]: "# Run on the Linux Salt master after you sign in as reader. Every line only reads. salt-key -L salt-run manage.status salt 'web-1' test.ping salt 'web-1' cmd.run 'ls -l /var/blackbox | head -3'"
            - button "Copy the commands" [ref=e147] [cursor=pointer]
          - group [ref=e148]:
            - generic "Message for your server admin" [ref=e149] [cursor=pointer]
        - generic [ref=e150]:
          - button "Back" [ref=e151] [cursor=pointer]
          - strong [ref=e153]: 1 chosen
          - button "Connect to 1 machine" [ref=e154] [cursor=pointer]
  - main [ref=e155]:
    - generic [ref=e156]:
      - region "Zoom" [ref=e157]:
        - heading "Zoom" [level=2] [ref=e158]
        - generic [ref=e159]:
          - navigation "Zoom steps" [ref=e161]:
            - list [ref=e162]:
              - listitem [ref=e163]: 15 minutes
          - generic [ref=e164]:
            - button "Back" [disabled] [ref=e165]
            - button "Zoom in" [ref=e166] [cursor=pointer]
            - button "Zoom out" [disabled] [ref=e167]
            - button "Reset" [disabled] [ref=e168]
        - paragraph [ref=e170]:
          - strong [ref=e171]: Whole period
          - text: "Showing 20 Oct 08:45 to 09:00 UTC. Interval: 10 seconds (automatic)."
        - generic [ref=e172]:
          - paragraph [ref=e174]:
            - text: The strip under the chart shows the whole period, and the highlighted part is what you are looking at.
            - button "Explain in simple words" [ref=e175] [cursor=pointer]: "?"
          - generic [ref=e176]:
            - button "Earlier" [disabled] [ref=e177]
            - group "Zoomed to 20 Oct 08:45 to 09:00 UTC of 15 minutes." [ref=e178] [cursor=pointer]:
              - slider "Start of the zoomed window" [ref=e271]
              - slider "End of the zoomed window" [ref=e272]
            - button "Later" [disabled] [ref=e273]
        - paragraph [ref=e274]:
          - text: Drag across a chart to zoom in.
          - button "More about zooming" [ref=e275] [cursor=pointer]: "?"
        - status [ref=e276]: Showing 20 Oct 08:45 to 09:00 UTC.
      - generic [ref=e278]:
        - region "Pulse" [ref=e279]:
          - paragraph [ref=e281]:
            - text: Five headline figures and one timeline give the quick picture of the period.
            - button "Explain in simple words" [ref=e282] [cursor=pointer]: "?"
          - heading "Key figures" [level=2] [ref=e283]
          - generic [ref=e284]:
            - button "Requests 508 in the selected period" [ref=e285] [cursor=pointer]:
              - generic [ref=e286]: Requests
              - generic [ref=e287]: "508"
              - generic [ref=e288]: in the selected period
              - generic [aria-hidden] [ref=e289]: Where is it? ›
            - button "Completion 98.4% 500 completed" [ref=e290] [cursor=pointer]:
              - generic [ref=e291]: Completion
              - generic [ref=e292]: 98.4%
              - generic [ref=e293]: 500 completed
              - generic [aria-hidden] [ref=e294]: Where is it? ›
            - button "Observed P95 256 ms 5.0x the earlier period Observed API time (AuditCreateTime + ApiTime)" [ref=e295] [cursor=pointer]:
              - generic [ref=e296]: Observed P95
              - generic [ref=e297]: 256 ms
              - generic [ref=e298]: 5.0x the earlier period
              - generic [ref=e299]: Observed API time (AuditCreateTime + ApiTime)
              - generic [aria-hidden] [ref=e300]: Where is it? ›
            - button "4xx 0 0.0% of requests" [ref=e301] [cursor=pointer]:
              - generic [ref=e302]: 4xx
              - generic [ref=e303]: "0"
              - generic [ref=e304]: 0.0% of requests
              - generic [aria-hidden] [ref=e305]: Where is it? ›
            - button "5xx 0 0.0% of requests" [ref=e306] [cursor=pointer]:
              - generic [ref=e307]: 5xx
              - generic [ref=e308]: "0"
              - generic [ref=e309]: 0.0% of requests
              - generic [aria-hidden] [ref=e310]: Where is it? ›
          - status [ref=e311]: P95 is about 5 times what it was in the previous 15 minutes. The biggest rise is in Payroll.Run. Open "Where is it?" to see which operations changed most.
          - generic [ref=e312]:
            - paragraph [ref=e313]:
              - text: 6 of 506 requests (1.2%) had no final result on 20 Oct, 08:45–09:00 UTC. Of these, 6 had no recorded finish. Of all 508 requests, 2 had a timing that could not be used, so they are left out of the 506 above.
              - button "What does Incomplete request mean?" [ref=e315] [cursor=pointer]:
                - generic [aria-hidden] [ref=e316]: "?"
            - button "More detail" [ref=e317] [cursor=pointer]
          - region "Requests over time" [ref=e318]:
            - generic [ref=e319]:
              - heading "Requests over time Times in UTC" [level=2] [ref=e320]
              - generic [ref=e321]:
                - generic [ref=e322]: Requests per interval
                - generic [ref=e324]:
                  - text: P95 · Observed API time (AuditCreateTime + ApiTime)
                  - button "What does P95 mean?" [ref=e327] [cursor=pointer]:
                    - generic [aria-hidden] [ref=e328]: "?"
                - generic [ref=e329]: No timed requests between
                - generic [ref=e331]: Slowest request in the interval
            - paragraph [ref=e334]:
              - text: Bars count the requests in each interval, and with one request type chosen a line shows how slow the slower ones were.
              - button "Explain in simple words" [ref=e335] [cursor=pointer]: "?"
            - 'img "Requests per interval with the 95th percentile and the slowest request of each interval, in UTC. Left axis: requests per interval, whole requests. Right axis: response time in milliseconds (the P95 line and the slowest request of each interval). Bottom axis: time, in UTC." [ref=e337]'
        - generic [ref=e340]:
          - button "Where is it?" [ref=e341] [cursor=pointer]
          - button "All operations" [ref=e342] [cursor=pointer]
          - button "Add files" [ref=e343] [cursor=pointer]
          - paragraph [ref=e344]: Tap a figure, or open the ranked list of operations. Add files to bring in SQL, Redis, IIS or server logs for the same period.
        - region "Daily and hourly view" [ref=e345]:
          - button "Daily and hourly view ▸" [ref=e347] [cursor=pointer]
      - status [ref=e348]:
        - text: Changes stay in this tab until it closes.
        - button "Reset investigation" [ref=e349] [cursor=pointer]
```

# Test source

```ts
  6   | // The transport is faked with page.route: no server, no Salt, no SSH.
  7   | type Phase = { now: 'starting' | 'slow' | 'quiet' | 'stuck' };
  8   | 
  9   | /** Fakes one saved Salt master with one machine and a running copy whose progress follows `phase.now`. */
  10  | async function fakeCopyServer(page: Page, phase: Phase) {
  11  |   const machine = 'web-1';
  12  |   const dir = '/var/blackbox';
  13  |   const kind = 'blackbox';
  14  |   const server = {
  15  |     id: 'copy-server', name: 'Copy server', host: 'copy.example.test', port: 22, user: 'reader',
  16  |     os: 'linux', auth: 'password', hasSecret: true, hostKey: 'test-host-key', transports: ['salt'],
  17  |     minionIds: [machine], folders: { blackbox: [dir] }
  18  |   };
  19  |   const time = '2026-10-20T08:00:00Z';
  20  |   const files = Array.from({ length: 4 }, (_, index) => ({ name: 'recording-' + (index + 1) + '.ndjson', size: 1_000_000, mtime: time }));
  21  |   const bytes = files.reduce((total, file) => total + file.size, 0);
  22  |   const job = () => ({
  23  |     id: 'job-1', server: server.id, machine, kind, dir, state: 'running', started: time,
  24  |     progress: {
  25  |       file: files[1].name, fileBytes: 200_000, jobBytes: 1_200_000, filesTotal: files.length, filesDone: 1, planBytes: bytes,
  26  |       bytesDone: 1_200_000, quietSeconds: phase.now === 'stuck' ? 200 : phase.now === 'quiet' ? 45 : 1, ...(phase.now === 'slow' && { bytesPerSec: 50_000 })
  27  |     }
  28  |   });
  29  | 
  30  |   await page.route('**/api/servers', (route) => route.fulfill({ json: { items: [server] } }));
  31  |   await page.route('**/api/servers/copy-server', (route) => route.fulfill({ json: server }));
  32  |   await page.route('**/api/servers/copy-server/machines', (route) => route.fulfill({
  33  |     json: { machines: [{ id: machine, state: 'accepted', online: true, chosen: true }] }
  34  |   }));
  35  |   await page.route('**/api/servers/copy-server/test', (route) => route.fulfill({
  36  |     json: { host: { os: 'linux', description: '', clockOffset: 0 }, folders: [{ kind, path: dir, ok: true, files: files.length }] }
  37  |   }));
  38  |   await page.route('**/api/servers/copy-server/sources', (route) => route.fulfill({ json: { found: false, sources: [] } }));
  39  |   await page.route('**/api/servers/copy-server/plan', (route) => route.fulfill({ json: { kind, dir, files, bytes, skipped: [] } }));
  40  |   await page.route('**/api/servers/copy-server/pulls', (route) => route.request().method() === 'POST'
  41  |     ? route.fulfill({ status: 202, json: job() }) : route.fulfill({ json: { items: [] } }));
  42  |   await page.route(/\/api\/servers\/copy-server\/pulls\/job-1$/, (route) => route.fulfill({ json: job() }));
  43  | }
  44  | 
  45  | test('BL-AUD-083: a running copy estimates its time and explains a slow or stuck link', async ({ page }) => {
  46  |   const phase: Phase = { now: 'starting' };
  47  |   await fakeCopyServer(page, phase);
  48  |   await page.getByRole('button', { name: 'Servers', exact: true }).click();
  49  |   const servers = page.getByRole('dialog', { name: 'Get data from a server' });
  50  |   for (const name of ['Use this connection', 'Connect to 1 machine', 'See what they have', 'Copy']) {
  51  |     await servers.getByRole('button', { name, exact: true }).click();
  52  |   }
  53  | 
  54  |   // Running, no speed measured yet: the time chip says it is estimating.
  55  |   await expect(servers.getByRole('heading', { name: 'Copying to your PC' })).toBeVisible();
  56  |   await expect(servers.getByText('Estimating time', { exact: true })).toBeVisible();
  57  | 
  58  |   // A slow link: a real estimate replaces it, and the "?" beside the slow note explains that waiting keeps the files.
  59  |   phase.now = 'slow';
  60  |   await expect(servers.getByText('Slow connection, still working')).toBeVisible();
  61  |   await expect(servers.getByText(/^about \d+ min left$/)).toBeVisible();
  62  |   await expect(servers.getByText('Estimating time', { exact: true })).toHaveCount(0);
  63  |   const slowHelp = servers.getByRole('button', { name: 'Help about the slow connection' });
  64  |   await expect(slowHelp).toHaveAttribute('aria-expanded', 'false');
  65  |   await slowHelp.click();
  66  |   await expect(slowHelp).toHaveAttribute('aria-expanded', 'true');
  67  |   await expect(servers.getByText('Files come through a slow connection to the server. Your files are kept; waiting does not restart anything.')).toBeVisible();
  68  | 
  69  |   // Nothing for 3 minutes: the copy may be stuck; the help beside Resume says what a restart keeps.
  70  |   phase.now = 'stuck';
  71  |   // The notice and the source's row both carry the status tag, so each is checked in its own place (strict mode).
  72  |   await expect(servers.locator('.copy-notice').getByText('Copy may be stuck')).toBeVisible();
  73  |   await expect(servers.locator('tbody.copy-source').getByText('Copy may be stuck')).toBeVisible();
  74  |   // A stuck copy is not estimating: the time chip says nothing beside "Copy may be stuck" (review of BL-AUD-083).
  75  |   await expect(servers.getByText('Estimating time', { exact: true })).toHaveCount(0);
  76  |   await expect(servers.getByRole('button', { name: 'Resume the copy' })).toBeVisible();
  77  |   const resumeHelp = servers.getByRole('button', { name: 'Help about trying again' });
  78  |   await resumeHelp.click();
  79  |   await expect(servers.getByText('Files already copied are kept. Only the unfinished file starts again.')).toBeVisible();
  80  | 
  81  |   // The same help is reachable with the keyboard: it closes again with Enter.
  82  |   await resumeHelp.focus();
  83  |   await page.keyboard.press('Enter');
  84  |   await expect(servers.getByText('Files already copied are kept. Only the unfinished file starts again.')).toBeHidden();
  85  | });
  86  | 
  87  | // BL-AUD-084: the words of the approved wizard prototype on real screens: the host field, the commands and admin note on the machine
  88  | // step, the quiet note and the name of the bar of the file copying now.
  89  | test('BL-AUD-084: the Servers wizard uses the approved prototype words for the address, the commands and a quiet copy', async ({ page, context }) => {
  90  |   await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  91  |   const phase: Phase = { now: 'quiet' };
  92  |   await fakeCopyServer(page, phase);
  93  |   await page.getByRole('button', { name: 'Servers', exact: true }).click();
  94  |   const servers = page.getByRole('dialog', { name: 'Get data from a server' });
  95  |   await expect(servers.getByLabel('Salt master address', { exact: true })).toBeVisible();
  96  | 
  97  |   await servers.getByRole('button', { name: 'Use this connection', exact: true }).click();
  98  |   await servers.getByText('Not sure you have access? Check first.').click();
  99  |   await servers.getByText('Commands to check the list yourself').click();
  100 |   await expect(servers.getByLabel('Commands to run', { exact: true })).toBeVisible();
  101 |   await servers.getByText('Message for your server admin').click();
  102 |   const adminCopy = servers.getByRole('button', { name: 'Copy a note for your IT admin' });
  103 |   await adminCopy.click();
  104 |   // The clipboard is granted to the page (as in bb-wave2), so the check reads what was copied instead of a "Copied" label that
  105 |   // goes away after 2.5 s.
> 106 |   const note = (await adminCopy.locator('xpath=ancestor::details[1]').locator('pre').innerText()).trim();
      |                                                                                      ^ Error: locator.innerText: Test timeout of 60000ms exceeded.
  107 |   await expect.poll(async () => (await page.evaluate(() => navigator.clipboard.readText())).trim()).toBe(note);
  108 | 
  109 |   for (const name of ['Connect to 1 machine', 'See what they have', 'Copy']) {
  110 |     await servers.getByRole('button', { name, exact: true }).click();
  111 |   }
  112 |   await expect(servers.locator('.copy-notice').getByText('Still waiting for data')).toBeVisible();
  113 |   await expect(servers.locator('tbody.copy-source').getByText('Still waiting for data')).toBeVisible();
  114 |   await expect(servers.getByText('The link is slow, not broken. Wait up to 3 minutes. If nothing arrives, press Resume the copy.')).toBeVisible();
  115 |   await expect(servers.getByRole('progressbar', { name: 'Current file progress: recording-2.ndjson' })).toBeVisible();
  116 | });
  117 | 
```