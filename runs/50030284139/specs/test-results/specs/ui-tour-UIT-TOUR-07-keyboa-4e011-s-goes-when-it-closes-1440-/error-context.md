# Instructions

- Following Playwright test failed.
- Explain why, be concise, respect Playwright best practices.
- Provide a snippet of code with the fix, if possible.

# Test info

- Name: ui-tour.spec.ts >> UIT-TOUR-07: keyboard focus order inside the tour, and where focus goes when it closes (1440)
- Location: specs/ui-tour.spec.ts:398:7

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
      - button "Patterns" [ref=e14] [cursor=pointer]
      - button "Ledger" [ref=e15] [cursor=pointer]
      - button "Export" [ref=e16] [cursor=pointer]
      - button "Add files" [ref=e17] [cursor=pointer]
    - generic [ref=e18]:
      - generic [ref=e19]:
        - generic "Demo data. Reference time 20 Oct 09:00:00 UTC" [ref=e20]: Demo data
        - generic [ref=e21]:
          - text: Data reference time
          - time [ref=e22]: 20 Oct 09:00:00 UTC
        - 'button "Audit sources: 2 sources" [ref=e23] [cursor=pointer]':
          - generic [ref=e25]: 2 sources
      - generic [ref=e26]:
        - generic [ref=e27] [cursor=pointer]:
          - checkbox "Explain simply" [ref=e28]
          - generic [ref=e29]: Explain simply
        - button "Blackbox" [expanded] [ref=e30] [cursor=pointer]
        - button "Servers" [ref=e31] [cursor=pointer]
        - button "AI access" [ref=e32] [cursor=pointer]
        - button "Glossary" [ref=e33] [cursor=pointer]
        - generic "Every time on screen, and every time you type, is in this zone" [ref=e34]:
          - generic [ref=e35]: Times in
          - combobox "Show and type times in" [ref=e36]:
            - option "London"
            - option "Dublin"
            - option "UTC" [selected]
            - option "India"
            - option "Australia (Sydney)"
            - option "Dubai"
            - option "New York"
            - option "This computer (UTC)"
        - 'button "Theme: auto. Change theme" [ref=e37] [cursor=pointer]'
  - region "Scope" [ref=e41]:
    - generic [ref=e42]:
      - region "Comparison settings" [ref=e43]:
        - generic [ref=e44]:
          - group "Quick ranges" [ref=e45]:
            - generic [ref=e46]:
              - text: Range
              - button "What does Time window mean?" [ref=e48] [cursor=pointer]:
                - generic [aria-hidden] [ref=e49]: "?"
            - button "Last 15 min" [pressed] [ref=e50] [cursor=pointer]
            - button "Last hour" [ref=e51] [cursor=pointer]
            - button "Last 4 hours" [ref=e52] [cursor=pointer]
            - button "Last 24 hours" [ref=e53] [cursor=pointer]
            - button "Last 7 days" [ref=e54] [cursor=pointer]
          - group "Request type" [ref=e55]:
            - generic [ref=e56]:
              - text: Type
              - button "What does Synchronous mean?" [ref=e58] [cursor=pointer]:
                - generic [aria-hidden] [ref=e59]: "?"
            - generic [ref=e60]:
              - button "All" [ref=e61] [cursor=pointer]
              - button "Sync" [pressed] [ref=e62] [cursor=pointer]
              - button "Async" [ref=e63] [cursor=pointer]
              - button "Hangfire" [ref=e64] [cursor=pointer]
              - button "HTTP" [ref=e65] [cursor=pointer]
      - group [ref=e66]:
        - generic "More filters" [ref=e67] [cursor=pointer]
      - generic [ref=e68]:
        - status
        - button "Run analysis" [ref=e69] [cursor=pointer]
  - button "Close the Blackbox panel" [ref=e70]
  - dialog [ref=e71]:
    - generic [ref=e72]:
      - generic [ref=e73]:
        - heading "Blackbox" [level=2] [ref=e74]
        - paragraph [ref=e75]: A recorder you place on a server. It is not part of any case.
      - button "Close the Blackbox panel" [ref=e76] [cursor=pointer]: ×
    - generic [ref=e77]:
      - generic [ref=e78]: In a nutshell Think of the black box in an aeroplane. It records quietly all the time. When something goes wrong, you open the recording and look. Unravis reads what it has recorded. It never changes your server.
      - generic [ref=e79]:
        - button "Place a Blackbox" [ref=e80] [cursor=pointer]
        - button "Scan this PC" [ref=e81] [cursor=pointer]
        - button "Add one by folder, share or address" [ref=e82] [cursor=pointer]
        - button "Start the tutorial" [ref=e83] [cursor=pointer]
      - paragraph [ref=e84]: Unravis reads your servers. It never changes them. On this PC it can start, stop, change or remove its own Blackbox, and Windows asks you first.
      - paragraph [ref=e85]: A recorder is the small program that watches a server's databases.
      - list "Blackbox" [ref=e86]:
        - listitem [ref=e87]:
          - generic [ref=e88]:
            - strong [ref=e89]: web-a
            - generic [ref=e90]: this PC
            - generic [ref=e91]: Nothing needs you
            - generic [ref=e95]: Recording
          - paragraph [ref=e99]: Last reading 20 Oct, 08:59. 1.3 MB of 5 GB used.
          - generic [ref=e101]:
            - 'button "Open status: web-a" [ref=e102] [cursor=pointer]': Open status
            - 'button "Open charts: web-a" [ref=e103] [cursor=pointer]': Open charts
          - group [ref=e107]:
            - generic "More about this recorder" [ref=e108] [cursor=pointer]
        - listitem [ref=e109]:
          - generic [ref=e110]:
            - strong [ref=e111]: web-b
            - generic [ref=e112]: another server
            - generic [ref=e113]: View only
            - generic [ref=e114]: Nothing needs you
            - generic [ref=e118]: Recording
          - paragraph [ref=e122]: Last reading 20 Oct, 08:58.
          - generic [ref=e124]:
            - 'button "Open status: web-b" [ref=e125] [cursor=pointer]': Open status
            - 'button "Open charts: web-b" [ref=e126] [cursor=pointer]': Open charts
          - group [ref=e130]:
            - generic "More about this recorder" [ref=e131] [cursor=pointer]
        - listitem [ref=e132]:
          - generic [ref=e133]:
            - strong [ref=e134]: web-old
            - generic [ref=e135]: another server
            - generic [ref=e136]: View only
            - generic [ref=e137]: Recorder stopped
          - paragraph [ref=e140]: Recording is stopped. Nothing was deleted.
          - generic [ref=e141]:
            - generic [ref=e142]:
              - 'button "Open status: web-old" [ref=e143] [cursor=pointer]': Open status
              - 'button "Open charts: web-old" [disabled] [ref=e144]': Open charts
            - paragraph [ref=e148]: Charts appear after the first reading, within about 15 s.
          - group [ref=e149]:
            - generic "More about this recorder" [ref=e150] [cursor=pointer]
        - listitem [ref=e151]:
          - generic [ref=e152]:
            - strong [ref=e153]: web-c
            - generic [ref=e154]: another server
            - generic [ref=e155]: View only
            - generic [ref=e156]: Disk space needs you
            - generic [ref=e159]: Recording
          - paragraph [ref=e163]: Last reading 20 Oct, 08:59. 459 KB of 5 GB used.
          - generic [ref=e165]:
            - 'button "Open status: web-c" [ref=e166] [cursor=pointer]': Open status
            - 'button "Open charts: web-c" [ref=e167] [cursor=pointer]': Open charts
          - group [ref=e171]:
            - generic "More about this recorder" [ref=e172] [cursor=pointer]
        - listitem [ref=e173]:
          - generic [ref=e174]:
            - strong [ref=e175]: web-d
            - generic [ref=e176]: another server
            - generic [ref=e177]: View only
            - generic [ref=e178]: Nothing needs you
            - generic [ref=e182]: Recording
          - paragraph [ref=e186]: Last reading 20 Oct, 08:59. 459 KB of 5 GB used.
          - generic [ref=e188]:
            - 'button "Open status: web-d" [ref=e189] [cursor=pointer]': Open status
            - 'button "Open charts: web-d" [ref=e190] [cursor=pointer]': Open charts
          - group [ref=e194]:
            - generic "More about this recorder" [ref=e195] [cursor=pointer]
        - listitem [ref=e196]:
          - generic [ref=e197]:
            - strong [ref=e198]: web-e
            - generic [ref=e199]: another server
            - generic [ref=e200]: View only
            - generic [ref=e201]: Recorder stopped
          - paragraph [ref=e204]: Nothing answered at http://web-e:7788. The server may be off, or the port is blocked.
          - generic [ref=e205]:
            - generic [ref=e206]:
              - 'button "Open status: web-e" [ref=e207] [cursor=pointer]': Open status
              - 'button "Open charts: web-e" [disabled] [ref=e208]': Open charts
            - paragraph [ref=e212]: Charts appear after the first reading.
          - group [ref=e213]:
            - generic "More about this recorder" [ref=e214] [cursor=pointer]
        - listitem [ref=e215]:
          - generic [ref=e216]:
            - strong [ref=e217]: web-f
            - generic [ref=e218]: another server
            - generic [ref=e219]: View only
            - generic [ref=e220]: Recorder stopped
          - paragraph [ref=e223]: 1 recording file could not be read to the end. What was read is used; the rest counts as a gap, never as zero.
          - generic [ref=e225]:
            - 'button "Open status: web-f" [ref=e226] [cursor=pointer]': Open status
            - 'button "Open charts: web-f" [ref=e227] [cursor=pointer]': Open charts
          - group [ref=e231]:
            - generic "More about this recorder" [ref=e232] [cursor=pointer]
        - listitem [ref=e233]:
          - generic [ref=e234]:
            - strong [ref=e235]: web-g
            - generic [ref=e236]: this PC
            - generic [ref=e237]: Recorder stopped
          - paragraph [ref=e240]: No Blackbox has been placed on this PC yet. Place one to record the host while a slowdown happens.
          - generic [ref=e241]:
            - generic [ref=e242]:
              - 'button "Open status: web-g" [ref=e243] [cursor=pointer]': Open status
              - 'button "Open charts: web-g" [disabled] [ref=e244]': Open charts
            - paragraph [ref=e248]: Charts appear after the first reading.
          - group [ref=e249]:
            - generic "More about this recorder" [ref=e250] [cursor=pointer]
        - listitem [ref=e251]:
          - generic [ref=e252]:
            - strong [ref=e253]: old-box
            - generic [ref=e254]: another server
            - generic [ref=e255]: View only
            - generic [ref=e256]: Recorder stopped
          - paragraph [ref=e259]: There is no Blackbox at E:\OldBox.
          - generic [ref=e260]:
            - generic [ref=e261]:
              - 'button "Open status: old-box" [ref=e262] [cursor=pointer]': Open status
              - 'button "Open charts: old-box" [disabled] [ref=e263]': Open charts
            - paragraph [ref=e267]: Charts appear after the first reading.
          - group [ref=e268]:
            - generic "More about this recorder" [ref=e269] [cursor=pointer]
  - dialog [ref=e270]:
    - banner [ref=e271]:
      - generic [ref=e272]:
        - 'heading "Charts: web-a" [level=2] [ref=e273]'
        - paragraph [ref=e274]: Recorded from 2026-10-20 05:00 UTC to 2026-10-20 08:59 UTC. Times are in UTC. Same counters as Perfmon. Names in brackets are what Perfmon calls them.
      - generic [ref=e275]:
        - 'button "Start the tutorial: this screen" [ref=e276] [cursor=pointer]'
        - button "Close charts" [ref=e277] [cursor=pointer]: ×
    - region [ref=e278]:
      - heading "How to read these charts" [level=3] [ref=e279]
      - list [ref=e280]:
        - listitem [ref=e281]: Pick a time range at the top. The newest recording is on the right.
        - listitem [ref=e282]: Tick the counters you want in the list, or press a question to pick them for you.
        - listitem [ref=e283]: Point at a chart, or touch it, to read the values. The table under the chart gives the last, average, lowest and highest.
      - button "Got it" [ref=e284] [cursor=pointer]
    - generic [ref=e285]:
      - group "Time range" [ref=e286]:
        - button "Last 15 min" [ref=e287] [cursor=pointer]
        - button "Last hour" [ref=e288] [cursor=pointer]
        - button "Last 6 hours" [pressed] [ref=e289] [cursor=pointer]
        - button "Last 24 hours" [ref=e290] [cursor=pointer]
        - button "Last 7 days" [ref=e291] [cursor=pointer]
      - group "View" [ref=e292]:
        - button "Charts" [ref=e293] [cursor=pointer]
        - button "What happened" [pressed] [ref=e294] [cursor=pointer]
        - button "Latest compared" [ref=e295] [cursor=pointer]
        - button "Everything" [ref=e296] [cursor=pointer]
    - 'region "Charts: web-a" [ref=e298]':
      - paragraph [ref=e299]: The recorder is working normally. Nothing to do about the recorder.
      - paragraph [ref=e300]: This is about the recorder only. For the server itself, read the charts and the Windows events.
      - paragraph [ref=e301]: Nothing is recorded before 05:00 UTC, so earlier hours, such as overnight, cannot be checked here.
      - region "What this shows" [ref=e302]:
        - paragraph [ref=e303]:
          - strong [ref=e304]: What this shows
          - text: · Blackbox, the flight recorder, records how this server behaves.
        - paragraph [ref=e305]: Held back means the recorder skipped one reading on purpose so it would not slow your server.
      - heading "Recorder notes" [level=3] [ref=e306]
      - paragraph [ref=e307]:
        - strong [ref=e308]: 2 readings were held back.
      - list "Held back, by reason" [ref=e309]:
        - listitem [ref=e310]:
          - generic [ref=e311]: "recorder at its limit: 1"
        - listitem [ref=e312]:
          - generic [ref=e313]: "will retry: 1"
      - group [ref=e315]:
        - generic "Normal gaps, by design on purpose Hide Some readings are taken less often by design, so gaps in them are normal." [ref=e316] [cursor=pointer]:
          - generic [ref=e317]:
            - generic [ref=e318]: Normal gaps, by design
            - generic [ref=e319]: on purpose
            - generic [ref=e320]: Hide
          - generic [ref=e321]: Some readings are taken less often by design, so gaps in them are normal.
        - list [ref=e322]:
          - listitem [ref=e323]:
            - strong [ref=e324]: Server details
            - generic [ref=e325]: once an hour
          - listitem [ref=e326]:
            - strong [ref=e327]: Watched programs’ processor and memory
            - generic [ref=e328]: every 15 minutes
      - table [ref=e329]:
        - rowgroup [ref=e330]:
          - row [ref=e331]:
            - columnheader "When" [ref=e332]
            - columnheader "What" [ref=e333]
        - rowgroup [ref=e334]:
          - row [ref=e335]:
            - cell "20 Oct 08:20 UTC" [ref=e336]
            - 'cell "Crash dump: <img src=x onerror=alert(1)>.dmp Size 9 MB." [ref=e337]':
              - generic [ref=e340]:
                - strong [ref=e342]: "Crash dump: <img src=x onerror=alert(1)>.dmp"
                - generic [ref=e343]: Size 9 MB.
          - row [ref=e344]:
            - cell "20 Oct 08:20 UTC" [ref=e345]
            - 'cell "Held back: Watched program activity will retry What does this mean?" [ref=e346]':
              - generic [ref=e350]:
                - strong [ref=e351]: "Held back: Watched program activity"
                - generic [ref=e352]: will retry
                - button "What does this mean?" [ref=e353] [cursor=pointer]: "?"
          - row [ref=e354]:
            - cell "20 Oct 08:10 UTC" [ref=e355]
            - 'cell "Held back: Web server processes recorder at its limit What does this mean?" [ref=e356]':
              - generic [ref=e360]:
                - strong [ref=e361]: "Held back: Web server processes"
                - generic [ref=e362]: recorder at its limit
                - button "What does this mean?" [ref=e363] [cursor=pointer]: "?"
          - row [ref=e364]:
            - cell "20 Oct 07:20 UTC" [ref=e365]
            - 'cell "Crash dump: w3wp.exe.4412.dmp Program: w3wp.exe. Size 412 MB." [ref=e366]':
              - generic [ref=e369]:
                - strong [ref=e371]: "Crash dump: w3wp.exe.4412.dmp"
                - generic [ref=e372]: "Program: w3wp.exe. Size 412 MB."
          - row [ref=e373]:
            - cell "20 Oct 06:01 UTC" [ref=e374]
            - cell "The recorder started again The earlier run did not stop cleanly (power cut or forced close)." [ref=e375]:
              - generic [ref=e378]:
                - strong [ref=e380]: The recorder started again
                - generic [ref=e381]: The earlier run did not stop cleanly (power cut or forced close).
          - row [ref=e382]:
            - cell "20 Oct 05:59 UTC" [ref=e383]
            - cell "The recorder skipped samples No samples for 2 min." [ref=e384]:
              - generic [ref=e387]:
                - strong [ref=e389]: The recorder skipped samples
                - generic [ref=e390]: No samples for 2 min.
      - paragraph [ref=e391]: Names come from the recorded PC and are shown as plain text.
      - heading "Timeline of this time range" [level=3] [ref=e392]
      - paragraph [ref=e393]: Diamonds are crash dumps, bars are restarts, dots are Windows events and hatched blocks are time with no recording.
      - group "Timeline of this time range" [ref=e394]:
        - group [ref=e395]:
          - generic "Timeline lanes" [ref=e396] [cursor=pointer]
          - generic [ref=e397]:
            - generic [ref=e398]:
              - generic [ref=e399]: No recording
              - img "The recorder skipped samples" [ref=e401]
            - generic [ref=e402]:
              - generic [ref=e403]: Crash dumps
              - generic [ref=e404]:
                - 'img "20 Oct 08:20 UTC: Crash dump: <img src=x onerror=alert(1)>.dmp Size 9 MB." [ref=e405]'
                - 'img "20 Oct 07:20 UTC: Crash dump: w3wp.exe.4412.dmp Program: w3wp.exe. Size 412 MB." [ref=e406]'
            - generic [ref=e407]:
              - generic [ref=e408]: Restarts
              - img "Restart at 20 Oct 06:01 UTC. The recorder started again. The earlier run did not stop cleanly (power cut or forced close)." [ref=e410]
        - generic [ref=e411]:
          - generic [ref=e412]: Windows events
          - generic [ref=e413]:
            - 'img "20 Oct 06:01 UTC: Critical events from Windows" [ref=e414]'
            - 'img "20 Oct 07:19 UTC: Error events from Windows" [ref=e415]'
            - 'img "20 Oct 07:49 UTC: Warning events from Windows" [ref=e416]'
            - 'img "20 Oct 08:09 UTC: Warning events from Windows" [ref=e417]'
        - generic [ref=e418]:
          - generic [ref=e419]: 20 Oct 05:00 UTC
          - generic [ref=e420]: 20 Oct 09:00 UTC
      - group [ref=e421]:
        - heading "Windows events in this range" [level=3] [ref=e423] [cursor=pointer]
      - heading "Recording health" [level=3] [ref=e424]
      - table [ref=e425]:
        - rowgroup [ref=e426]:
          - row [ref=e427]:
            - rowheader "Blackbox state" [ref=e428]
            - 'cell "Running: Recording every 15 seconds." [ref=e429]'
          - row [ref=e431]:
            - rowheader "Samples in this range" [ref=e432]
            - cell "954 of about 960 (99 %)" [ref=e433]
          - row [ref=e435]:
            - rowheader "Time with no recording" [ref=e436]
            - cell "2 min in 1 gap" [ref=e437]
          - row [ref=e439]:
            - rowheader "Recording files" [ref=e440]
            - cell "4 read" [ref=e441]
    - dialog [ref=e444]:
      - generic [ref=e445]:
        - paragraph [ref=e446]: 2 of 3
        - heading "Spot normal gaps" [level=2] [ref=e447]
        - paragraph [ref=e448]: Some readings are taken less often on purpose, so gaps between them are normal.
      - generic [ref=e449]:
        - button "Back" [active] [ref=e450] [cursor=pointer]
        - button "Next" [ref=e451] [cursor=pointer]
        - button "Skip tour" [ref=e452] [cursor=pointer]
      - paragraph [ref=e453]: 2 of 3. Spot normal gaps. Some readings are taken less often on purpose, so gaps between them are normal.
  - main [ref=e454]:
    - generic [ref=e455]:
      - region "Zoom" [ref=e456]:
        - heading "Zoom" [level=2] [ref=e457]
        - generic [ref=e458]:
          - navigation "Zoom steps" [ref=e460]:
            - list [ref=e461]:
              - listitem [ref=e462]: 15 minutes
          - generic [ref=e463]:
            - button "Back" [disabled] [ref=e464]
            - button "Zoom in" [ref=e465] [cursor=pointer]
            - button "Zoom out" [disabled] [ref=e466]
            - button "Reset" [disabled] [ref=e467]
        - paragraph [ref=e469]:
          - strong [ref=e470]: Whole period
          - text: "Showing 20 Oct 08:45 to 09:00 UTC. Interval: 10 seconds (automatic)."
        - generic [ref=e471]:
          - paragraph [ref=e473]:
            - text: The strip under the chart shows the whole period, and the highlighted part is what you are looking at.
            - button "Explain in simple words" [ref=e474] [cursor=pointer]: "?"
          - generic [ref=e475]:
            - button "Earlier" [disabled] [ref=e476]
            - group "Zoomed to 20 Oct 08:45 to 09:00 UTC of 15 minutes." [ref=e477] [cursor=pointer]:
              - slider "Start of the zoomed window" [ref=e570]
              - slider "End of the zoomed window" [ref=e571]
            - button "Later" [disabled] [ref=e572]
        - paragraph [ref=e573]:
          - text: Drag across a chart to zoom in.
          - button "More about zooming" [ref=e574] [cursor=pointer]: "?"
        - status [ref=e575]: Showing 20 Oct 08:45 to 09:00 UTC.
      - generic [ref=e577]:
        - region "Pulse" [ref=e578]:
          - paragraph [ref=e580]:
            - text: Five headline figures and one timeline give the quick picture of the period.
            - button "Explain in simple words" [ref=e581] [cursor=pointer]: "?"
          - heading "Key figures" [level=2] [ref=e582]
          - generic [ref=e583]:
            - button "Requests 508 in the selected period" [ref=e584] [cursor=pointer]:
              - generic [ref=e585]: Requests
              - generic [ref=e586]: "508"
              - generic [ref=e587]: in the selected period
              - generic [aria-hidden] [ref=e588]: Where is it? ›
            - button "Completion 98.4% 500 completed" [ref=e589] [cursor=pointer]:
              - generic [ref=e590]: Completion
              - generic [ref=e591]: 98.4%
              - generic [ref=e592]: 500 completed
              - generic [aria-hidden] [ref=e593]: Where is it? ›
            - button "Observed P95 256 ms 5.0x the earlier period Observed API time (AuditCreateTime + ApiTime)" [ref=e594] [cursor=pointer]:
              - generic [ref=e595]: Observed P95
              - generic [ref=e596]: 256 ms
              - generic [ref=e597]: 5.0x the earlier period
              - generic [ref=e598]: Observed API time (AuditCreateTime + ApiTime)
              - generic [aria-hidden] [ref=e599]: Where is it? ›
            - button "4xx 0 0.0% of requests" [ref=e600] [cursor=pointer]:
              - generic [ref=e601]: 4xx
              - generic [ref=e602]: "0"
              - generic [ref=e603]: 0.0% of requests
              - generic [aria-hidden] [ref=e604]: Where is it? ›
            - button "5xx 0 0.0% of requests" [ref=e605] [cursor=pointer]:
              - generic [ref=e606]: 5xx
              - generic [ref=e607]: "0"
              - generic [ref=e608]: 0.0% of requests
              - generic [aria-hidden] [ref=e609]: Where is it? ›
          - status [ref=e610]: P95 is about 5 times what it was in the previous 15 minutes. The biggest rise is in Payroll.Run. Open "Where is it?" to see which operations changed most.
          - generic [ref=e611]:
            - paragraph [ref=e612]:
              - text: 6 of 506 requests (1.2%) had no final result on 20 Oct, 08:45–09:00 UTC. Of these, 6 had no recorded finish. Of all 508 requests, 2 had a timing that could not be used, so they are left out of the 506 above.
              - button "What does Incomplete request mean?" [ref=e614] [cursor=pointer]:
                - generic [aria-hidden] [ref=e615]: "?"
            - button "More detail" [ref=e616] [cursor=pointer]
          - region "Requests over time" [ref=e617]:
            - generic [ref=e618]:
              - heading "Requests over time Times in UTC" [level=2] [ref=e619]
              - generic [ref=e620]:
                - generic [ref=e621]: Requests per interval
                - generic [ref=e623]:
                  - text: P95 · Observed API time (AuditCreateTime + ApiTime)
                  - button "What does P95 mean?" [ref=e626] [cursor=pointer]:
                    - generic [aria-hidden] [ref=e627]: "?"
                - generic [ref=e628]: No timed requests between
                - generic [ref=e630]: Slowest request in the interval
            - paragraph [ref=e633]:
              - text: Bars count the requests in each interval, and with one request type chosen a line shows how slow the slower ones were.
              - button "Explain in simple words" [ref=e634] [cursor=pointer]: "?"
            - 'img "Requests per interval with the 95th percentile and the slowest request of each interval, in UTC. Left axis: requests per interval, whole requests. Right axis: response time in milliseconds (the P95 line and the slowest request of each interval). Bottom axis: time, in UTC." [ref=e636]'
        - generic [ref=e639]:
          - button "Where is it?" [ref=e640] [cursor=pointer]
          - button "All operations" [ref=e641] [cursor=pointer]
          - button "Add files" [ref=e642] [cursor=pointer]
          - paragraph [ref=e643]: Tap a figure, or open the ranked list of operations. Add files to bring in SQL, Redis, IIS or server logs for the same period.
        - region "Daily and hourly view" [ref=e644]:
          - button "Daily and hourly view ▸" [ref=e646] [cursor=pointer]
      - status [ref=e647]:
        - text: Changes stay in this tab until it closes.
        - button "Reset investigation" [ref=e648] [cursor=pointer]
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