# Instructions

- Following Playwright test failed.
- Explain why, be concise, respect Playwright best practices.
- Provide a snippet of code with the fix, if possible.

# Test info

- Name: bl-aud-081-scheduled-cadence.spec.ts >> BL-AUD-081: the network series names say Network data in and Network data out
- Location: specs/bl-aud-081-scheduled-cadence.spec.ts:26:5

# Error details

```
Test timeout of 60000ms exceeded.
```

```
Error: locator.click: Test timeout of 60000ms exceeded.
Call log:
  - waiting for locator('dialog.bbc[open]').getByRole('button', { name: 'Is the network struggling?' })

```

# Page snapshot

```yaml
- generic [ref=e3]:
  - heading "All cases" [level=1] [ref=e4]
  - link "Skip to main content" [ref=e5] [cursor=pointer]:
    - /url: "#main-content"
  - banner [ref=e6]:
    - generic [ref=e7]: Unravis
    - generic [ref=e13]:
      - generic [ref=e14]:
        - generic "Demo data. Reference time 20 Oct 09:00:00 UTC" [ref=e15]: Demo data
        - generic [ref=e16]:
          - text: Data reference time
          - time [ref=e17]: 20 Oct 09:00:00 UTC
      - generic [ref=e18]:
        - generic [ref=e19] [cursor=pointer]:
          - checkbox "Explain simply" [ref=e20]
          - generic [ref=e21]: Explain simply
        - button "Blackbox" [expanded] [ref=e22] [cursor=pointer]
        - button "Servers" [ref=e23] [cursor=pointer]
        - button "AI access" [ref=e24] [cursor=pointer]
        - button "Glossary" [ref=e25] [cursor=pointer]
        - generic "Every time on screen, and every time you type, is in this zone" [ref=e26]:
          - generic [ref=e27]: Times in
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
  - button "Close the Blackbox panel" [ref=e33]
  - dialog [ref=e34]:
    - generic [ref=e35]:
      - generic [ref=e36]:
        - heading "Blackbox" [level=2] [ref=e37]
        - paragraph [ref=e38]: A recorder you place on a server. It is not part of any case.
      - button "Close the Blackbox panel" [ref=e39] [cursor=pointer]: ×
    - generic [ref=e40]:
      - generic [ref=e41]: In a nutshell Think of the black box in an aeroplane. It records quietly all the time. When something goes wrong, you open the recording and look. Unravis reads what it has recorded. It never changes your server.
      - generic [ref=e42]:
        - button "Place a Blackbox" [ref=e43] [cursor=pointer]
        - button "Scan this PC" [ref=e44] [cursor=pointer]
        - button "Add one by folder, share or address" [ref=e45] [cursor=pointer]
        - button "Start the tutorial" [ref=e46] [cursor=pointer]
      - paragraph [ref=e47]: Unravis reads your servers. It never changes them. On this PC it can start, stop, change or remove its own Blackbox, and Windows asks you first.
      - paragraph [ref=e48]: A recorder is the small program that watches a server's databases.
      - list "Blackbox" [ref=e49]:
        - listitem [ref=e50]:
          - generic [ref=e51]:
            - strong [ref=e52]: web-a
            - generic [ref=e53]: this PC
            - generic [ref=e54]: Nothing needs you
            - generic [ref=e58]: Recording
          - paragraph [ref=e62]: Last reading 20 Oct, 08:59. 1.3 MB of 5 GB used.
          - generic [ref=e64]:
            - 'button "Open status: web-a" [ref=e65] [cursor=pointer]': Open status
            - 'button "Open charts: web-a" [active] [ref=e66] [cursor=pointer]': Open charts
          - group [ref=e70]:
            - generic "More about this recorder" [ref=e71] [cursor=pointer]
        - listitem [ref=e72]:
          - generic [ref=e73]:
            - strong [ref=e74]: web-b
            - generic [ref=e75]: another server
            - generic [ref=e76]: View only
            - generic [ref=e77]: Nothing needs you
            - generic [ref=e81]: Recording
          - paragraph [ref=e85]: Last reading 20 Oct, 08:58.
          - generic [ref=e87]:
            - 'button "Open status: web-b" [ref=e88] [cursor=pointer]': Open status
            - 'button "Open charts: web-b" [ref=e89] [cursor=pointer]': Open charts
          - group [ref=e93]:
            - generic "More about this recorder" [ref=e94] [cursor=pointer]
        - listitem [ref=e95]:
          - generic [ref=e96]:
            - strong [ref=e97]: web-old
            - generic [ref=e98]: another server
            - generic [ref=e99]: View only
            - generic [ref=e100]: Recorder stopped
          - paragraph [ref=e103]: Recording is stopped. Nothing was deleted.
          - generic [ref=e104]:
            - generic [ref=e105]:
              - 'button "Open status: web-old" [ref=e106] [cursor=pointer]': Open status
              - 'button "Open charts: web-old" [disabled] [ref=e107]': Open charts
            - paragraph [ref=e111]: Charts appear after the first reading, within about 15 s.
          - group [ref=e112]:
            - generic "More about this recorder" [ref=e113] [cursor=pointer]
        - listitem [ref=e114]:
          - generic [ref=e115]:
            - strong [ref=e116]: web-c
            - generic [ref=e117]: another server
            - generic [ref=e118]: View only
            - generic [ref=e119]: Disk space needs you
            - generic [ref=e122]: Recording
          - paragraph [ref=e126]: Last reading 20 Oct, 08:59. 459 KB of 5 GB used.
          - generic [ref=e128]:
            - 'button "Open status: web-c" [ref=e129] [cursor=pointer]': Open status
            - 'button "Open charts: web-c" [ref=e130] [cursor=pointer]': Open charts
          - group [ref=e134]:
            - generic "More about this recorder" [ref=e135] [cursor=pointer]
        - listitem [ref=e136]:
          - generic [ref=e137]:
            - strong [ref=e138]: web-d
            - generic [ref=e139]: another server
            - generic [ref=e140]: View only
            - generic [ref=e141]: Nothing needs you
            - generic [ref=e145]: Recording
          - paragraph [ref=e149]: Last reading 20 Oct, 08:59. 459 KB of 5 GB used.
          - generic [ref=e151]:
            - 'button "Open status: web-d" [ref=e152] [cursor=pointer]': Open status
            - 'button "Open charts: web-d" [ref=e153] [cursor=pointer]': Open charts
          - group [ref=e157]:
            - generic "More about this recorder" [ref=e158] [cursor=pointer]
        - listitem [ref=e159]:
          - generic [ref=e160]:
            - strong [ref=e161]: web-e
            - generic [ref=e162]: another server
            - generic [ref=e163]: View only
            - generic [ref=e164]: Recorder stopped
          - paragraph [ref=e167]: Nothing answered at http://web-e:7788. The server may be off, or the port is blocked.
          - generic [ref=e168]:
            - generic [ref=e169]:
              - 'button "Open status: web-e" [ref=e170] [cursor=pointer]': Open status
              - 'button "Open charts: web-e" [disabled] [ref=e171]': Open charts
            - paragraph [ref=e175]: Charts appear after the first reading.
          - group [ref=e176]:
            - generic "More about this recorder" [ref=e177] [cursor=pointer]
        - listitem [ref=e178]:
          - generic [ref=e179]:
            - strong [ref=e180]: web-f
            - generic [ref=e181]: another server
            - generic [ref=e182]: View only
            - generic [ref=e183]: Recorder stopped
          - paragraph [ref=e186]: 1 recording file could not be read to the end. What was read is used; the rest counts as a gap, never as zero.
          - generic [ref=e188]:
            - 'button "Open status: web-f" [ref=e189] [cursor=pointer]': Open status
            - 'button "Open charts: web-f" [ref=e190] [cursor=pointer]': Open charts
          - group [ref=e194]:
            - generic "More about this recorder" [ref=e195] [cursor=pointer]
        - listitem [ref=e196]:
          - generic [ref=e197]:
            - strong [ref=e198]: web-g
            - generic [ref=e199]: this PC
            - generic [ref=e200]: Recorder stopped
          - paragraph [ref=e203]: No Blackbox has been placed on this PC yet. Place one to record the host while a slowdown happens.
          - generic [ref=e204]:
            - generic [ref=e205]:
              - 'button "Open status: web-g" [ref=e206] [cursor=pointer]': Open status
              - 'button "Open charts: web-g" [disabled] [ref=e207]': Open charts
            - paragraph [ref=e211]: Charts appear after the first reading.
          - group [ref=e212]:
            - generic "More about this recorder" [ref=e213] [cursor=pointer]
        - listitem [ref=e214]:
          - generic [ref=e215]:
            - strong [ref=e216]: old-box
            - generic [ref=e217]: another server
            - generic [ref=e218]: View only
            - generic [ref=e219]: Recorder stopped
          - paragraph [ref=e222]: There is no Blackbox at E:\OldBox.
          - generic [ref=e223]:
            - generic [ref=e224]:
              - 'button "Open status: old-box" [ref=e225] [cursor=pointer]': Open status
              - 'button "Open charts: old-box" [disabled] [ref=e226]': Open charts
            - paragraph [ref=e230]: Charts appear after the first reading.
          - group [ref=e231]:
            - generic "More about this recorder" [ref=e232] [cursor=pointer]
  - main [ref=e233]:
    - region [ref=e235]:
      - generic [ref=e236]:
        - heading "Start an investigation" [level=2] [ref=e237]
        - paragraph [ref=e239]:
          - text: Pick a saved case, enter a case you were given, or begin a new one.
          - button "Explain in simple words" [ref=e240] [cursor=pointer]: "?"
      - generic [ref=e241]:
        - region [ref=e242]:
          - heading "Your cases on this computer" [level=3] [ref=e243]
          - paragraph [ref=e244]: Open a case that is saved on this computer.
          - list [ref=e245]:
            - listitem [ref=e246]:
              - generic [ref=e247]:
                - strong [ref=e248]: Search index rebuild, 9 October
                - generic [ref=e249]: 1 Oct 2026 09:00 UTC · 1 import · Code demomiss
                - generic [ref=e250]: Closed
                - generic [ref=e251]: It will be erased on 7 Nov 2026 09:00 UTC unless you reopen it.
              - note [ref=e252]: Working copy missing
              - 'button "Erase: Search index rebuild, 9 October" [ref=e253] [cursor=pointer]': Erase
              - paragraph [ref=e254]: The working copy of this case is missing on this computer. If you have a case file for it, you can restore the case from that file.
              - button "Restore from a case file" [ref=e255] [cursor=pointer]
            - listitem [ref=e256]:
              - generic [ref=e257]:
                - strong [ref=e258]: Night batch overrun, 10 October
                - generic [ref=e259]: 10 Oct 2026 09:00 UTC · 1 import · Code democlos
                - generic [ref=e260]: Closed
                - generic [ref=e261]: It will be erased on 15 Nov 2026 09:00 UTC unless you reopen it.
              - button "Open case Night batch overrun, 10 October" [ref=e262] [cursor=pointer]: Open
            - listitem [ref=e263]:
              - generic [ref=e264]:
                - strong [ref=e265]: Ledger posting lag, 12 October
                - generic [ref=e266]: 12 Oct 2026 09:00 UTC · 1 import · Code demostal
                - generic [ref=e267]: Closed
                - generic [ref=e268]: It will be erased on 16 Nov 2026 09:00 UTC unless you reopen it.
              - button "Open case Ledger posting lag, 12 October" [ref=e269] [cursor=pointer]: Open
            - listitem [ref=e270]:
              - generic [ref=e271]:
                - strong [ref=e272]: Checkout slowdown, 17 October
                - generic [ref=e273]: 17 Oct 2026 09:00 UTC · 1 import · Code demoopen
              - button "Open case Checkout slowdown, 17 October" [ref=e274] [cursor=pointer]: Open
            - listitem [ref=e275]:
              - generic [ref=e276]:
                - strong [ref=e277]: Report export timeouts, 18 October
                - generic [ref=e278]: 18 Oct 2026 09:00 UTC · 1 import · Code demofail
              - button "Open case Report export timeouts, 18 October" [ref=e279] [cursor=pointer]: Open
            - listitem [ref=e280]:
              - generic [ref=e281]:
                - strong [ref=e282]: Orders API stall, 19 October
                - generic [ref=e283]: 19 Oct 2026 09:00 UTC · 3 imports · Code demotrac
              - button "Open case Orders API stall, 19 October" [ref=e284] [cursor=pointer]: Open
            - listitem [ref=e285]:
              - generic [ref=e286]:
                - strong [ref=e287]: Case demokeye
                - generic [ref=e288]: Code demokeye
                - generic [ref=e289]: Key ending 082c
              - button "Open case Case demokeye" [ref=e290] [cursor=pointer]: Open
            - listitem [ref=e291]:
              - generic [ref=e292]:
                - strong [ref=e293]: Case demountr
                - generic [ref=e294]: Code demountr
                - note [ref=e295]: Legacy case from an older version
              - button "Open case Case demountr" [ref=e296] [cursor=pointer]: Open
          - button "Saved cases (2)" [ref=e297] [cursor=pointer]
          - list "Erased" [ref=e298]:
            - listitem [ref=e299]:
              - generic [ref=e300]:
                - generic [ref=e301]: Erased
                - generic [ref=e302]: Erased case k7m2qx4a · erased 13 Oct 2026 09:00 UTC. Only this line is left.
              - button "Clear k7m2qx4a" [ref=e303] [cursor=pointer]: Clear
            - listitem [ref=e304]:
              - generic [ref=e305]:
                - generic [ref=e306]: Erased
                - generic [ref=e307]: Erased case q2w7exak · erased 19 Oct 2026 09:00 UTC. Only this line is left.
              - button "Clear q2w7exak" [ref=e308] [cursor=pointer]: Clear
        - region [ref=e309]:
          - heading "Open with a case code" [level=3] [ref=e310]
          - generic [ref=e311]:
            - paragraph [ref=e313]:
              - text: Type the code of a case on this computer, or restore a case from a case file as a new case.
              - button "Explain in simple words" [ref=e314] [cursor=pointer]: "?"
            - generic [ref=e315]:
              - generic [ref=e316]: Case code
              - textbox "Case code" [ref=e317]
              - paragraph [ref=e318]: A case code has 26 letters and numbers. Spaces and dashes are fine.
              - button "Open case" [disabled] [ref=e319]
            - button "Restore from a case file" [ref=e321] [cursor=pointer]
        - region [ref=e322]:
          - heading "Start with your logs" [level=3] [ref=e323]
          - paragraph [ref=e324]: Start a new case and add the logs and data you want to look at.
          - button "Create a new case" [ref=e325] [cursor=pointer]
      - generic [ref=e326]:
        - button "Protect your cases with a master key" [ref=e327] [cursor=pointer]
        - button "Go to the analysis" [ref=e328] [cursor=pointer]
```

# Test source

```ts
  1  | // BL-AUD-081: words of the approved prototype web/prototype/scheduled-cadence.html (its "What happened" step) in the real app.
  2  | // Every test starts at the home screen. Path: Home > Blackbox > web-a row > Open charts > What happened.
  3  | // Reads the demo Blackbox "web-a" (a restart after a crash, two crash dumps and some Windows events).
  4  | import { test, expect } from '../support/fixtures';
  5  | import { goHome } from '../support/ui';
  6  | import { openChartsFromRow } from '../support/bbStatus';
  7  | 
  8  | // The demo runs with its cases on: without them there is no start screen to begin from (no case store, the demo opens one case).
  9  | 
  10 | test('BL-AUD-081: What happened shows Recording health, the Event Viewer hint and a restart mark that starts with Restart at', async ({ page }) => {
  11 |   await goHome(page);
  12 |   await openChartsFromRow(page, 'web-a');
  13 |   const charts = page.locator('dialog.bbc[open]');
  14 |   await expect(charts.locator('canvas').first()).toBeVisible();
  15 |   await charts.getByRole('button', { name: 'What happened', exact: true }).click();
  16 |   await expect(charts.getByRole('heading', { name: 'Timeline of this time range' })).toBeVisible();
  17 |   // the first-time tour may be up: Esc closes only the tour
  18 |   await page.keyboard.press('Escape');
  19 |   await expect(charts.getByRole('heading', { name: 'Recording health' })).toBeVisible();
  20 |   await expect(charts.getByText(/Look up event IDs in Event Viewer\.$/)).toBeVisible();
  21 |   const mark = charts.locator('.bbc-mark.restart').first();
  22 |   await expect(mark).toHaveAttribute('aria-label', /^Restart at \S.*\. The recorder (was stopped and )?started again/);
  23 |   await expect(charts.getByText('Clean stop and restart')).toHaveCount(0); // web-a restarted after a crash, not after a clean stop
  24 | });
  25 | 
  26 | test('BL-AUD-081: the network series names say Network data in and Network data out', async ({ page }) => {
  27 |   await goHome(page);
  28 |   await openChartsFromRow(page, 'web-a');
  29 |   const charts = page.locator('dialog.bbc[open]');
  30 |   await expect(charts.locator('canvas').first()).toBeVisible();
  31 |   await page.keyboard.press('Escape'); // tour, if up
> 32 |   await charts.getByRole('button', { name: 'Is the network struggling?' }).click();
     |                                                                            ^ Error: locator.click: Test timeout of 60000ms exceeded.
  33 |   await expect(charts.getByText('Network data in (Bytes Received/sec)').first()).toBeVisible();
  34 |   await expect(charts.getByText('Network data out (Bytes Sent/sec)').first()).toBeVisible();
  35 | });
  36 | 
```