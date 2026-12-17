# Instructions

- Following Playwright test failed.
- Explain why, be concise, respect Playwright best practices.
- Provide a snippet of code with the fix, if possible.

# Test info

- Name: ui-tour.spec.ts >> UIT-TOUR-02: seen, the tour does not open again after a reload (1440)
- Location: specs/ui-tour.spec.ts:243:7

# Error details

```
Test timeout of 60000ms exceeded.
```

```
Error: page.evaluate: Target page, context or browser has been closed
```

# Page snapshot

```yaml
- generic [ref=f1e3]:
  - heading "Analysis" [level=1] [ref=f1e4]
  - link "Skip to main content" [ref=f1e5] [cursor=pointer]:
    - /url: "#main-content"
  - banner [ref=f1e6]:
    - generic [ref=f1e7]: Unravis
    - generic [ref=f1e13]:
      - button "Patterns" [ref=f1e14] [cursor=pointer]
      - button "Ledger" [ref=f1e15] [cursor=pointer]
      - button "Export" [ref=f1e16] [cursor=pointer]
      - button "Add files" [ref=f1e17] [cursor=pointer]
    - generic [ref=f1e18]:
      - generic [ref=f1e19]:
        - generic "Demo data. Reference time 20 Oct 09:00:00 UTC" [ref=f1e20]: Demo data
        - generic [ref=f1e21]:
          - text: Data reference time
          - time [ref=f1e22]: 20 Oct 09:00:00 UTC
        - 'button "Audit sources: 2 sources" [ref=f1e23] [cursor=pointer]':
          - generic [ref=f1e25]: 2 sources
      - generic [ref=f1e26]:
        - generic [ref=f1e27] [cursor=pointer]:
          - checkbox "Explain simply" [ref=f1e28]
          - generic [ref=f1e29]: Explain simply
        - button "Blackbox" [expanded] [ref=f1e30] [cursor=pointer]
        - button "Servers" [ref=f1e31] [cursor=pointer]
        - button "AI access" [ref=f1e32] [cursor=pointer]
        - button "Glossary" [ref=f1e33] [cursor=pointer]
        - generic "Every time on screen, and every time you type, is in this zone" [ref=f1e34]:
          - generic [ref=f1e35]: Times in
          - combobox "Show and type times in" [ref=f1e36]:
            - option "London"
            - option "Dublin"
            - option "UTC" [selected]
            - option "India"
            - option "Australia (Sydney)"
            - option "Dubai"
            - option "New York"
            - option "This computer (UTC)"
        - 'button "Theme: auto. Change theme" [ref=f1e37] [cursor=pointer]'
  - region "Scope" [ref=f1e41]:
    - generic [ref=f1e42]:
      - region "Comparison settings" [ref=f1e43]:
        - generic [ref=f1e44]:
          - group "Quick ranges" [ref=f1e45]:
            - generic [ref=f1e46]:
              - text: Range
              - button "What does Time window mean?" [ref=f1e48] [cursor=pointer]:
                - generic [aria-hidden] [ref=f1e49]: "?"
            - button "Last 15 min" [pressed] [ref=f1e50] [cursor=pointer]
            - button "Last hour" [ref=f1e51] [cursor=pointer]
            - button "Last 4 hours" [ref=f1e52] [cursor=pointer]
            - button "Last 24 hours" [ref=f1e53] [cursor=pointer]
            - button "Last 7 days" [ref=f1e54] [cursor=pointer]
          - group "Request type" [ref=f1e55]:
            - generic [ref=f1e56]:
              - text: Type
              - button "What does Synchronous mean?" [ref=f1e58] [cursor=pointer]:
                - generic [aria-hidden] [ref=f1e59]: "?"
            - generic [ref=f1e60]:
              - button "All" [ref=f1e61] [cursor=pointer]
              - button "Sync" [pressed] [ref=f1e62] [cursor=pointer]
              - button "Async" [ref=f1e63] [cursor=pointer]
              - button "Hangfire" [ref=f1e64] [cursor=pointer]
              - button "HTTP" [ref=f1e65] [cursor=pointer]
      - group [ref=f1e66]:
        - generic "More filters" [ref=f1e67] [cursor=pointer]
      - generic [ref=f1e68]:
        - status
        - button "Run analysis" [ref=f1e69] [cursor=pointer]
  - button "Close the Blackbox panel" [ref=f1e70]
  - dialog [ref=f1e71]:
    - generic [ref=f1e72]:
      - generic [ref=f1e73]:
        - heading "Blackbox" [level=2] [ref=f1e74]
        - paragraph [ref=f1e75]: A recorder you place on a server. It is not part of any case.
      - button "Close the Blackbox panel" [ref=f1e76] [cursor=pointer]: ×
    - generic [ref=f1e77]:
      - generic [ref=f1e78]: In a nutshell Think of the black box in an aeroplane. It records quietly all the time. When something goes wrong, you open the recording and look. Unravis reads what it has recorded. It never changes your server.
      - generic [ref=f1e79]:
        - button "Place a Blackbox" [ref=f1e80] [cursor=pointer]
        - button "Scan this PC" [ref=f1e81] [cursor=pointer]
        - button "Add one by folder, share or address" [ref=f1e82] [cursor=pointer]
        - button "Start the tutorial" [ref=f1e83] [cursor=pointer]
      - paragraph [ref=f1e84]: Unravis reads your servers. It never changes them. On this PC it can start, stop, change or remove its own Blackbox, and Windows asks you first.
      - paragraph [ref=f1e85]: A recorder is the small program that watches a server's databases.
      - list "Blackbox" [ref=f1e86]:
        - listitem [ref=f1e87]:
          - generic [ref=f1e88]:
            - strong [ref=f1e89]: web-a
            - generic [ref=f1e90]: this PC
            - generic [ref=f1e91]: Nothing needs you
            - generic [ref=f1e95]: Recording
          - paragraph [ref=f1e99]: Last reading 20 Oct, 08:59. 1.3 MB of 5 GB used.
          - generic [ref=f1e101]:
            - 'button "Open status: web-a" [ref=f1e102] [cursor=pointer]': Open status
            - 'button "Open charts: web-a" [ref=f1e103] [cursor=pointer]': Open charts
          - group [ref=f1e107]:
            - generic "More about this recorder" [ref=f1e108] [cursor=pointer]
        - listitem [ref=f1e109]:
          - generic [ref=f1e110]:
            - strong [ref=f1e111]: web-b
            - generic [ref=f1e112]: another server
            - generic [ref=f1e113]: View only
            - generic [ref=f1e114]: Nothing needs you
            - generic [ref=f1e118]: Recording
          - paragraph [ref=f1e122]: Last reading 20 Oct, 08:58.
          - generic [ref=f1e124]:
            - 'button "Open status: web-b" [ref=f1e125] [cursor=pointer]': Open status
            - 'button "Open charts: web-b" [ref=f1e126] [cursor=pointer]': Open charts
          - group [ref=f1e130]:
            - generic "More about this recorder" [ref=f1e131] [cursor=pointer]
        - listitem [ref=f1e132]:
          - generic [ref=f1e133]:
            - strong [ref=f1e134]: web-old
            - generic [ref=f1e135]: another server
            - generic [ref=f1e136]: View only
            - generic [ref=f1e137]: Recorder stopped
          - paragraph [ref=f1e140]: Recording is stopped. Nothing was deleted.
          - generic [ref=f1e141]:
            - generic [ref=f1e142]:
              - 'button "Open status: web-old" [ref=f1e143] [cursor=pointer]': Open status
              - 'button "Open charts: web-old" [disabled] [ref=f1e144]': Open charts
            - paragraph [ref=f1e148]: Charts appear after the first reading, within about 15 s.
          - group [ref=f1e149]:
            - generic "More about this recorder" [ref=f1e150] [cursor=pointer]
        - listitem [ref=f1e151]:
          - generic [ref=f1e152]:
            - strong [ref=f1e153]: web-c
            - generic [ref=f1e154]: another server
            - generic [ref=f1e155]: View only
            - generic [ref=f1e156]: Disk space needs you
            - generic [ref=f1e159]: Recording
          - paragraph [ref=f1e163]: Last reading 20 Oct, 08:59. 459 KB of 5 GB used.
          - generic [ref=f1e165]:
            - 'button "Open status: web-c" [ref=f1e166] [cursor=pointer]': Open status
            - 'button "Open charts: web-c" [ref=f1e167] [cursor=pointer]': Open charts
          - group [ref=f1e171]:
            - generic "More about this recorder" [ref=f1e172] [cursor=pointer]
        - listitem [ref=f1e173]:
          - generic [ref=f1e174]:
            - strong [ref=f1e175]: web-d
            - generic [ref=f1e176]: another server
            - generic [ref=f1e177]: View only
            - generic [ref=f1e178]: Nothing needs you
            - generic [ref=f1e182]: Recording
          - paragraph [ref=f1e186]: Last reading 20 Oct, 08:59. 459 KB of 5 GB used.
          - generic [ref=f1e188]:
            - 'button "Open status: web-d" [ref=f1e189] [cursor=pointer]': Open status
            - 'button "Open charts: web-d" [ref=f1e190] [cursor=pointer]': Open charts
          - group [ref=f1e194]:
            - generic "More about this recorder" [ref=f1e195] [cursor=pointer]
        - listitem [ref=f1e196]:
          - generic [ref=f1e197]:
            - strong [ref=f1e198]: web-e
            - generic [ref=f1e199]: another server
            - generic [ref=f1e200]: View only
            - generic [ref=f1e201]: Recorder stopped
          - paragraph [ref=f1e204]: Nothing answered at http://web-e:7788. The server may be off, or the port is blocked.
          - generic [ref=f1e205]:
            - generic [ref=f1e206]:
              - 'button "Open status: web-e" [ref=f1e207] [cursor=pointer]': Open status
              - 'button "Open charts: web-e" [disabled] [ref=f1e208]': Open charts
            - paragraph [ref=f1e212]: Charts appear after the first reading.
          - group [ref=f1e213]:
            - generic "More about this recorder" [ref=f1e214] [cursor=pointer]
        - listitem [ref=f1e215]:
          - generic [ref=f1e216]:
            - strong [ref=f1e217]: web-f
            - generic [ref=f1e218]: another server
            - generic [ref=f1e219]: View only
            - generic [ref=f1e220]: Recorder stopped
          - paragraph [ref=f1e223]: 1 recording file could not be read to the end. What was read is used; the rest counts as a gap, never as zero.
          - generic [ref=f1e225]:
            - 'button "Open status: web-f" [ref=f1e226] [cursor=pointer]': Open status
            - 'button "Open charts: web-f" [ref=f1e227] [cursor=pointer]': Open charts
          - group [ref=f1e231]:
            - generic "More about this recorder" [ref=f1e232] [cursor=pointer]
        - listitem [ref=f1e233]:
          - generic [ref=f1e234]:
            - strong [ref=f1e235]: web-g
            - generic [ref=f1e236]: this PC
            - generic [ref=f1e237]: Recorder stopped
          - paragraph [ref=f1e240]: No Blackbox has been placed on this PC yet. Place one to record the host while a slowdown happens.
          - generic [ref=f1e241]:
            - generic [ref=f1e242]:
              - 'button "Open status: web-g" [ref=f1e243] [cursor=pointer]': Open status
              - 'button "Open charts: web-g" [disabled] [ref=f1e244]': Open charts
            - paragraph [ref=f1e248]: Charts appear after the first reading.
          - group [ref=f1e249]:
            - generic "More about this recorder" [ref=f1e250] [cursor=pointer]
        - listitem [ref=f1e251]:
          - generic [ref=f1e252]:
            - strong [ref=f1e253]: old-box
            - generic [ref=f1e254]: another server
            - generic [ref=f1e255]: View only
            - generic [ref=f1e256]: Recorder stopped
          - paragraph [ref=f1e259]: There is no Blackbox at E:\OldBox.
          - generic [ref=f1e260]:
            - generic [ref=f1e261]:
              - 'button "Open status: old-box" [ref=f1e262] [cursor=pointer]': Open status
              - 'button "Open charts: old-box" [disabled] [ref=f1e263]': Open charts
            - paragraph [ref=f1e267]: Charts appear after the first reading.
          - group [ref=f1e268]:
            - generic "More about this recorder" [ref=f1e269] [cursor=pointer]
  - dialog [ref=f1e270]:
    - banner [ref=f1e271]:
      - generic [ref=f1e272]:
        - 'heading "Charts: web-a" [level=2] [ref=f1e273]'
        - paragraph [ref=f1e274]: Recorded from 2026-10-20 05:00 UTC to 2026-10-20 08:59 UTC. Times are in UTC. Same counters as Perfmon. Names in brackets are what Perfmon calls them.
      - generic [ref=f1e275]:
        - 'button "Start the tutorial: this screen" [ref=f1e276] [cursor=pointer]'
        - button "Close charts" [ref=f1e277] [cursor=pointer]: ×
    - region [ref=f1e278]:
      - heading "How to read these charts" [level=3] [ref=f1e279]
      - list [ref=f1e280]:
        - listitem [ref=f1e281]: Pick a time range at the top. The newest recording is on the right.
        - listitem [ref=f1e282]: Tick the counters you want in the list, or press a question to pick them for you.
        - listitem [ref=f1e283]: Point at a chart, or touch it, to read the values. The table under the chart gives the last, average, lowest and highest.
      - button "Got it" [ref=f1e284] [cursor=pointer]
    - generic [ref=f1e285]:
      - group "Time range" [ref=f1e286]:
        - button "Last 15 min" [ref=f1e287] [cursor=pointer]
        - button "Last hour" [ref=f1e288] [cursor=pointer]
        - button "Last 6 hours" [pressed] [ref=f1e289] [cursor=pointer]
        - button "Last 24 hours" [ref=f1e290] [cursor=pointer]
        - button "Last 7 days" [ref=f1e291] [cursor=pointer]
      - group "View" [ref=f1e292]:
        - button "Charts" [ref=f1e293] [cursor=pointer]
        - button "What happened" [active] [pressed] [ref=f1e294] [cursor=pointer]
        - button "Latest compared" [ref=f1e295] [cursor=pointer]
        - button "Everything" [ref=f1e296] [cursor=pointer]
    - 'region "Charts: web-a" [ref=f1e298]':
      - paragraph [ref=f1e299]: The recorder is working normally. Nothing to do about the recorder.
      - paragraph [ref=f1e300]: This is about the recorder only. For the server itself, read the charts and the Windows events.
      - paragraph [ref=f1e301]: Nothing is recorded before 05:00 UTC, so earlier hours, such as overnight, cannot be checked here.
      - region "What this shows" [ref=f1e302]:
        - paragraph [ref=f1e303]:
          - strong [ref=f1e304]: What this shows
          - text: · Blackbox, the flight recorder, records how this server behaves.
      - heading "Recorder notes" [level=3] [ref=f1e305]
      - table [ref=f1e306]:
        - rowgroup [ref=f1e307]:
          - row [ref=f1e308]:
            - columnheader "When" [ref=f1e309]
            - columnheader "What" [ref=f1e310]
        - rowgroup [ref=f1e311]:
          - row [ref=f1e312]:
            - cell "20 Oct 08:20 UTC" [ref=f1e313]
            - 'cell "Crash dump: <img src=x onerror=alert(1)>.dmp Size 9 MB." [ref=f1e314]':
              - generic [ref=f1e317]:
                - strong [ref=f1e319]: "Crash dump: <img src=x onerror=alert(1)>.dmp"
                - generic [ref=f1e320]: Size 9 MB.
          - row [ref=f1e321]:
            - cell "20 Oct 07:20 UTC" [ref=f1e322]
            - 'cell "Crash dump: w3wp.exe.4412.dmp Program: w3wp.exe. Size 412 MB." [ref=f1e323]':
              - generic [ref=f1e326]:
                - strong [ref=f1e328]: "Crash dump: w3wp.exe.4412.dmp"
                - generic [ref=f1e329]: "Program: w3wp.exe. Size 412 MB."
          - row [ref=f1e330]:
            - cell "20 Oct 06:01 UTC" [ref=f1e331]
            - cell "The recorder started again The earlier run did not stop cleanly (power cut or forced close)." [ref=f1e332]:
              - generic [ref=f1e335]:
                - strong [ref=f1e337]: The recorder started again
                - generic [ref=f1e338]: The earlier run did not stop cleanly (power cut or forced close).
          - row [ref=f1e339]:
            - cell "20 Oct 05:59 UTC" [ref=f1e340]
            - cell "The recorder skipped samples No samples for 2 min." [ref=f1e341]:
              - generic [ref=f1e344]:
                - strong [ref=f1e346]: The recorder skipped samples
                - generic [ref=f1e347]: No samples for 2 min.
      - paragraph [ref=f1e348]: Names come from the recorded PC and are shown as plain text.
      - heading "Timeline of this time range" [level=3] [ref=f1e349]
      - paragraph [ref=f1e350]: Diamonds are crash dumps, bars are restarts, dots are Windows events and hatched blocks are time with no recording.
      - group "Timeline of this time range" [ref=f1e351]:
        - group [ref=f1e352]:
          - generic "Timeline lanes" [ref=f1e353] [cursor=pointer]
          - generic [ref=f1e354]:
            - generic [ref=f1e355]:
              - generic [ref=f1e356]: No recording
              - img "The recorder skipped samples" [ref=f1e358]
            - generic [ref=f1e359]:
              - generic [ref=f1e360]: Crash dumps
              - generic [ref=f1e361]:
                - 'img "20 Oct 08:20 UTC: Crash dump: <img src=x onerror=alert(1)>.dmp Size 9 MB." [ref=f1e362]'
                - 'img "20 Oct 07:20 UTC: Crash dump: w3wp.exe.4412.dmp Program: w3wp.exe. Size 412 MB." [ref=f1e363]'
            - generic [ref=f1e364]:
              - generic [ref=f1e365]: Restarts
              - img "Restart at 20 Oct 06:01 UTC. The recorder started again. The earlier run did not stop cleanly (power cut or forced close)." [ref=f1e367]
        - generic [ref=f1e368]:
          - generic [ref=f1e369]: Windows events
          - generic [ref=f1e370]:
            - 'img "20 Oct 06:01 UTC: Critical events from Windows" [ref=f1e371]'
            - 'img "20 Oct 07:19 UTC: Error events from Windows" [ref=f1e372]'
            - 'img "20 Oct 07:49 UTC: Warning events from Windows" [ref=f1e373]'
            - 'img "20 Oct 08:09 UTC: Warning events from Windows" [ref=f1e374]'
        - generic [ref=f1e375]:
          - generic [ref=f1e376]: 20 Oct 05:00 UTC
          - generic [ref=f1e377]: 20 Oct 09:00 UTC
      - group [ref=f1e378]:
        - heading "Windows events in this range" [level=3] [ref=f1e380] [cursor=pointer]
      - heading "Recording health" [level=3] [ref=f1e381]
      - table [ref=f1e382]:
        - rowgroup [ref=f1e383]:
          - row [ref=f1e384]:
            - rowheader "Blackbox state" [ref=f1e385]
            - 'cell "Running: Recording every 15 seconds." [ref=f1e386]'
          - row [ref=f1e388]:
            - rowheader "Samples in this range" [ref=f1e389]
            - cell "954 of about 960 (99 %)" [ref=f1e390]
          - row [ref=f1e392]:
            - rowheader "Time with no recording" [ref=f1e393]
            - cell "2 min in 1 gap" [ref=f1e394]
          - row [ref=f1e396]:
            - rowheader "Recording files" [ref=f1e397]
            - cell "4 read" [ref=f1e398]
  - main [ref=f1e400]:
    - generic [ref=f1e401]:
      - region "Zoom" [ref=f1e402]:
        - heading "Zoom" [level=2] [ref=f1e403]
        - generic [ref=f1e404]:
          - navigation "Zoom steps" [ref=f1e406]:
            - list [ref=f1e407]:
              - listitem [ref=f1e408]: 15 minutes
          - generic [ref=f1e409]:
            - button "Back" [disabled] [ref=f1e410]
            - button "Zoom in" [ref=f1e411] [cursor=pointer]
            - button "Zoom out" [disabled] [ref=f1e412]
            - button "Reset" [disabled] [ref=f1e413]
        - paragraph [ref=f1e415]:
          - strong [ref=f1e416]: Whole period
          - text: "Showing 20 Oct 08:45 to 09:00 UTC. Interval: 10 seconds (automatic)."
        - generic [ref=f1e417]:
          - paragraph [ref=f1e419]:
            - text: The strip under the chart shows the whole period, and the highlighted part is what you are looking at.
            - button "Explain in simple words" [ref=f1e420] [cursor=pointer]: "?"
          - generic [ref=f1e421]:
            - button "Earlier" [disabled] [ref=f1e422]
            - group "Zoomed to 20 Oct 08:45 to 09:00 UTC of 15 minutes." [ref=f1e423] [cursor=pointer]:
              - slider "Start of the zoomed window" [ref=f1e516]
              - slider "End of the zoomed window" [ref=f1e517]
            - button "Later" [disabled] [ref=f1e518]
        - paragraph [ref=f1e519]:
          - text: Drag across a chart to zoom in.
          - button "More about zooming" [ref=f1e520] [cursor=pointer]: "?"
        - status [ref=f1e521]: Showing 20 Oct 08:45 to 09:00 UTC.
      - generic [ref=f1e523]:
        - region "Pulse" [ref=f1e524]:
          - paragraph [ref=f1e526]:
            - text: Five headline figures and one timeline give the quick picture of the period.
            - button "Explain in simple words" [ref=f1e527] [cursor=pointer]: "?"
          - heading "Key figures" [level=2] [ref=f1e528]
          - generic [ref=f1e529]:
            - button "Requests 508 in the selected period" [ref=f1e530] [cursor=pointer]:
              - generic [ref=f1e531]: Requests
              - generic [ref=f1e532]: "508"
              - generic [ref=f1e533]: in the selected period
              - generic [aria-hidden] [ref=f1e534]: Where is it? ›
            - button "Completion 98.4% 500 completed" [ref=f1e535] [cursor=pointer]:
              - generic [ref=f1e536]: Completion
              - generic [ref=f1e537]: 98.4%
              - generic [ref=f1e538]: 500 completed
              - generic [aria-hidden] [ref=f1e539]: Where is it? ›
            - button "Observed P95 256 ms 5.0x the earlier period Observed API time (AuditCreateTime + ApiTime)" [ref=f1e540] [cursor=pointer]:
              - generic [ref=f1e541]: Observed P95
              - generic [ref=f1e542]: 256 ms
              - generic [ref=f1e543]: 5.0x the earlier period
              - generic [ref=f1e544]: Observed API time (AuditCreateTime + ApiTime)
              - generic [aria-hidden] [ref=f1e545]: Where is it? ›
            - button "4xx 0 0.0% of requests" [ref=f1e546] [cursor=pointer]:
              - generic [ref=f1e547]: 4xx
              - generic [ref=f1e548]: "0"
              - generic [ref=f1e549]: 0.0% of requests
              - generic [aria-hidden] [ref=f1e550]: Where is it? ›
            - button "5xx 0 0.0% of requests" [ref=f1e551] [cursor=pointer]:
              - generic [ref=f1e552]: 5xx
              - generic [ref=f1e553]: "0"
              - generic [ref=f1e554]: 0.0% of requests
              - generic [aria-hidden] [ref=f1e555]: Where is it? ›
          - status [ref=f1e556]: P95 is about 5 times what it was in the previous 15 minutes. The biggest rise is in Payroll.Run. Open "Where is it?" to see which operations changed most.
          - generic [ref=f1e557]:
            - paragraph [ref=f1e558]:
              - text: 6 of 506 requests (1.2%) had no final result on 20 Oct, 08:45–09:00 UTC. Of these, 6 had no recorded finish. Of all 508 requests, 2 had a timing that could not be used, so they are left out of the 506 above.
              - button "What does Incomplete request mean?" [ref=f1e560] [cursor=pointer]:
                - generic [aria-hidden] [ref=f1e561]: "?"
            - button "More detail" [ref=f1e562] [cursor=pointer]
          - region "Requests over time" [ref=f1e563]:
            - generic [ref=f1e564]:
              - heading "Requests over time Times in UTC" [level=2] [ref=f1e565]
              - generic [ref=f1e566]:
                - generic [ref=f1e567]: Requests per interval
                - generic [ref=f1e569]:
                  - text: P95 · Observed API time (AuditCreateTime + ApiTime)
                  - button "What does P95 mean?" [ref=f1e572] [cursor=pointer]:
                    - generic [aria-hidden] [ref=f1e573]: "?"
                - generic [ref=f1e574]: No timed requests between
                - generic [ref=f1e576]: Slowest request in the interval
            - paragraph [ref=f1e579]:
              - text: Bars count the requests in each interval, and with one request type chosen a line shows how slow the slower ones were.
              - button "Explain in simple words" [ref=f1e580] [cursor=pointer]: "?"
            - 'img "Requests per interval with the 95th percentile and the slowest request of each interval, in UTC. Left axis: requests per interval, whole requests. Right axis: response time in milliseconds (the P95 line and the slowest request of each interval). Bottom axis: time, in UTC." [ref=f1e582]'
        - generic [ref=f1e585]:
          - button "Where is it?" [ref=f1e586] [cursor=pointer]
          - button "All operations" [ref=f1e587] [cursor=pointer]
          - button "Add files" [ref=f1e588] [cursor=pointer]
          - paragraph [ref=f1e589]: Tap a figure, or open the ranked list of operations. Add files to bring in SQL, Redis, IIS or server logs for the same period.
        - region "Daily and hourly view" [ref=f1e590]:
          - button "Daily and hourly view ▸" [ref=f1e592] [cursor=pointer]
      - status [ref=f1e593]:
        - text: Changes stay in this tab until it closes.
        - button "Reset investigation" [ref=f1e594] [cursor=pointer]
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
> 99  |   const set = (t: string | null) => page.evaluate((v) => (v === null ? document.documentElement.removeAttribute('data-theme') : document.documentElement.setAttribute('data-theme', v)), t);
      |                                          ^ Error: page.evaluate: Target page, context or browser has been closed
  100 |   const endTransitions = () => page.evaluate(() => Promise.all(document.getAnimations().filter((a) => Number.isFinite(a.effect?.getComputedTiming().endTime ?? Infinity)).map((a) => a.finished.catch(() => undefined))));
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
```