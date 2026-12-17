# Instructions

- Following Playwright test failed.
- Explain why, be concise, respect Playwright best practices.
- Provide a snippet of code with the fix, if possible.

# Test info

- Name: bl-aud-081-scheduled-cadence.spec.ts >> BL-AUD-081: What happened shows Recording health, the Event Viewer hint and a restart mark that starts with Restart at
- Location: specs/bl-aud-081-scheduled-cadence.spec.ts:10:5

# Error details

```
Error: expect(locator).toBeVisible() failed

Locator:  locator('dialog.bbc[open]').getByText(/Look up event IDs in Event Viewer\.$/)
Expected: visible
Received: hidden
Timeout:  10000ms

Call log:
  - Expect "toBeVisible" locator('dialog.bbc[open]').getByText(/Look up event IDs in Event Viewer\.$/) with timeout 10000ms
  - waiting for locator('dialog.bbc[open]').getByText(/Look up event IDs in Event Viewer\.$/)
    23 × locator resolved to <p class="bbc-note svelte-1plujpb">Counts of events Windows wrote to its System and …</p>
       - unexpected value "hidden"

```

```yaml
- heading "All cases" [level=1]
- link "Skip to main content":
  - /url: "#main-content"
- banner:
  - text: Unravis Demo data Data reference time
  - time: 20 Oct 09:00:00 UTC
  - checkbox "Explain simply"
  - text: Explain simply
  - button "Blackbox" [expanded]
  - button "Servers"
  - button "AI access"
  - button "Glossary"
  - text: Times in
  - combobox "Show and type times in":
    - option "London"
    - option "Dublin"
    - option "UTC" [selected]
    - option "India"
    - option "Australia (Sydney)"
    - option "Dubai"
    - option "New York"
    - option "This computer (UTC)"
  - 'button "Theme: auto. Change theme"'
- button "Close the Blackbox panel"
- dialog "Blackbox":
  - heading "Blackbox" [level=2]
  - paragraph: A recorder you place on a server. It is not part of any case.
  - button "Close the Blackbox panel": ×
  - text: In a nutshell Think of the black box in an aeroplane. It records quietly all the time. When something goes wrong, you open the recording and look. Unravis reads what it has recorded. It never changes your server.
  - button "Place a Blackbox"
  - button "Scan this PC"
  - button "Add one by folder, share or address"
  - button "Start the tutorial"
  - paragraph: Unravis reads your servers. It never changes them. On this PC it can start, stop, change or remove its own Blackbox, and Windows asks you first.
  - paragraph: A recorder is the small program that watches a server's databases.
  - list "Blackbox":
    - listitem:
      - strong: web-a
      - text: this PC Nothing needs you Recording
      - paragraph: Last reading 20 Oct, 08:59. 1.3 MB of 5 GB used.
      - 'button "Open status: web-a"': Open status
      - 'button "Open charts: web-a"': Open charts
      - group: More about this recorder
    - listitem:
      - strong: web-b
      - text: another server View only Nothing needs you Recording
      - paragraph: Last reading 20 Oct, 08:58.
      - 'button "Open status: web-b"': Open status
      - 'button "Open charts: web-b"': Open charts
      - group: More about this recorder
    - listitem:
      - strong: web-old
      - text: another server View only Recorder stopped
      - paragraph: Recording is stopped. Nothing was deleted.
      - 'button "Open status: web-old"': Open status
      - 'button "Open charts: web-old" [disabled]': Open charts
      - paragraph: Charts appear after the first reading, within about 15 s.
      - group: More about this recorder
    - listitem:
      - strong: web-c
      - text: another server View only Disk space needs you Recording
      - paragraph: Last reading 20 Oct, 08:59. 459 KB of 5 GB used.
      - 'button "Open status: web-c"': Open status
      - 'button "Open charts: web-c"': Open charts
      - group: More about this recorder
    - listitem:
      - strong: web-d
      - text: another server View only Nothing needs you Recording
      - paragraph: Last reading 20 Oct, 08:59. 459 KB of 5 GB used.
      - 'button "Open status: web-d"': Open status
      - 'button "Open charts: web-d"': Open charts
      - group: More about this recorder
    - listitem:
      - strong: web-e
      - text: another server View only Recorder stopped
      - paragraph: Nothing answered at http://web-e:7788. The server may be off, or the port is blocked.
      - 'button "Open status: web-e"': Open status
      - 'button "Open charts: web-e" [disabled]': Open charts
      - paragraph: Charts appear after the first reading.
      - group: More about this recorder
    - listitem:
      - strong: web-f
      - text: another server View only Recorder stopped
      - paragraph: 1 recording file could not be read to the end. What was read is used; the rest counts as a gap, never as zero.
      - 'button "Open status: web-f"': Open status
      - 'button "Open charts: web-f"': Open charts
      - group: More about this recorder
    - listitem:
      - strong: web-g
      - text: this PC Recorder stopped
      - paragraph: No Blackbox has been placed on this PC yet. Place one to record the host while a slowdown happens.
      - 'button "Open status: web-g"': Open status
      - 'button "Open charts: web-g" [disabled]': Open charts
      - paragraph: Charts appear after the first reading.
      - group: More about this recorder
    - listitem:
      - strong: old-box
      - text: another server View only Recorder stopped
      - paragraph: There is no Blackbox at E:\OldBox.
      - 'button "Open status: old-box"': Open status
      - 'button "Open charts: old-box" [disabled]': Open charts
      - paragraph: Charts appear after the first reading.
      - group: More about this recorder
- 'dialog "Charts: web-a"':
  - banner:
    - 'heading "Charts: web-a" [level=2]'
    - paragraph: Recorded from 2026-10-20 05:00 UTC to 2026-10-20 08:59 UTC. Times are in UTC. Same counters as Perfmon. Names in brackets are what Perfmon calls them.
    - 'button "Start the tutorial: this screen"'
    - button "Close charts": ×
  - region "How to read these charts":
    - heading "How to read these charts" [level=3]
    - list:
      - listitem: Pick a time range at the top. The newest recording is on the right.
      - listitem: Tick the counters you want in the list, or press a question to pick them for you.
      - listitem: Point at a chart, or touch it, to read the values. The table under the chart gives the last, average, lowest and highest.
    - button "Got it"
  - group "Time range":
    - button "Last 15 min"
    - button "Last hour"
    - button "Last 6 hours" [pressed]
    - button "Last 24 hours"
    - button "Last 7 days"
  - group "View":
    - button "Charts"
    - button "What happened" [pressed]
    - button "Latest compared"
    - button "Everything"
  - 'region "Charts: web-a"':
    - paragraph: The recorder is working normally. Nothing to do about the recorder.
    - paragraph: This is about the recorder only. For the server itself, read the charts and the Windows events.
    - paragraph: Nothing is recorded before 05:00 UTC, so earlier hours, such as overnight, cannot be checked here.
    - region "What this shows":
      - paragraph:
        - strong: What this shows
        - text: · Blackbox, the flight recorder, records how this server behaves.
    - heading "Recorder notes" [level=3]
    - table:
      - rowgroup:
        - row "When What":
          - columnheader "When"
          - columnheader "What"
      - rowgroup:
        - 'row "20 Oct 08:20 UTC Crash dump: <img src=x onerror=alert(1)>.dmp Size 9 MB."':
          - cell "20 Oct 08:20 UTC"
          - 'cell "Crash dump: <img src=x onerror=alert(1)>.dmp Size 9 MB."':
            - strong: "Crash dump: <img src=x onerror=alert(1)>.dmp"
            - text: Size 9 MB.
        - 'row "20 Oct 07:20 UTC Crash dump: w3wp.exe.4412.dmp Program: w3wp.exe. Size 412 MB."':
          - cell "20 Oct 07:20 UTC"
          - 'cell "Crash dump: w3wp.exe.4412.dmp Program: w3wp.exe. Size 412 MB."':
            - strong: "Crash dump: w3wp.exe.4412.dmp"
            - text: "Program: w3wp.exe. Size 412 MB."
        - row "20 Oct 06:01 UTC The recorder started again The earlier run did not stop cleanly (power cut or forced close).":
          - cell "20 Oct 06:01 UTC"
          - cell "The recorder started again The earlier run did not stop cleanly (power cut or forced close).":
            - strong: The recorder started again
            - text: The earlier run did not stop cleanly (power cut or forced close).
        - row "20 Oct 05:59 UTC The recorder skipped samples No samples for 2 min.":
          - cell "20 Oct 05:59 UTC"
          - cell "The recorder skipped samples No samples for 2 min.":
            - strong: The recorder skipped samples
            - text: No samples for 2 min.
    - paragraph: Names come from the recorded PC and are shown as plain text.
    - heading "Timeline of this time range" [level=3]
    - paragraph: Diamonds are crash dumps, bars are restarts, dots are Windows events and hatched blocks are time with no recording.
    - group "Timeline of this time range":
      - group:
        - text: Timeline lanes No recording
        - img "The recorder skipped samples"
        - text: Crash dumps
        - 'img "20 Oct 08:20 UTC: Crash dump: <img src=x onerror=alert(1)>.dmp Size 9 MB."'
        - 'img "20 Oct 07:20 UTC: Crash dump: w3wp.exe.4412.dmp Program: w3wp.exe. Size 412 MB."'
        - text: Restarts
        - img "Restart at 20 Oct 06:01 UTC. The recorder started again. The earlier run did not stop cleanly (power cut or forced close)."
      - text: Windows events
      - 'img "20 Oct 06:01 UTC: Critical events from Windows"'
      - 'img "20 Oct 07:19 UTC: Error events from Windows"'
      - 'img "20 Oct 07:49 UTC: Warning events from Windows"'
      - 'img "20 Oct 08:09 UTC: Warning events from Windows"'
      - text: 20 Oct 05:00 UTC 20 Oct 09:00 UTC
    - group:
      - heading "Windows events in this range" [level=3]
    - heading "Recording health" [level=3]
    - table:
      - rowgroup:
        - 'row "Blackbox state Running: Recording every 15 seconds."':
          - rowheader "Blackbox state"
          - 'cell "Running: Recording every 15 seconds."'
        - row "Samples in this range 954 of about 960 (99 %)":
          - rowheader "Samples in this range"
          - cell "954 of about 960 (99 %)"
        - row "Time with no recording 2 min in 1 gap":
          - rowheader "Time with no recording"
          - cell "2 min in 1 gap"
        - row "Recording files 4 read":
          - rowheader "Recording files"
          - cell "4 read"
- main:
  - region "Start an investigation":
    - heading "Start an investigation" [level=2]
    - paragraph:
      - text: Pick a saved case, enter a case you were given, or begin a new one.
      - button "Explain in simple words": "?"
    - region "Your cases on this computer":
      - heading "Your cases on this computer" [level=3]
      - paragraph: Open a case that is saved on this computer.
      - list:
        - listitem:
          - strong: Search index rebuild, 9 October
          - text: 1 Oct 2026 09:00 UTC · 1 import · Code demomiss Closed It will be erased on 7 Nov 2026 09:00 UTC unless you reopen it.
          - note: Working copy missing
          - 'button "Erase: Search index rebuild, 9 October"': Erase
          - paragraph: The working copy of this case is missing on this computer. If you have a case file for it, you can restore the case from that file.
          - button "Restore from a case file"
        - listitem:
          - strong: Night batch overrun, 10 October
          - text: 10 Oct 2026 09:00 UTC · 1 import · Code democlos Closed It will be erased on 15 Nov 2026 09:00 UTC unless you reopen it.
          - button "Open case Night batch overrun, 10 October": Open
        - listitem:
          - strong: Ledger posting lag, 12 October
          - text: 12 Oct 2026 09:00 UTC · 1 import · Code demostal Closed It will be erased on 16 Nov 2026 09:00 UTC unless you reopen it.
          - button "Open case Ledger posting lag, 12 October": Open
        - listitem:
          - strong: Checkout slowdown, 17 October
          - text: 17 Oct 2026 09:00 UTC · 1 import · Code demoopen
          - button "Open case Checkout slowdown, 17 October": Open
        - listitem:
          - strong: Report export timeouts, 18 October
          - text: 18 Oct 2026 09:00 UTC · 1 import · Code demofail
          - button "Open case Report export timeouts, 18 October": Open
        - listitem:
          - strong: Orders API stall, 19 October
          - text: 19 Oct 2026 09:00 UTC · 3 imports · Code demotrac
          - button "Open case Orders API stall, 19 October": Open
        - listitem:
          - strong: Case demokeye
          - text: Code demokeye Key ending 082c
          - button "Open case Case demokeye": Open
        - listitem:
          - strong: Case demountr
          - text: Code demountr
          - note: Legacy case from an older version
          - button "Open case Case demountr": Open
      - button "Saved cases (2)"
      - list "Erased":
        - listitem:
          - text: Erased Erased case k7m2qx4a · erased 13 Oct 2026 09:00 UTC. Only this line is left.
          - button "Clear k7m2qx4a": Clear
        - listitem:
          - text: Erased Erased case q2w7exak · erased 19 Oct 2026 09:00 UTC. Only this line is left.
          - button "Clear q2w7exak": Clear
    - region "Open with a case code":
      - heading "Open with a case code" [level=3]
      - paragraph:
        - text: Type the code of a case on this computer, or restore a case from a case file as a new case.
        - button "Explain in simple words": "?"
      - text: Case code
      - textbox "Case code"
      - paragraph: A case code has 26 letters and numbers. Spaces and dashes are fine.
      - button "Open case" [disabled]
      - button "Restore from a case file"
    - region "Start with your logs":
      - heading "Start with your logs" [level=3]
      - paragraph: Start a new case and add the logs and data you want to look at.
      - button "Create a new case"
    - button "Protect your cases with a master key"
    - button "Go to the analysis"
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
> 20 |   await expect(charts.getByText(/Look up event IDs in Event Viewer\.$/)).toBeVisible();
     |                                                                          ^ Error: expect(locator).toBeVisible() failed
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
  32 |   await charts.getByRole('button', { name: 'Is the network struggling?' }).click();
  33 |   await expect(charts.getByText('Network data in (Bytes Received/sec)').first()).toBeVisible();
  34 |   await expect(charts.getByText('Network data out (Bytes Sent/sec)').first()).toBeVisible();
  35 | });
  36 | 
```