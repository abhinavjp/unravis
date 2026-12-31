# Gate summary

```
{"states":1315,"pass":1308,"fail":7,"missing":0}
```

## 3 x FAIL (built entry failed): built entry + controls in order + details and summaries + element styles (4) + visible text lines
Screens: windows-services 3
- 6 - controls in order: button Copy
- 6 - visible text lines: Copy
- 3 - controls in order: button Close details
- 3 = details and summaries: same items, other order or attributes
- 3 - visible text lines: ×
- 3 ~ built entry: null -> locator.click: Timeout 30000ms exceeded.
- 2 - visible text lines: no
- 2 - visible text lines: —
- 2 - controls in order: button Last hour
- 2 - controls in order: button 6 hours
- 2 - controls in order: button 24 hours
- 2 - visible text lines: Last hour
- 2 - visible text lines: 6 hours
- 2 - visible text lines: 24 hours
- 2 - visible text lines: Command line
- 2 - visible text lines: unravis blackbox series --group services
- 2 - visible text lines: AI tools (MCP)
- 2 - visible text lines: blackbox_get_series
- 2 - visible text lines: Code mode
- 2 - visible text lines: unravis.blackbox_get_series
- 2 - visible text lines: The same bars as numbers, plus the list of changes and the notes on services not found or left out.
- 2 - element styles (4): div.tools[0] size: 346x121
- 2 - element styles (4): details.cmd[0] size: 346x497
- 2 + element styles (4): div.tools[0] size: 346x69
- 2 + element styles (4): details.cmd[0] size: 346x46
- 1 - visible text lines: Windows reports it is running.
- 1 - visible text lines: Time (London)
- 1 - visible text lines: Service
- 1 - visible text lines: Change
- 1 - visible text lines: Restart
- sample d9d933c17d9fc8cf1b362205 dark 1440 {"state":"changes","range":"6h"} path ["button running"] shots/d9d933c17d9fc8cf1b362205-dark-1440-pair.png
- sample c3428d51d3737e75bb6dfb62 dark 390 {"state":"command-line","range":"6h"} path ["button SQL Server Agent (default instance)"] shots/c3428d51d3737e75bb6dfb62-dark-390-pair.png
- sample 2312ede4b58456a04b20530c dark 390 {"state":"command-line","range":"6h"} path ["button restart"] shots/2312ede4b58456a04b20530c-dark-390-pair.png

## 2 x FAIL: picture
Screens: windows-services 2
- 2 ~ picture: null -> null
- sample e42d9ffc8382eecd8e6bdb82 dark 1440 {"state":"keyboard","range":"6h"} path ["button SQL Server Agent for instance REPORTING"] shots/e42d9ffc8382eecd8e6bdb82-dark-1440-pair.png
- sample 6fd8684d19ac04b7f78df643 light 1440 {"state":"gaps","range":"6h"} path ["summary Use it from the command line"] shots/6fd8684d19ac04b7f78df643-light-1440-pair.png

## 1 x FAIL: picture + visible text lines
Screens: windows-services 1
- 1 - visible text lines: Tab reaches each service and each mark. Left and Right move between marks. Enter shows details.
- 1 ~ picture: null -> null
- sample 747dbc205d21ad9d2e1f69e1 dark 1440 {"state":"keyboard","range":"6h"} path ["summary All changes (3)"] shots/747dbc205d21ad9d2e1f69e1-dark-1440-pair.png

## 1 x FAIL (built entry failed): built entry + controls in order + details and summaries + element styles (3) + visible text lines
Screens: windows-services 1
- 3 - controls in order: button Copy
- 3 - visible text lines: Copy
- 1 - controls in order: button Close details
- 1 = details and summaries: same items, other order or attributes
- 1 - visible text lines: Memurai (Redis for Windows) Memurai
- 1 - visible text lines: ×
- 1 - visible text lines: Now: running. No change in the last 6 hours.
- 1 - visible text lines: Command line
- 1 - visible text lines: unravis blackbox series --group services
- 1 - visible text lines: AI tools (MCP)
- 1 - visible text lines: blackbox_get_series
- 1 - visible text lines: Code mode
- 1 - visible text lines: unravis.blackbox_get_series
- 1 - visible text lines: The same bars as numbers, plus the list of changes and the notes on services not found or left out.
- 1 - element styles (3): button.sv-lab[2] backgroundColor: rgb(238, 238, 235)
- 1 - element styles (3): button.sv-lab[2] borderTopColor: rgb(11, 107, 87)
- 1 - element styles (3): details.cmd[0] size: 998x257
- 1 + element styles (3): button.sv-lab[2] backgroundColor: rgba(0, 0, 0, 0)
- 1 + element styles (3): button.sv-lab[2] borderTopColor: rgba(0, 0, 0, 0)
- 1 + element styles (3): details.cmd[0] size: 998x46
- 1 ~ built entry: null -> locator.click: Timeout 30000ms exceeded.
- sample 6020841185e6c063d545d235 light 1440 {"state":"command-line","range":"6h"} path ["button Memurai (Redis for Windows)"] shots/6020841185e6c063d545d235-light-1440-pair.png

## Only in the prototype
- 9 controls in order: button Copy
- 9 visible text lines: Copy
- 4 controls in order: button Close details
- 4 visible text lines: ×
- 3 visible text lines: Command line
- 3 visible text lines: unravis blackbox series --group services
- 3 visible text lines: AI tools (MCP)
- 3 visible text lines: blackbox_get_series
- 3 visible text lines: Code mode
- 3 visible text lines: unravis.blackbox_get_series
- 3 visible text lines: The same bars as numbers, plus the list of changes and the notes on services not found or left out.
- 2 visible text lines: no
- 2 visible text lines: —
- 2 controls in order: button Last hour
- 2 controls in order: button 6 hours
- 2 controls in order: button 24 hours
- 2 visible text lines: Last hour
- 2 visible text lines: 6 hours
- 2 visible text lines: 24 hours
- 2 visible text lines: Now: running. No change in the last 6 hours.
- 2 element styles (4): div.tools[0] size: 346x121
- 2 element styles (4): details.cmd[0] size: 346x497
- 1 visible text lines: Windows reports it is running.
- 1 visible text lines: Time (London)
- 1 visible text lines: Service
- 1 visible text lines: Change
- 1 visible text lines: Restart
- 1 visible text lines: Stop code
- 1 visible text lines: 13:02:15
- 1 visible text lines: running → stopped
- 1 visible text lines: 1067
- 1 visible text lines: 13:40:45
- 1 visible text lines: stopped → starting
- 1 visible text lines: 13:41:00
- 1 visible text lines: starting → running
- 1 visible text lines: yes
- 1 element styles (4): section.card[0] size: 998x790
- 1 element styles (4): button.lg[0] backgroundColor: rgb(16, 23, 20)
- 1 element styles (4): button.lg[0] borderTopColor: rgb(63, 214, 176)
- 1 element styles (4): details.chg[0] size: 964x144
- 1 visible text lines: Tab reaches each service and each mark. Left and Right move between marks. Enter shows details.
- 1 visible text lines: SQL Server Agent (default instance) SQLSERVERAGENT
- 1 element styles (4): button.sv-lab[4] backgroundColor: rgb(16, 23, 20)
- 1 element styles (4): button.sv-lab[4] borderTopColor: rgb(63, 214, 176)
- 1 visible text lines: A teal turn arrow above the bar: the service restarted. A pause and resume is not a restart.
- 1 element styles (4): button.lg[4] backgroundColor: rgb(16, 23, 20)
- 1 element styles (4): button.lg[4] borderTopColor: rgb(63, 214, 176)
- 1 visible text lines: Memurai (Redis for Windows) Memurai
- 1 element styles (3): button.sv-lab[2] backgroundColor: rgb(238, 238, 235)
- 1 element styles (3): button.sv-lab[2] borderTopColor: rgb(11, 107, 87)
- 1 element styles (3): details.cmd[0] size: 998x257

## Only in the built screen
- 2 element styles (4): div.tools[0] size: 346x69
- 2 element styles (4): details.cmd[0] size: 346x46
- 1 element styles (4): section.card[0] size: 998x678
- 1 element styles (4): button.lg[0] backgroundColor: rgba(0, 0, 0, 0)
- 1 element styles (4): button.lg[0] borderTopColor: rgba(0, 0, 0, 0)
- 1 element styles (4): details.chg[0] size: 964x32
- 1 element styles (4): button.sv-lab[4] backgroundColor: rgba(0, 0, 0, 0)
- 1 element styles (4): button.sv-lab[4] borderTopColor: rgba(0, 0, 0, 0)
- 1 element styles (4): button.lg[4] backgroundColor: rgba(0, 0, 0, 0)
- 1 element styles (4): button.lg[4] borderTopColor: rgba(0, 0, 0, 0)
- 1 element styles (3): button.sv-lab[2] backgroundColor: rgba(0, 0, 0, 0)
- 1 element styles (3): button.sv-lab[2] borderTopColor: rgba(0, 0, 0, 0)
- 1 element styles (3): details.cmd[0] size: 998x46

## Missing steps

## By screen
- 7 FAIL windows-services

## By fixture value
- 7 FAIL range=6h
- 3 FAIL state=command-line
- 2 FAIL state=keyboard
- 1 FAIL state=changes
- 1 FAIL state=gaps
