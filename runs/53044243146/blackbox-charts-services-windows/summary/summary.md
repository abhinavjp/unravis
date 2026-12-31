# Gate summary

```
{"states":1318,"pass":1289,"fail":29,"missing":0}
```

## 10 x FAIL (deviation): visible text lines
Screens: windows-services 10
- 10 - visible text lines: Last hour
- 10 - visible text lines: 6 hours
- 10 - visible text lines: 24 hours
- 10 - visible text lines: Tab reaches each service and each mark. Left and Right move between marks. Enter shows details.
- sample 89f1be7734ed9cb76cdafbf5 dark 390 {"state":"keyboard","range":"6h"} path ["button IIS process activation (app pools)"] shots/89f1be7734ed9cb76cdafbf5-dark-390-pair.png
- sample a2a3d0d1424ccca751e394a8 dark 390 {"state":"keyboard","range":"6h"} path ["button SQL Server Agent (default instance)"] shots/a2a3d0d1424ccca751e394a8-dark-390-pair.png
- sample c1b688d248cdbbcc4bc7e6f4 dark 390 {"state":"keyboard","range":"6h"} path ["button stopped"] shots/c1b688d248cdbbcc4bc7e6f4-dark-390-pair.png
- sample 749bd5ad30acf097b747e6e9 dark 390 {"state":"keyboard","range":"6h"} path ["button starting"] shots/749bd5ad30acf097b747e6e9-dark-390-pair.png

## 6 x FAIL: picture + visible text lines
Screens: windows-services 6
- 6 - visible text lines: Tab reaches each service and each mark. Left and Right move between marks. Enter shows details.
- 6 ~ picture: null -> null
- sample eaaa68207fc0d8216a6c6bb0 dark 1440 {"state":"keyboard","range":"6h"} path ["button About Windows services"] shots/eaaa68207fc0d8216a6c6bb0-dark-1440-pair.png
- sample 7832aeade53d47e13ec522d0 dark 1440 {"state":"keyboard","range":"6h"} path ["button Memurai (Redis for Windows)"] shots/7832aeade53d47e13ec522d0-dark-1440-pair.png
- sample c1b688d248cdbbcc4bc7e6f4 dark 1440 {"state":"keyboard","range":"6h"} path ["button stopped"] shots/c1b688d248cdbbcc4bc7e6f4-dark-1440-pair.png
- sample 41a3144cc2ea039b0e82e204 dark 1440 {"state":"keyboard","range":"6h"} path ["button 2 grouped"] shots/41a3144cc2ea039b0e82e204-dark-1440-pair.png

## 4 x FAIL: picture
Screens: windows-services 4
- 4 ~ picture: null -> null
- sample aedf256c84885d023ae01eb0 dark 1440 {"state":"flapping","range":"6h"} path [] shots/aedf256c84885d023ae01eb0-dark-1440-pair.png
- sample 6fd8684d19ac04b7f78df643 light 1440 {"state":"gaps","range":"6h"} path ["summary Use it from the command line"] shots/6fd8684d19ac04b7f78df643-light-1440-pair.png
- sample bc9194f859c69a8050f45ebf light 1440 {"state":"many","range":"6h"} path ["summary All changes (3)"] shots/bc9194f859c69a8050f45ebf-light-1440-pair.png
- sample a19c301caaf7eb1ff2818293 light 1440 {"state":"many","range":"6h"} path ["summary Use it from the command line"] shots/a19c301caaf7eb1ff2818293-light-1440-pair.png

## 4 x FAIL (built entry failed): built entry + controls in order + details and summaries + element styles (5) + visible text lines
Screens: windows-services 4
- 8 - visible text lines: no
- 8 - visible text lines: —
- 4 - controls in order: button Last hour
- 4 - controls in order: button 6 hours
- 4 - controls in order: button 24 hours
- 4 - controls in order: button Close details
- 4 = details and summaries: same items, other order or attributes
- 4 - visible text lines: Last hour
- 4 - visible text lines: 6 hours
- 4 - visible text lines: 24 hours
- 4 - visible text lines: ×
- 4 - visible text lines: 13:02:15
- 4 - visible text lines: running → stopped
- 4 - visible text lines: 1067
- 4 - visible text lines: 13:40:45
- 4 - visible text lines: stopped → starting
- 4 - visible text lines: 13:41:00
- 4 - visible text lines: starting → running
- 4 - visible text lines: yes
- 4 - element styles (5): div.tools[0] size: 346x121
- 4 - element styles (5): section.card[0] size: 346x1270
- 4 - element styles (5): details.chg[0] size: 320x279
- 4 + element styles (5): div.tools[0] size: 346x69
- 4 + element styles (5): section.card[0] size: 346x1023
- 4 + element styles (5): details.chg[0] size: 320x32
- 4 ~ built entry: null -> locator.click: Timeout 30000ms exceeded.
- 2 - visible text lines: Now: running. No change in the last 6 hours.
- 1 - visible text lines: IIS web sites W3SVC
- 1 - visible text lines: Now: running. 3 changes in the last 6 hours.
- 1 - visible text lines: Restarted once after 39 minutes down, in the last 6 hours.
- sample 55b38bcc696fa21964b68098 light 390 {"state":"changes","range":"6h"} path ["button IIS web sites"] shots/55b38bcc696fa21964b68098-light-390-pair.png
- sample 131c640fbfd94e65ed676eca light 390 {"state":"changes","range":"6h"} path ["button SQL Server (default instance)"] shots/131c640fbfd94e65ed676eca-light-390-pair.png
- sample a913deb09e4711d44f70b07d light 390 {"state":"changes","range":"6h"} path ["button SQL Server Agent for instance REPORTING"] shots/a913deb09e4711d44f70b07d-light-390-pair.png
- sample d9d933c17d9fc8cf1b362205 light 390 {"state":"changes","range":"6h"} path ["button running"] shots/d9d933c17d9fc8cf1b362205-light-390-pair.png

## 3 x FAIL (built entry failed): built entry + controls in order + details and summaries + element styles (3) + visible text lines
Screens: windows-services 3
- 6 - controls in order: button Copy
- 6 - visible text lines: Copy
- 4 - visible text lines: no
- 4 - visible text lines: —
- 3 = details and summaries: same items, other order or attributes
- 3 ~ built entry: null -> locator.click: Timeout 30000ms exceeded.
- 2 - visible text lines: 13:02:15
- 2 - visible text lines: running → stopped
- 2 - visible text lines: 1067
- 2 - visible text lines: 13:40:45
- 2 - visible text lines: stopped → starting
- 2 - visible text lines: 13:41:00
- 2 - visible text lines: starting → running
- 2 - visible text lines: yes
- 2 - visible text lines: Command line
- 2 - visible text lines: unravis blackbox series --group services
- 2 - visible text lines: AI tools (MCP)
- 2 - visible text lines: blackbox_get_series
- 2 - visible text lines: Code mode
- 2 - visible text lines: unravis.blackbox_get_series
- 2 - visible text lines: The same bars as numbers, plus the list of changes and the notes on services not found or left out.
- 2 - element styles (3): details.cmd[0] size: 998x257
- 2 + element styles (3): details.cmd[0] size: 998x46
- 2 - controls in order: button Close details
- 2 - visible text lines: ×
- 1 - visible text lines: Time (London)
- 1 - visible text lines: Service
- 1 - visible text lines: Change
- 1 - visible text lines: Restart
- 1 - visible text lines: Stop code
- sample 74b5e884ab3a7b48845028c5 dark 1440 {"state":"changes","range":"6h"} path ["summary Use it from the command line"] shots/74b5e884ab3a7b48845028c5-dark-1440-pair.png
- sample fd54c9a10cb551bc14f554e1 dark 1440 {"state":"command-line","range":"6h"} path ["button Unravis Keeper"] shots/fd54c9a10cb551bc14f554e1-dark-1440-pair.png
- sample 81d07f957ea40fe3bdb10b84 light 390 {"state":"changes","range":"6h"} path ["button What stop code 1067 means"] shots/81d07f957ea40fe3bdb10b84-light-390-pair.png

## 1 x FAIL (built entry failed): built entry + controls in order + details and summaries + element styles (4) + visible text lines
Screens: windows-services 1
- 3 - controls in order: button Copy
- 3 - visible text lines: Copy
- 1 - controls in order: button Last hour
- 1 - controls in order: button 6 hours
- 1 - controls in order: button 24 hours
- 1 - controls in order: button Close details
- 1 = details and summaries: same items, other order or attributes
- 1 - visible text lines: Last hour
- 1 - visible text lines: 6 hours
- 1 - visible text lines: 24 hours
- 1 - visible text lines: ×
- 1 - visible text lines: Changes too close to draw apart. The number says how many; teal when one is a restart. Select it to zoom in.
- 1 - visible text lines: Command line
- 1 - visible text lines: unravis blackbox series --group services
- 1 - visible text lines: AI tools (MCP)
- 1 - visible text lines: blackbox_get_series
- 1 - visible text lines: Code mode
- 1 - visible text lines: unravis.blackbox_get_series
- 1 - visible text lines: The same bars as numbers, plus the list of changes and the notes on services not found or left out.
- 1 - element styles (4): div.tools[0] size: 346x121
- 1 - element styles (4): button.lg[5] backgroundColor: rgb(16, 23, 20)
- 1 - element styles (4): button.lg[5] borderTopColor: rgb(63, 214, 176)
- 1 - element styles (4): details.cmd[0] size: 346x497
- 1 + element styles (4): div.tools[0] size: 346x69
- 1 + element styles (4): button.lg[5] backgroundColor: rgba(0, 0, 0, 0)
- 1 + element styles (4): button.lg[5] borderTopColor: rgba(0, 0, 0, 0)
- 1 + element styles (4): details.cmd[0] size: 346x46
- 1 ~ built entry: null -> locator.click: Timeout 30000ms exceeded.
- sample 8e9a79bbd3533f0f36f467c2 dark 390 {"state":"command-line","range":"6h"} path ["button 2 grouped"] shots/8e9a79bbd3533f0f36f467c2-dark-390-pair.png

## 1 x FAIL (built entry failed): built entry + controls in order + details and summaries + element styles (6) + visible text lines
Screens: windows-services 1
- 2 - visible text lines: 13:40:45
- 2 - visible text lines: stopped → starting
- 2 - visible text lines: 13:41:00
- 2 - visible text lines: no
- 2 - visible text lines: —
- 1 - controls in order: button Last hour
- 1 - controls in order: button 6 hours
- 1 - controls in order: button 24 hours
- 1 - controls in order: button Close details
- 1 - controls in order: button Zoom to 13:40 to 13:42
- 1 = details and summaries: same items, other order or attributes
- 1 - visible text lines: Last hour
- 1 - visible text lines: 6 hours
- 1 - visible text lines: 24 hours
- 1 - visible text lines: IIS web sites W3SVC · 2 changes
- 1 - visible text lines: ×
- 1 - visible text lines: 13:40:45 to 13:41:00 London time. Restarted once after 39 minutes down.
- 1 - visible text lines: starting → running, back after 39 minutes down
- 1 - visible text lines: Zoom to 13:40 to 13:42
- 1 - visible text lines: 13:02:15
- 1 - visible text lines: running → stopped
- 1 - visible text lines: 1067
- 1 - visible text lines: starting → running
- 1 - visible text lines: yes
- 1 - element styles (6): div.tools[0] size: 346x121
- 1 - element styles (6): section.card[0] size: 346x1270
- 1 - element styles (6): span.g[1] color: rgb(11, 107, 87)
- 1 - element styles (6): span.g[1] backgroundColor: rgb(245, 245, 243)
- 1 - element styles (6): span.g[1] borderTopColor: rgb(11, 107, 87)
- 1 - element styles (6): details.chg[0] size: 320x279
- sample 419a3b7ca9d606e623112426 light 390 {"state":"changes","range":"6h"} path ["button 2 changes, IIS web sites, from 13:40:45"] shots/419a3b7ca9d606e623112426-light-390-pair.png

## Only in the prototype
- 17 visible text lines: Last hour
- 17 visible text lines: 6 hours
- 17 visible text lines: 24 hours
- 16 visible text lines: Tab reaches each service and each mark. Left and Right move between marks. Enter shows details.
- 14 visible text lines: no
- 14 visible text lines: —
- 9 controls in order: button Copy
- 9 visible text lines: Copy
- 8 visible text lines: 13:40:45
- 8 visible text lines: stopped → starting
- 8 visible text lines: 13:41:00
- 8 controls in order: button Close details
- 8 visible text lines: ×
- 7 visible text lines: 13:02:15
- 7 visible text lines: running → stopped
- 7 visible text lines: 1067
- 7 visible text lines: starting → running
- 7 visible text lines: yes
- 7 controls in order: button Last hour
- 7 controls in order: button 6 hours
- 7 controls in order: button 24 hours
- 4 element styles (5): div.tools[0] size: 346x121
- 4 element styles (5): section.card[0] size: 346x1270
- 4 element styles (5): details.chg[0] size: 320x279
- 3 visible text lines: Command line
- 3 visible text lines: unravis blackbox series --group services
- 3 visible text lines: AI tools (MCP)
- 3 visible text lines: blackbox_get_series
- 3 visible text lines: Code mode
- 3 visible text lines: unravis.blackbox_get_series
- 3 visible text lines: The same bars as numbers, plus the list of changes and the notes on services not found or left out.
- 3 visible text lines: Now: running. No change in the last 6 hours.
- 2 element styles (3): details.cmd[0] size: 998x257
- 1 visible text lines: Time (London)
- 1 visible text lines: Service
- 1 visible text lines: Change
- 1 visible text lines: Restart
- 1 visible text lines: Stop code
- 1 element styles (3): section.card[0] size: 998x790
- 1 element styles (3): details.chg[0] size: 964x144
- 1 visible text lines: Unravis Keeper UnravisKeeper
- 1 element styles (3): button.sv-lab[8] backgroundColor: rgb(16, 23, 20)
- 1 element styles (3): button.sv-lab[8] borderTopColor: rgb(63, 214, 176)
- 1 visible text lines: Changes too close to draw apart. The number says how many; teal when one is a restart. Select it to zoom in.
- 1 element styles (4): div.tools[0] size: 346x121
- 1 element styles (4): button.lg[5] backgroundColor: rgb(16, 23, 20)
- 1 element styles (4): button.lg[5] borderTopColor: rgb(63, 214, 176)
- 1 element styles (4): details.cmd[0] size: 346x497
- 1 visible text lines: Stop code 1067
- 1 visible text lines: An error: the program ended unexpectedly, as in a crash.
- 1 visible text lines: The number Windows keeps when a service stops.
- 1 element styles (3): div.tools[0] size: 346x121
- 1 element styles (3): section.card[0] size: 346x1270
- 1 element styles (3): details.chg[0] size: 320x279
- 1 visible text lines: IIS web sites W3SVC
- 1 visible text lines: Now: running. 3 changes in the last 6 hours.
- 1 visible text lines: Restarted once after 39 minutes down, in the last 6 hours.
- 1 element styles (5): button.sv-lab[0] backgroundColor: rgb(238, 238, 235)
- 1 element styles (5): button.sv-lab[0] borderTopColor: rgb(11, 107, 87)
- 1 controls in order: button Zoom to 13:40 to 13:42

## Only in the built screen
- 4 element styles (5): div.tools[0] size: 346x69
- 4 element styles (5): section.card[0] size: 346x1023
- 4 element styles (5): details.chg[0] size: 320x32
- 2 element styles (3): details.cmd[0] size: 998x46
- 1 element styles (3): section.card[0] size: 998x678
- 1 element styles (3): details.chg[0] size: 964x32
- 1 element styles (3): button.sv-lab[8] backgroundColor: rgba(0, 0, 0, 0)
- 1 element styles (3): button.sv-lab[8] borderTopColor: rgba(0, 0, 0, 0)
- 1 element styles (4): div.tools[0] size: 346x69
- 1 element styles (4): button.lg[5] backgroundColor: rgba(0, 0, 0, 0)
- 1 element styles (4): button.lg[5] borderTopColor: rgba(0, 0, 0, 0)
- 1 element styles (4): details.cmd[0] size: 346x46
- 1 element styles (3): div.tools[0] size: 346x69
- 1 element styles (3): section.card[0] size: 346x1023
- 1 element styles (3): details.chg[0] size: 320x32
- 1 element styles (5): button.sv-lab[0] backgroundColor: rgba(0, 0, 0, 0)
- 1 element styles (5): button.sv-lab[0] borderTopColor: rgba(0, 0, 0, 0)
- 1 element styles (6): div.tools[0] size: 346x69
- 1 element styles (6): section.card[0] size: 346x1023
- 1 element styles (6): span.g[1] color: rgb(255, 255, 255)
- 1 element styles (6): span.g[1] backgroundColor: rgb(11, 107, 87)
- 1 element styles (6): span.g[1] borderTopColor: rgb(255, 255, 255)
- 1 element styles (6): details.chg[0] size: 320x32
- 1 element styles (5): button.sv-lab[3] backgroundColor: rgba(0, 0, 0, 0)
- 1 element styles (5): button.sv-lab[3] borderTopColor: rgba(0, 0, 0, 0)
- 1 element styles (5): button.sv-lab[5] backgroundColor: rgba(0, 0, 0, 0)
- 1 element styles (5): button.sv-lab[5] borderTopColor: rgba(0, 0, 0, 0)
- 1 element styles (5): button.lg[0] backgroundColor: rgba(0, 0, 0, 0)
- 1 element styles (5): button.lg[0] borderTopColor: rgba(0, 0, 0, 0)

## Missing steps

## By screen
- 29 FAIL windows-services

## By fixture value
- 29 FAIL range=6h
- 16 FAIL state=keyboard
- 7 FAIL state=changes
- 2 FAIL state=command-line
- 2 FAIL state=many
- 1 FAIL state=flapping
- 1 FAIL state=gaps
