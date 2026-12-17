# Instructions

- Following Playwright test failed.
- Explain why, be concise, respect Playwright best practices.
- Provide a snippet of code with the fix, if possible.

# Test info

- Name: bb-charts-iislog.spec.ts >> BL-AUD-076 IIS request logs: one card per website, busiest first, with its strips, picker and quick lines
- Location: specs/bb-charts-iislog.spec.ts:35:5

# Error details

```
Test timeout of 60000ms exceeded.
```

```
Error: locator.click: Test timeout of 60000ms exceeded.
Call log:
  - waiting for locator('dialog.bbc[open]').getByTestId('bb-iislog').locator('article[data-site="W3SVC12"] [data-testid="bb-iislog-usual"]')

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
      - button "Close charts" [ref=e276] [cursor=pointer]: ×
    - region [ref=e277]:
      - heading "How to read these charts" [level=3] [ref=e278]
      - list [ref=e279]:
        - listitem [ref=e280]: Pick a time range at the top. The newest recording is on the right.
        - listitem [ref=e281]: Tick the counters you want in the list, or press a question to pick them for you.
        - listitem [ref=e282]: Point at a chart, or touch it, to read the values. The table under the chart gives the last, average, lowest and highest.
      - button "Got it" [ref=e283] [cursor=pointer]
    - generic [ref=e284]:
      - group "Time range" [ref=e285]:
        - button "Last 15 min" [ref=e286] [cursor=pointer]
        - button "Last hour" [ref=e287] [cursor=pointer]
        - button "Last 6 hours" [pressed] [ref=e288] [cursor=pointer]
        - button "Last 24 hours" [ref=e289] [cursor=pointer]
        - button "Last 7 days" [ref=e290] [cursor=pointer]
      - group "View" [ref=e291]:
        - button "Charts" [pressed] [ref=e292] [cursor=pointer]
        - button "What happened" [ref=e293] [cursor=pointer]
        - button "Latest compared" [ref=e294] [cursor=pointer]
        - button "Everything" [ref=e295] [cursor=pointer]
      - generic [ref=e296]:
        - generic [aria-hidden] [ref=e297]: Scale
        - group "Scale" [ref=e298]:
          - button "Normal" [pressed] [ref=e299] [cursor=pointer]
          - button "Log (x10 steps)" [ref=e300] [cursor=pointer]
      - group "Zoom" [ref=e301]:
        - button "Earlier" [ref=e302] [cursor=pointer]
        - button "Later" [ref=e303] [cursor=pointer]
        - button "Zoom in" [ref=e304] [cursor=pointer]
        - button "Zoom out" [ref=e305] [cursor=pointer]
    - generic [ref=e306]:
      - complementary [ref=e307]:
        - group "What to chart" [ref=e308]:
          - button "Counters" [pressed] [ref=e309] [cursor=pointer]
          - button "Busiest programs" [ref=e310] [cursor=pointer]
        - generic [ref=e311]:
          - strong [ref=e312]: Quick questions
          - button "Is the processor busy?" [ref=e313] [cursor=pointer]
          - button "Is memory running out?" [ref=e314] [cursor=pointer]
          - button "Is the disk slow?" [ref=e315] [cursor=pointer]
          - button "Is the network struggling?" [ref=e316] [cursor=pointer]
          - button "Are web requests waiting?" [ref=e317] [cursor=pointer]
          - button "Did Windows report problems?" [ref=e318] [cursor=pointer]
        - group "IIS request logs" [ref=e319]:
          - button "Only slow-or-failing lines" [ref=e320] [cursor=pointer]
        - searchbox "Find a counter" [ref=e321]: W3SVC12
        - generic [ref=e322]:
          - button "Default set" [ref=e323] [cursor=pointer]
          - button "Clear" [ref=e324] [cursor=pointer]
        - group "Counters to show" [ref=e325]:
          - group [ref=e326]:
            - generic "IIS request logs 19" [ref=e327] [cursor=pointer]
            - group [ref=e328]:
              - generic "Site 12 19" [ref=e329] [cursor=pointer]
              - generic "Requests logged in each reading." [ref=e330] [cursor=pointer]:
                - checkbox "Requests" [ref=e331]
                - generic [ref=e332]: Requests
              - generic "Requests that worked (2xx)." [ref=e333] [cursor=pointer]:
                - checkbox "Succeeded (2xx)" [ref=e334]
                - generic [ref=e335]: Succeeded (2xx)
              - generic "Requests sent on to another address (3xx)." [ref=e336] [cursor=pointer]:
                - checkbox "Redirected (3xx)" [ref=e337]
                - generic [ref=e338]: Redirected (3xx)
              - generic "Requests the server refused because of what the visitor asked for (4xx)." [ref=e339] [cursor=pointer]:
                - checkbox "Visitor errors (4xx)" [ref=e340]
                - generic [ref=e341]: Visitor errors (4xx)
              - generic "Requests the server answered with an error (5xx)." [ref=e342] [cursor=pointer]:
                - checkbox "Server errors (5xx)" [ref=e343]
                - generic [ref=e344]: Server errors (5xx)
              - generic "Requests that got an internal server error (500)." [ref=e345] [cursor=pointer]:
                - checkbox "Error 500" [ref=e346]
                - generic [ref=e347]: Error 500
              - generic "Requests that got a bad gateway error (502)." [ref=e348] [cursor=pointer]:
                - checkbox "Bad gateway (502)" [ref=e349]
                - generic [ref=e350]: Bad gateway (502)
              - generic "Requests that got a service unavailable error (503)." [ref=e351] [cursor=pointer]:
                - checkbox "Unavailable (503)" [ref=e352]
                - generic [ref=e353]: Unavailable (503)
              - generic "Requests that got a gateway timeout (504)." [ref=e354] [cursor=pointer]:
                - checkbox "Gateway timeout (504)" [ref=e355]
                - generic [ref=e356]: Gateway timeout (504)
              - generic "Requests that took longer than 1 second." [ref=e357] [cursor=pointer]:
                - checkbox "Slower than 1 second" [ref=e358]
                - generic [ref=e359]: Slower than 1 second
              - generic "Requests that took longer than 5 seconds." [ref=e360] [cursor=pointer]:
                - checkbox "Slower than 5 seconds" [ref=e361]
                - generic [ref=e362]: Slower than 5 seconds
              - generic "Requests that took longer than 30 seconds." [ref=e363] [cursor=pointer]:
                - checkbox "Slower than 30 seconds" [ref=e364]
                - generic [ref=e365]: Slower than 30 seconds
              - generic "Half of the timed requests were quicker than this (median of time-taken)." [ref=e366] [cursor=pointer]:
                - checkbox "Typical request" [ref=e367]
                - generic [ref=e368]: Typical request
              - generic "95 of 100 requests were quicker. The line shows at most this long (95th percentile of time-taken)." [ref=e369] [cursor=pointer]:
                - checkbox "Slowest 5%" [ref=e370]
                - generic [ref=e371]: Slowest 5%
              - generic "99 of 100 requests were quicker. The line shows at most this long (99th percentile of time-taken)." [ref=e372] [cursor=pointer]:
                - checkbox "Slowest 1%" [ref=e373]
                - generic [ref=e374]: Slowest 1%
              - generic "The longest time-taken in each reading." [ref=e375] [cursor=pointer]:
                - checkbox "Slowest request" [active] [ref=e376]
                - generic [ref=e377]: Slowest request
              - generic "Requests whose log line had a time-taken value." [ref=e378] [cursor=pointer]:
                - checkbox "Requests with a time" [ref=e379]
                - generic [ref=e380]: Requests with a time
              - generic "Log lines the recorder could not read." [ref=e381] [cursor=pointer]:
                - checkbox "Lines not read" [ref=e382]
                - generic [ref=e383]: Lines not read
              - generic "Size of the log the recorder has not read yet." [ref=e384] [cursor=pointer]:
                - checkbox "Log not read yet" [ref=e385]
                - generic [ref=e386]: Log not read yet
      - 'region "Charts: web-a" [ref=e387]':
        - 'img "Line chart for web-a. Lines: Processor busy (% Processor Time), Memory available (Available Bytes), Disk time per transfer (Avg. Disk sec/Transfer), Disk queue (Current Disk Queue Length). The table under the chart gives the numbers." [ref=e388]':
          - generic [aria-hidden]:
            - list:
              - listitem:
                - generic: Processor busy (% Processor Time)
            - list:
              - listitem:
                - generic: Memory available (Available Bytes)
            - list:
              - listitem:
                - generic: Disk time per transfer (Avg. Disk sec/Transfer)
            - list:
              - listitem:
                - generic: Disk queue (Current Disk Queue Length)
        - paragraph [ref=e392]: Each point is the average over 30 s. The recorder reads every 15 s. One gap in the recording is shaded. Scroll or drag the bar under the chart to zoom, or use the zoom buttons. Figures in the table follow the zoom.
        - table [ref=e393]:
          - caption [ref=e394]: Click a row to mark its line on the chart.
          - rowgroup [ref=e395]:
            - row [ref=e396]:
              - columnheader [ref=e397]
              - columnheader "Counter" [ref=e398]
              - columnheader "Last" [ref=e399]
              - columnheader "Average" [ref=e400]
              - columnheader "Lowest" [ref=e401]
              - columnheader "Highest" [ref=e402]
              - columnheader "Highest at" [ref=e403]
              - columnheader [ref=e404]
          - rowgroup [ref=e405]:
            - row [ref=e406]:
              - cell [ref=e407]
              - rowheader [ref=e409]:
                - button "Processor busy (% Processor Time)" [ref=e410] [cursor=pointer]
              - cell "24 %" [ref=e411]
              - cell "28.4 %" [ref=e412]
              - cell "24 %" [ref=e413]
              - cell "94 %" [ref=e414]
              - cell "20 Oct 07:39 UTC" [ref=e415]
              - cell [ref=e416]:
                - button "Stop showing Processor busy (% Processor Time)" [ref=e417] [cursor=pointer]: ×
            - row [ref=e418]:
              - cell [ref=e419]
              - rowheader [ref=e421]:
                - button "Memory available (Available Bytes)" [ref=e422] [cursor=pointer]
              - cell "5.4 GB" [ref=e423]
              - cell "5.29 GB" [ref=e424]
              - cell "3.65 GB" [ref=e425]
              - cell "5.4 GB" [ref=e426]
              - cell "20 Oct 05:00 UTC" [ref=e427]
              - cell [ref=e428]:
                - button "Stop showing Memory available (Available Bytes)" [ref=e429] [cursor=pointer]: ×
            - row [ref=e430]:
              - cell [ref=e431]
              - rowheader [ref=e433]:
                - button "Disk time per transfer (Avg. Disk sec/Transfer)" [ref=e434] [cursor=pointer]
              - cell "3.44 ms" [ref=e435]
              - cell "4.74 ms" [ref=e436]
              - cell "3.44 ms" [ref=e437]
              - cell "24.1 ms" [ref=e438]
              - cell "20 Oct 07:39 UTC" [ref=e439]
              - cell [ref=e440]:
                - button "Stop showing Disk time per transfer (Avg. Disk sec/Transfer)" [ref=e441] [cursor=pointer]: ×
            - row [ref=e442]:
              - cell [ref=e443]
              - rowheader [ref=e445]:
                - button "Disk queue (Current Disk Queue Length)" [ref=e446] [cursor=pointer]
              - cell "0.6" [ref=e447]
              - cell "0.71" [ref=e448]
              - cell "0.6" [ref=e449]
              - cell "2.35" [ref=e450]
              - cell "20 Oct 07:39 UTC" [ref=e451]
              - cell [ref=e452]:
                - button "Stop showing Disk queue (Current Disk Queue Length)" [ref=e453] [cursor=pointer]: ×
        - region [ref=e454]:
          - heading "What does this mean?" [level=3] [ref=e455]
          - paragraph [ref=e456]: Click a row in the table to see what that counter tells you.
        - region [ref=e457]:
          - generic [ref=e458]:
            - heading "IIS request logs" [level=3] [ref=e459]
            - generic [ref=e460]: 3 sites read
            - 'button "Help: IIS request logs" [ref=e462] [cursor=pointer]': "?"
          - paragraph [ref=e463]: Every 15 s.
          - generic [ref=e464]:
            - article [ref=e465]:
              - generic [ref=e466]:
                - heading [level=4] [ref=e467]:
                  - button "Default Web Site (W3SVC1)" [expanded] [ref=e468] [cursor=pointer]:
                    - generic [ref=e471]: Default Web Site
                    - generic [ref=e472]: (W3SVC1)
                - generic [ref=e473]: Catching up
                - generic [ref=e476]: Spike at 05:39
              - generic [ref=e479]:
                - paragraph [ref=e480]: "Slow: 14 over 5 s at 05:39."
                - generic [ref=e481]:
                  - generic [ref=e482]:
                    - heading "Requests" [level=5] [ref=e483]
                    - generic [ref=e484]: Pinned. Click again to release.
                  - group "Requests, Default Web Site. Use the left and right arrow keys to read each reading." [ref=e485]:
                    - img [aria-hidden] [ref=e486]:
                      - generic [ref=e489]: "200"
                      - generic [ref=e492]: Peak 05:00
                    - generic:
                      - generic: 08:59
                      - generic: "Requests: 140"
                  - list [ref=e493]:
                    - listitem [ref=e494]:
                      - generic [ref=e496]: Requests
                      - generic "Peak at 05:00" [ref=e497]: "175"
                - generic [ref=e498]:
                  - generic [ref=e499]:
                    - heading "Failed requests" [level=5] [ref=e500]
                    - 'button "Help: Failed requests" [ref=e501] [cursor=pointer]': "?"
                  - group "Failed requests, Default Web Site. Use the left and right arrow keys to read each reading." [ref=e502]:
                    - img [aria-hidden] [ref=e503]:
                      - generic [ref=e506]: "8"
                      - generic [ref=e509]: Peak 05:00
                    - generic:
                      - generic: 08:59
                      - generic: "Visitor errors: 5"
                      - generic: "Server errors: 0"
                  - list [ref=e510]:
                    - listitem [ref=e511]:
                      - generic [ref=e513]: Visitor errors
                      - generic "Peak at 05:00" [ref=e514]: "7"
                    - listitem [ref=e515]:
                      - generic [ref=e517]: Server errors
                      - generic "Peak at 05:00" [ref=e518]: "0"
                - generic [ref=e519]:
                  - generic [ref=e520]:
                    - heading "Response time" [level=5] [ref=e521]
                    - 'button "Help: Response time" [ref=e522] [cursor=pointer]': "?"
                  - group "Response time, Default Web Site. Use the left and right arrow keys to read each reading." [ref=e523]:
                    - img [aria-hidden] [ref=e524]:
                      - generic [ref=e527]: 60 s
                      - generic [ref=e533]: Peak 05:39
                    - generic [ref=e534]:
                      - generic [ref=e535]: 05:00
                      - generic [ref=e536]: 08:59
                    - generic:
                      - generic: 08:59
                      - generic: "Typical: 40 ms"
                      - generic: "Slowest 5%: 250 ms"
                      - generic: "Slowest 1%: 600 ms"
                      - generic: "Slowest: 900 ms"
                  - list [ref=e537]:
                    - listitem [ref=e538]:
                      - generic [ref=e540]: Typical
                      - generic "Peak at 05:39" [ref=e541]: 800 ms
                    - listitem [ref=e542]:
                      - generic [ref=e544]: Slowest 5%
                      - generic "Peak at 05:39" [ref=e545]: 7.0 s
                    - listitem [ref=e546]:
                      - generic [ref=e548]: Slowest 1%
                      - generic "Peak at 05:39" [ref=e549]: 31 s
                    - listitem [ref=e550]:
                      - generic [ref=e552]: Slowest
                      - generic "Peak at 05:39" [ref=e553]: 58 s
                - generic [ref=e569]:
                  - heading [level=5] [ref=e570]:
                    - text: Noted in this log
                    - 'button "Help: Noted in this log" [ref=e571] [cursor=pointer]': "?"
                  - list [ref=e572]:
                    - listitem [ref=e573]:
                      - generic [ref=e576]: Reset at 05:00. The recorder just started reading this log, so nothing was counted yet.
                    - listitem [ref=e577]:
                      - generic [ref=e580]: Reset at 06:01. The recorder just started reading this log, so nothing was counted yet.
                    - listitem [ref=e581]:
                      - generic [ref=e584]: Reset at 07:09. The recorder just started reading this log, so nothing was counted yet.
                    - listitem [ref=e585]:
                      - generic [ref=e588]: New day at 08:29. IIS started a new day's log file.
                    - listitem [ref=e589]:
                      - generic [ref=e592]: Catching up since 07:19. The recorder is catching up on a large log; the rest comes in the next readings.
                - group [ref=e593]:
                  - generic "More lines" [ref=e594] [cursor=pointer]
                  - generic [ref=e595]:
                    - button "Succeeded and redirected" [ref=e596] [cursor=pointer]
                    - button "Exact error codes" [ref=e597] [cursor=pointer]
                    - button "Slow requests" [ref=e598] [cursor=pointer]
                    - button "Reading health" [ref=e599] [cursor=pointer]
            - article [ref=e600]:
              - generic [ref=e601]:
                - heading [level=4] [ref=e602]:
                  - button "Orders API (W3SVC2)" [ref=e603] [cursor=pointer]:
                    - generic [ref=e606]: Orders API
                    - generic [ref=e607]: (W3SVC2)
                - generic [ref=e608]: Counts only
                - generic [ref=e611]: Spike at 05:20
                - generic [ref=e614]: 66 requests, 0 server errors
            - article [ref=e615]:
              - generic [ref=e616]:
                - heading [level=4] [ref=e617]:
                  - button "Site 12 (W3SVC12)" [expanded] [ref=e618] [cursor=pointer]:
                    - generic [ref=e621]: Site 12
                    - generic [ref=e622]: (W3SVC12)
                - generic [ref=e623]: Not readable
              - generic [ref=e630]:
                - generic [ref=e631]: The recorder could not read this log (a missing permission, or the file is gone).
                - group [ref=e632]:
                  - generic "What to check" [ref=e633] [cursor=pointer]
          - group [ref=e634]:
            - generic "Ask an AI helper" [ref=e635] [cursor=pointer]
        - generic [ref=e636]:
          - 'button "Show only queueing pools: off" [ref=e638] [cursor=pointer]'
          - region [ref=e639]:
            - generic [ref=e640]:
              - heading "Waiting requests per pool" [level=3] [ref=e641]
              - button "About this card" [ref=e642] [cursor=pointer]: "?"
            - paragraph [ref=e643]: Requests waiting for a website. Usually 0.
            - status [ref=e644]:
              - generic [ref=e645]:
                - heading "OrdersPool shows requests turned away, first seen at 05:27." [level=4] [ref=e646]
                - paragraph [ref=e647]: "Turned away: count not confirmed yet. Queue reached 400."
            - generic [ref=e648]:
              - button "OrdersPool now 0, peak 400" [ref=e649] [cursor=pointer]:
                - generic [ref=e651]: OrdersPool
                - generic [ref=e652]: now 0, peak 400
              - button "DefaultAppPool now 0" [ref=e653] [cursor=pointer]:
                - generic [ref=e655]: DefaultAppPool
                - generic [ref=e656]: now 0
              - button "api.example.com pool now 0" [ref=e657] [cursor=pointer]:
                - generic [ref=e659]: api.example.com pool
                - generic [ref=e660]: now 0
            - region [ref=e661]:
              - generic [ref=e662]:
                - heading "Requests waiting" [level=4] [ref=e663]
                - generic [ref=e664]: requests
              - paragraph [ref=e665]: "0 means nothing was waiting. Queue limit: 1000."
              - img "Requests waiting. OrdersPool, DefaultAppPool, api.example.com pool." [ref=e667]:
                - generic [ref=e668]: "0"
                - generic [ref=e669]: "250"
                - generic [ref=e670]: "500"
              - group [ref=e672]:
                - generic "Numbers" [ref=e673] [cursor=pointer]
            - region [ref=e674]:
              - generic [ref=e675]:
                - heading "Oldest waiting request" [level=4] [ref=e676]
                - generic [ref=e677]: ms
              - paragraph [ref=e678]: Has no value while nothing is waiting.
              - img "Oldest waiting request. OrdersPool, DefaultAppPool, api.example.com pool." [ref=e680]:
                - generic [ref=e681]: "0"
                - generic [ref=e682]: "10"
                - generic [ref=e683]: "20"
              - group [ref=e685]:
                - generic "Numbers" [ref=e686] [cursor=pointer]
            - region [ref=e687]:
              - generic [ref=e688]:
                - heading "Requests turned away" [level=4] [ref=e689]
                - generic [ref=e690]: requests
              - paragraph [ref=e691]: Turned away is counted separately from the queue limit (1000 waiting).
              - img "Requests turned away. OrdersPool, DefaultAppPool, api.example.com pool." [ref=e693]:
                - generic [ref=e694]: "0"
                - generic [ref=e695]: "25"
                - generic [ref=e696]: "50"
              - group [ref=e698]:
                - generic "Numbers" [ref=e699] [cursor=pointer]
            - region [ref=e700]:
              - generic [ref=e701]:
                - heading "Requests arriving" [level=4] [ref=e702]
                - generic [ref=e703]: requests/sec
              - img "Requests arriving. OrdersPool, DefaultAppPool, api.example.com pool." [ref=e705]:
                - generic [ref=e706]: "0"
                - generic [ref=e707]: "25"
                - generic [ref=e708]: "50"
              - group [ref=e712]:
                - generic "Numbers" [ref=e713] [cursor=pointer]
          - region [ref=e714]:
            - heading "Waiting inside the website engine (ASP.NET)" [level=3] [ref=e716]
            - paragraph [ref=e717]: Only look here if the first card shows waiting requests and one of these is above 0.
            - status [ref=e718]:
              - generic [ref=e719]:
                - heading "All three lines stayed at 0." [level=4] [ref=e720]
                - paragraph [ref=e721]: Waiting inside ASP.NET, held by bandwidth limits, newly held by bandwidth limits.
            - region [ref=e722]:
              - generic [ref=e723]:
                - heading "Waiting inside ASP.NET" [level=4] [ref=e724]
                - generic [ref=e725]: Nothing waited
                - button "Show chart" [ref=e726] [cursor=pointer]
          - group [ref=e727]:
            - generic "Use it from the command line" [ref=e728] [cursor=pointer]
  - main [ref=e729]:
    - generic [ref=e730]:
      - region "Zoom" [ref=e731]:
        - heading "Zoom" [level=2] [ref=e732]
        - generic [ref=e733]:
          - navigation "Zoom steps" [ref=e735]:
            - list [ref=e736]:
              - listitem [ref=e737]: 15 minutes
          - generic [ref=e738]:
            - button "Back" [disabled] [ref=e739]
            - button "Zoom in" [ref=e740] [cursor=pointer]
            - button "Zoom out" [disabled] [ref=e741]
            - button "Reset" [disabled] [ref=e742]
        - paragraph [ref=e744]:
          - strong [ref=e745]: Whole period
          - text: "Showing 20 Oct 08:45 to 09:00 UTC. Interval: 10 seconds (automatic)."
        - generic [ref=e746]:
          - paragraph [ref=e748]:
            - text: The strip under the chart shows the whole period, and the highlighted part is what you are looking at.
            - button "Explain in simple words" [ref=e749] [cursor=pointer]: "?"
          - generic [ref=e750]:
            - button "Earlier" [disabled] [ref=e751]
            - group "Zoomed to 20 Oct 08:45 to 09:00 UTC of 15 minutes." [ref=e752] [cursor=pointer]:
              - slider "Start of the zoomed window" [ref=e845]
              - slider "End of the zoomed window" [ref=e846]
            - button "Later" [disabled] [ref=e847]
        - paragraph [ref=e848]:
          - text: Drag across a chart to zoom in.
          - button "More about zooming" [ref=e849] [cursor=pointer]: "?"
        - status [ref=e850]: Showing 20 Oct 08:45 to 09:00 UTC.
      - generic [ref=e852]:
        - region "Pulse" [ref=e853]:
          - paragraph [ref=e855]:
            - text: Five headline figures and one timeline give the quick picture of the period.
            - button "Explain in simple words" [ref=e856] [cursor=pointer]: "?"
          - heading "Key figures" [level=2] [ref=e857]
          - generic [ref=e858]:
            - button "Requests 508 in the selected period" [ref=e859] [cursor=pointer]:
              - generic [ref=e860]: Requests
              - generic [ref=e861]: "508"
              - generic [ref=e862]: in the selected period
              - generic [aria-hidden] [ref=e863]: Where is it? ›
            - button "Completion 98.4% 500 completed" [ref=e864] [cursor=pointer]:
              - generic [ref=e865]: Completion
              - generic [ref=e866]: 98.4%
              - generic [ref=e867]: 500 completed
              - generic [aria-hidden] [ref=e868]: Where is it? ›
            - button "Observed P95 256 ms 5.0x the earlier period Observed API time (AuditCreateTime + ApiTime)" [ref=e869] [cursor=pointer]:
              - generic [ref=e870]: Observed P95
              - generic [ref=e871]: 256 ms
              - generic [ref=e872]: 5.0x the earlier period
              - generic [ref=e873]: Observed API time (AuditCreateTime + ApiTime)
              - generic [aria-hidden] [ref=e874]: Where is it? ›
            - button "4xx 0 0.0% of requests" [ref=e875] [cursor=pointer]:
              - generic [ref=e876]: 4xx
              - generic [ref=e877]: "0"
              - generic [ref=e878]: 0.0% of requests
              - generic [aria-hidden] [ref=e879]: Where is it? ›
            - button "5xx 0 0.0% of requests" [ref=e880] [cursor=pointer]:
              - generic [ref=e881]: 5xx
              - generic [ref=e882]: "0"
              - generic [ref=e883]: 0.0% of requests
              - generic [aria-hidden] [ref=e884]: Where is it? ›
          - status [ref=e885]: P95 is about 5 times what it was in the previous 15 minutes. The biggest rise is in Payroll.Run. Open "Where is it?" to see which operations changed most.
          - generic [ref=e886]:
            - paragraph [ref=e887]:
              - text: 6 of 506 requests (1.2%) had no final result on 20 Oct, 08:45–09:00 UTC. Of these, 6 had no recorded finish. Of all 508 requests, 2 had a timing that could not be used, so they are left out of the 506 above.
              - button "What does Incomplete request mean?" [ref=e889] [cursor=pointer]:
                - generic [aria-hidden] [ref=e890]: "?"
            - button "More detail" [ref=e891] [cursor=pointer]
          - region "Requests over time" [ref=e892]:
            - generic [ref=e893]:
              - heading "Requests over time Times in UTC" [level=2] [ref=e894]
              - generic [ref=e895]:
                - generic [ref=e896]: Requests per interval
                - generic [ref=e898]:
                  - text: P95 · Observed API time (AuditCreateTime + ApiTime)
                  - button "What does P95 mean?" [ref=e901] [cursor=pointer]:
                    - generic [aria-hidden] [ref=e902]: "?"
                - generic [ref=e903]: No timed requests between
                - generic [ref=e905]: Slowest request in the interval
            - paragraph [ref=e908]:
              - text: Bars count the requests in each interval, and with one request type chosen a line shows how slow the slower ones were.
              - button "Explain in simple words" [ref=e909] [cursor=pointer]: "?"
            - 'img "Requests per interval with the 95th percentile and the slowest request of each interval, in UTC. Left axis: requests per interval, whole requests. Right axis: response time in milliseconds (the P95 line and the slowest request of each interval). Bottom axis: time, in UTC." [ref=e911]'
        - generic [ref=e914]:
          - button "Where is it?" [ref=e915] [cursor=pointer]
          - button "All operations" [ref=e916] [cursor=pointer]
          - button "Add files" [ref=e917] [cursor=pointer]
          - paragraph [ref=e918]: Tap a figure, or open the ranked list of operations. Add files to bring in SQL, Redis, IIS or server logs for the same period.
        - region "Daily and hourly view" [ref=e919]:
          - button "Daily and hourly view ▸" [ref=e921] [cursor=pointer]
      - status [ref=e922]:
        - text: Changes stay in this tab until it closes.
        - button "Reset investigation" [ref=e923] [cursor=pointer]
```

# Test source

```ts
  1   | // BL-AUD-076 (BL-1002): the IIS request log cards on the Blackbox charts, built from web/prototype/blackbox-charts-iislog-PROTOTYPE.html.
  2   | // Starts at home: the Blackbox drawer, the web-a row (this PC, the demo recording with three IIS websites), its charts.
  3   | // What it proves: one card per website, busiest first, each with its strips; the per-site picker and the quick "slow-or-failing"
  4   | // lines; More lines; the left-out sentence and its help when the recorder says why sites were not read; the empty state and
  5   | // Open What to record, which lands on the recorder's own What to record with the new IIS request logs row; the AI doors.
  6   | // The left-out lines and the empty state are made by editing the real series answer (the demo recorder writes no reason).
  7   | // covers: data-copy=cli, data-copy=mcp, data-copy=code
  8   | import type { Page, Route } from '@playwright/test';
  9   | import { test, expect } from '../support/fixtures';
  10  | import { openChartsFromRow } from '../support/bbStatus';
  11  | 
  12  | test.use({ demoOptions: { cases: false } });
  13  | 
  14  | type Line = { key: string; group: string; label: string; unit: string; points: number[][] };
  15  | type Answer = { lines: Line[]; groups: Array<{ group: string }> };
  16  | 
  17  | /** Reads the real series answer as JSON and lets the test change it before the page sees it. */
  18  | async function editSeries(page: Page, edit: (a: Answer) => void) {
  19  |   await page.route(/\/api\/blackbox\/[^/]+\/series(\?.*)?$/, async (route: Route) => {
  20  |     const response = await route.fetch({ headers: { ...route.request().headers(), accept: 'application/json' } });
  21  |     const answer = (await response.json()) as Answer;
  22  |     edit(answer);
  23  |     await route.fulfill({ response, json: answer });
  24  |   });
  25  | }
  26  | 
  27  | async function openIisCharts(page: Page) {
  28  |   await openChartsFromRow(page, 'web-a');
  29  |   const charts = page.locator('dialog.bbc[open]');
  30  |   const iis = charts.getByTestId('bb-iislog');
  31  |   await expect(iis).toBeVisible();
  32  |   return { charts, iis };
  33  | }
  34  | 
  35  | test('BL-AUD-076 IIS request logs: one card per website, busiest first, with its strips, picker and quick lines', async ({ page, context }) => {
  36  |   await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  37  |   const { charts, iis } = await openIisCharts(page);
  38  | 
  39  |   await expect(iis.getByRole('heading', { name: 'IIS request logs' })).toBeVisible();
  40  |   await expect(iis.getByTestId('bb-iislog-badge')).toHaveText('3 sites read');
  41  |   const cards = iis.getByTestId('bb-iislog-card');
  42  |   await expect(cards).toHaveCount(3);
  43  |   await expect(cards.first()).toContainText('Default Web Site');
  44  |   await expect(cards.nth(1)).toContainText('Orders API');
  45  |   await expect(cards.nth(2)).toContainText('Site 12');
  46  | 
  47  |   // A card folds and opens again.
  48  |   const first = cards.first();
  49  |   await expect(first).toHaveAttribute('aria-expanded', 'true');
  50  |   await first.click();
  51  |   await expect(first).toHaveAttribute('aria-expanded', 'false');
  52  |   await first.click();
  53  |   await expect(first).toHaveAttribute('aria-expanded', 'true');
  54  | 
  55  |   // The strips are plots a keyboard can walk; pinning one shows the reading at that time.
  56  |   const plot = iis.locator('[data-testid="bb-iislog-plot"][data-site="W3SVC1"]').first();
  57  |   await expect(plot).toBeVisible();
  58  |   await plot.click();
  59  |   await expect(plot.locator('.tip')).toBeVisible();
  60  |   await plot.press('End');
  61  |   await expect(plot.locator('.tip')).toBeVisible();
  62  | 
  63  |   // More lines (a fold under the strips): the exact error codes join the card, then leave it.
  64  |   await iis.locator('article[data-site="W3SVC1"] details.more > summary').click();
  65  |   const codes = iis.locator('article[data-site="W3SVC1"] [data-testid="bb-iislog-more"][data-more="codes"]');
  66  |   await codes.click();
  67  |   await expect(codes).toHaveAttribute('aria-pressed', 'true');
  68  |   await codes.click();
  69  |   await expect(codes).toHaveAttribute('aria-pressed', 'false');
  70  | 
  71  |   // The side picker: unticking every line of a site leaves the card with "Show the usual lines" (the third card starts folded).
  72  |   await cards.nth(2).click();
  73  |   await expect(cards.nth(2)).toHaveAttribute('aria-expanded', 'true');
  74  |   const picker = charts.getByTestId('bb-iislog-picker');
  75  |   await expect(picker).toBeVisible();
  76  |   await charts.getByRole('searchbox', { name: 'Find a counter' }).fill('W3SVC12');
  77  |   const picks = picker.locator('[data-testid="bb-iislog-pick"][data-site="W3SVC12"]');
  78  |   for (const box of await picks.all()) if (await box.isChecked()) await box.uncheck();
  79  |   const usual = iis.locator('article[data-site="W3SVC12"] [data-testid="bb-iislog-usual"]');
> 80  |   await usual.click();
      |               ^ Error: locator.click: Test timeout of 60000ms exceeded.
  81  |   await expect(picker.locator('[data-testid="bb-iislog-pick"][data-site="W3SVC12"][data-key="requests"]')).toBeChecked();
  82  |   await charts.getByRole('searchbox', { name: 'Find a counter' }).fill('');
  83  | 
  84  |   // Only slow-or-failing lines: four lines for the busiest site, and a chip that says so.
  85  |   const quick = charts.getByTestId('bb-iislog-quick');
  86  |   await quick.click();
  87  |   await expect(quick).toHaveAttribute('aria-pressed', 'true');
  88  |   await expect(charts.locator('.bbc-iis-chip')).toContainText('Default Web Site');
  89  |   await quick.click();
  90  |   await expect(quick).toHaveAttribute('aria-pressed', 'false');
  91  | 
  92  |   // Help: the group's own help opens under the header.
  93  |   const help = iis.locator('[data-iis-help="group"]');
  94  |   await help.click();
  95  |   await expect(help).toHaveAttribute('aria-expanded', 'true');
  96  | 
  97  |   // The AI doors: the same numbers by CLI, MCP and Code mode, each with Copy.
  98  |   const doors = iis.getByTestId('bb-iislog-doors');
  99  |   await doors.locator('summary').click();
  100 |   for (const which of ['cli', 'mcp', 'code']) {
  101 |     const btn = doors.locator(`[data-copy="${which}"]`);
  102 |     await btn.click();
  103 |     await expect(btn).toHaveText('Copied');
  104 |   }
  105 |   expect(await page.evaluate(() => navigator.clipboard.readText())).toContain('blackbox');
  106 | });
  107 | 
  108 | test('BL-AUD-076 IIS request logs: the recorder says why sites were left out, and the link goes to that sentence', async ({ page }) => {
  109 |   await editSeries(page, (a) => {
  110 |     // The left-out count is read at the newest reading, so take the times of the line read last.
  111 |     const last = (l: Line) => l.points[l.points.length - 1]?.[0] ?? -Infinity;
  112 |     const at = a.lines.filter((l) => l.key.startsWith('iisLog.') && !/\.flag[A-Z]/.test(l.key)).sort((x, y) => last(y) - last(x))[0]?.points ?? [];
  113 |     const pts = at.map((p) => [p[0], 2, 2, 2]);
  114 |     a.lines.push(
  115 |       { key: 'iisLog.leftOutNotDaily', group: 'iisLog', label: 'IIS sites left out: log not daily', unit: 'count', points: pts },
  116 |       { key: 'iisLog.leftOutOff', group: 'iisLog', label: 'IIS sites left out: logging off', unit: 'count', points: pts.map((p) => [p[0], 1, 1, 1]) }
  117 |     );
  118 |   });
  119 |   const { iis } = await openIisCharts(page);
  120 |   const missing = iis.getByTestId('bb-iislog-missing');
  121 |   await missing.click();
  122 |   const leftOut = iis.getByTestId('bb-iislog-leftout');
  123 |   await expect(leftOut).toBeFocused();
  124 |   await expect(leftOut).toContainText('Not read: ');
  125 |   await expect(leftOut).toContainText('logging is turned off');
  126 |   const how = iis.getByTestId('bb-iislog-howlog');
  127 |   await how.click();
  128 |   await expect(how).toHaveAttribute('aria-expanded', 'true');
  129 |   await expect(leftOut.locator('xpath=following-sibling::*[1]').getByRole('listitem')).toHaveCount(3);
  130 | });
  131 | 
  132 | test('BL-AUD-076 IIS request logs: every website left out shows why and how to log them, not "no websites"', async ({ page }) => {
  133 |   await editSeries(page, (a) => {
  134 |     const last = (l: Line) => l.points[l.points.length - 1]?.[0] ?? -Infinity;
  135 |     const at = a.lines.filter((l) => l.key.startsWith('iisLog.') && !/\.flag[A-Z]/.test(l.key)).sort((x, y) => last(y) - last(x))[0]?.points ?? [];
  136 |     a.lines = a.lines.filter((l) => !/^iisLog\.W3SVC/.test(l.key));
  137 |     a.lines.push({ key: 'iisLog.leftOutNotDaily', group: 'iisLog', label: 'IIS sites left out: log not daily', unit: 'count', points: at.map((p) => [p[0], 3, 3, 3]) });
  138 |   });
  139 |   const { iis } = await openIisCharts(page);
  140 |   await expect(iis.getByTestId('bb-iislog-empty')).toHaveCount(0);
  141 |   await expect(iis.getByTestId('bb-iislog-badge')).toHaveText('0 of 3 sites read');
  142 |   await expect(iis.getByTestId('bb-iislog-leftout')).toContainText('3 sites have no log file for today');
  143 |   await iis.getByTestId('bb-iislog-howlog').click();
  144 |   await expect(iis.getByTestId('bb-iislog-leftout').locator('xpath=following-sibling::*[1]').getByRole('listitem')).toHaveCount(3);
  145 | });
  146 | 
  147 | test('BL-AUD-076 IIS request logs: with the logs read but no website, the empty state opens What to record on the IIS row', async ({ page }) => {
  148 |   await editSeries(page, (a) => {
  149 |     a.lines = a.lines.filter((l) => !/^iisLog\.W3SVC/.test(l.key));
  150 |   });
  151 |   const { iis } = await openIisCharts(page);
  152 |   await expect(iis.getByTestId('bb-iislog-empty')).toContainText('No IIS websites were found on this server.');
  153 |   await iis.getByTestId('bb-iislog-open-record').click();
  154 |   await expect(page.locator('dialog.bbc[open]')).toHaveCount(0);
  155 |   const panel = page.locator('[data-record-pick="recorder"]');
  156 |   const picker = panel.locator('[data-record-picker="recorder"]');
  157 |   // It lands on the IIS row itself (prototype goto-check): What to record and its list open, the keyboard on the IIS tick.
  158 |   await expect(panel).toHaveJSProperty('open', true);
  159 |   await expect(picker.locator('details.cap-list')).toHaveJSProperty('open', true);
  160 |   await expect(picker.locator('[data-tick="iisLog"]')).toBeFocused();
  161 |   await expect(picker.locator('[data-row="iisLog"]')).toContainText('IIS request logs (numbers only)');
  162 |   await expect(picker.locator('[data-tick="iisLog"]')).toBeChecked();
  163 |   await expect(picker.locator('[data-iislog-state="on"]')).toHaveText('On. The recorder reads the logs about every 15 seconds.');
  164 |   await picker.locator('[data-tick="iisLog"]').uncheck();
  165 |   await expect(picker.locator('[data-iislog-state="off"]')).toHaveText('Off. Earlier recordings are kept; no new IIS log numbers are recorded.');
  166 | });
  167 | 
  168 | test('BL-AUD-076 IIS request logs: lines that stop while the recorder goes on read as switched off, with the way back', async ({ page }) => {
  169 |   await editSeries(page, (a) => {
  170 |     // Cut every line of the IIS log group (the sites and the group's own lines, such as coverSec) at the middle of the window;
  171 |     // the recorder's other groups carry on to the end. A group line left to the end would still count as a reading.
  172 |     for (const l of a.lines) {
  173 |       if (l.group !== 'iisLog' && !l.key.startsWith('iisLog.')) continue;
  174 |       l.points = l.points.slice(0, Math.floor(l.points.length / 2));
  175 |     }
  176 |   });
  177 |   const { iis } = await openIisCharts(page);
  178 |   const off = iis.getByTestId('bb-iislog-off');
  179 |   await expect(off).toContainText('The reading is switched off on this server. Turn it on under What to record.');
  180 |   await iis.getByTestId('bb-iislog-off-record').click();
```