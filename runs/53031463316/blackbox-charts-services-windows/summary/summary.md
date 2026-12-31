# Gate summary

```
{"states":1321,"pass":1238,"fail":57,"missing":26}
```

## 13 x FAIL (deviation): visible text lines
Screens: windows-services 13
- 13 - visible text lines: Last hour
- 13 - visible text lines: 6 hours
- 13 - visible text lines: 24 hours
- 13 - visible text lines: Tab reaches each service and each mark. Left and Right move between marks. Enter shows details.
- sample 7ef401afbb18336782a1a80b dark 390 {"state":"keyboard","range":"6h"} path ["button What stop code 1067 means"] shots/7ef401afbb18336782a1a80b-dark-390-pair.png
- sample c82c553b4f5d039736fa3aba dark 390 {"state":"keyboard","range":"6h"} path ["button change"] shots/c82c553b4f5d039736fa3aba-dark-390-pair.png
- sample 8ab9919d2720a0f69eb2f2cf dark 390 {"state":"keyboard","range":"6h"} path ["button About Windows services","button Got it"] shots/8ab9919d2720a0f69eb2f2cf-dark-390-pair.png
- sample 7a0dea99bfe8333c3970f9e9 light 390 {"state":"keyboard","range":"6h"} path [] shots/7a0dea99bfe8333c3970f9e9-light-390-pair.png

## 10 x FAIL: picture
Screens: windows-services 10
- 10 ~ picture: null -> null
- sample 34f6ad6d4ad4b339e32a58de dark 1440 {"state":"not-installed","range":"6h"} path [] shots/34f6ad6d4ad4b339e32a58de-dark-1440-pair.png
- sample 89f1be7734ed9cb76cdafbf5 dark 1440 {"state":"keyboard","range":"6h"} path ["button IIS process activation (app pools)"] shots/89f1be7734ed9cb76cdafbf5-dark-1440-pair.png
- sample 7832aeade53d47e13ec522d0 dark 1440 {"state":"keyboard","range":"6h"} path ["button Memurai (Redis for Windows)"] shots/7832aeade53d47e13ec522d0-dark-1440-pair.png
- sample f11c2e823edd8c2388d47c00 dark 1440 {"state":"keyboard","range":"6h"} path ["button SQL Server (default instance)"] shots/f11c2e823edd8c2388d47c00-dark-1440-pair.png

## 10 x FAIL (built entry failed): built entry + controls in order + details and summaries + element styles (3) + visible text lines
Screens: windows-services 10
- 27 - controls in order: button Copy
- 27 - visible text lines: Copy
- 10 - controls in order: button Close details
- 10 = details and summaries: same items, other order or attributes
- 10 - visible text lines: ×
- 10 ~ built entry: null -> locator.click: Timeout 30000ms exceeded.
- 9 - visible text lines: Command line
- 9 - visible text lines: unravis blackbox series --group services
- 9 - visible text lines: AI tools (MCP)
- 9 - visible text lines: blackbox_get_series
- 9 - visible text lines: Code mode
- 9 - visible text lines: unravis.blackbox_get_series
- 9 - visible text lines: The same bars as numbers, plus the list of changes and the notes on services not found or left out.
- 9 - element styles (3): details.cmd[0] size: 998x257
- 9 + element styles (3): details.cmd[0] size: 998x46
- 6 - visible text lines: Now: running. No change in the last 6 hours.
- 2 - visible text lines: no
- 2 - visible text lines: —
- 1 - controls in order: button Last hour
- 1 - controls in order: button 6 hours
- 1 - controls in order: button 24 hours
- 1 - visible text lines: Last hour
- 1 - visible text lines: 6 hours
- 1 - visible text lines: 24 hours
- 1 - visible text lines: Stop code 1067
- 1 - visible text lines: An error: the program ended unexpectedly, as in a crash.
- 1 - visible text lines: The number Windows keeps when a service stops.
- 1 - visible text lines: 13:02:15
- 1 - visible text lines: running → stopped
- 1 - visible text lines: 1067
- sample 81d07f957ea40fe3bdb10b84 dark 390 {"state":"changes","range":"6h"} path ["button What stop code 1067 means"] shots/81d07f957ea40fe3bdb10b84-dark-390-pair.png
- sample 8108246d6fd9219ed5cf5a46 light 1440 {"state":"command-line","range":"6h"} path ["button IIS process activation (app pools)"] shots/8108246d6fd9219ed5cf5a46-light-1440-pair.png
- sample 6020841185e6c063d545d235 light 1440 {"state":"command-line","range":"6h"} path ["button Memurai (Redis for Windows)"] shots/6020841185e6c063d545d235-light-1440-pair.png
- sample 66d8d10be0c1a0d3b9c6887d light 1440 {"state":"command-line","range":"6h"} path ["button SQL Server (default instance)"] shots/66d8d10be0c1a0d3b9c6887d-light-1440-pair.png

## 10 x FAIL (built entry failed): built entry + controls in order + details and summaries + element styles (4) + visible text lines
Screens: windows-services 10
- 18 - controls in order: button Copy
- 18 - visible text lines: Copy
- 10 - controls in order: button Close details
- 10 = details and summaries: same items, other order or attributes
- 10 - visible text lines: ×
- 10 ~ built entry: null -> locator.click: Timeout 30000ms exceeded.
- 8 - visible text lines: no
- 8 - visible text lines: —
- 6 - visible text lines: Command line
- 6 - visible text lines: unravis blackbox series --group services
- 6 - visible text lines: AI tools (MCP)
- 6 - visible text lines: blackbox_get_series
- 6 - visible text lines: Code mode
- 6 - visible text lines: unravis.blackbox_get_series
- 6 - visible text lines: The same bars as numbers, plus the list of changes and the notes on services not found or left out.
- 5 - controls in order: button Last hour
- 5 - controls in order: button 6 hours
- 5 - controls in order: button 24 hours
- 5 - visible text lines: Last hour
- 5 - visible text lines: 6 hours
- 5 - visible text lines: 24 hours
- 5 - element styles (4): div.tools[0] size: 346x121
- 5 - element styles (4): details.cmd[0] size: 346x497
- 5 + element styles (4): div.tools[0] size: 346x69
- 5 + element styles (4): details.cmd[0] size: 346x46
- 5 - visible text lines: 13:40:45
- 5 - visible text lines: stopped → starting
- 5 - visible text lines: 13:41:00
- 4 - visible text lines: Now: running. No change in the last 6 hours.
- 4 - visible text lines: Time (London)
- sample 4ae410ad359a45857fdd410c dark 390 {"state":"command-line","range":"6h"} path ["button IIS web sites"] shots/4ae410ad359a45857fdd410c-dark-390-pair.png
- sample 0392c4636d4d0f8f393bf0ed dark 390 {"state":"command-line","range":"6h"} path ["button SQL Server Agent for instance REPORTING"] shots/0392c4636d4d0f8f393bf0ed-dark-390-pair.png
- sample b913077bd1f398f4c1f0716b dark 390 {"state":"command-line","range":"6h"} path ["button change"] shots/b913077bd1f398f4c1f0716b-dark-390-pair.png
- sample 2312ede4b58456a04b20530c dark 390 {"state":"command-line","range":"6h"} path ["button restart"] shots/2312ede4b58456a04b20530c-dark-390-pair.png

## 5 x FAIL: picture + visible text lines
Screens: windows-services 5
- 5 - visible text lines: Tab reaches each service and each mark. Left and Right move between marks. Enter shows details.
- 5 ~ picture: null -> null
- sample 7a0dea99bfe8333c3970f9e9 dark 1440 {"state":"keyboard","range":"6h"} path [] shots/7a0dea99bfe8333c3970f9e9-dark-1440-pair.png
- sample eaaa68207fc0d8216a6c6bb0 dark 1440 {"state":"keyboard","range":"6h"} path ["button About Windows services"] shots/eaaa68207fc0d8216a6c6bb0-dark-1440-pair.png
- sample c82c553b4f5d039736fa3aba dark 1440 {"state":"keyboard","range":"6h"} path ["button change"] shots/c82c553b4f5d039736fa3aba-dark-1440-pair.png
- sample c82c553b4f5d039736fa3aba light 1440 {"state":"keyboard","range":"6h"} path ["button change"] shots/c82c553b4f5d039736fa3aba-light-1440-pair.png

## 3 x FAIL (built entry failed): built entry + controls in order + details and summaries + element styles (2) + visible text lines
Screens: windows-services 3
- 4 - visible text lines: no
- 4 - visible text lines: —
- 3 = details and summaries: same items, other order or attributes
- 3 ~ built entry: null -> locator.click: Timeout 30000ms exceeded.
- 3 - controls in order: button Copy
- 3 - visible text lines: Copy
- 2 = controls in order: same items, other order or attributes
- 2 - visible text lines: Time (London)
- 2 - visible text lines: Service
- 2 - visible text lines: Change
- 2 - visible text lines: Restart
- 2 - visible text lines: Stop code
- 2 - visible text lines: 13:02:15
- 2 - visible text lines: running → stopped
- 2 - visible text lines: 1067
- 2 - visible text lines: 13:40:45
- 2 - visible text lines: stopped → starting
- 2 - visible text lines: 13:41:00
- 2 - visible text lines: starting → running
- 2 - visible text lines: yes
- 2 - element styles (2): section.card[0] size: 998x790
- 2 - element styles (2): details.chg[0] size: 964x144
- 2 + element styles (2): section.card[0] size: 998x678
- 2 + element styles (2): details.chg[0] size: 964x32
- 1 - controls in order: button Close details
- 1 - visible text lines: IIS web sites W3SVC
- 1 - visible text lines: ×
- 1 - visible text lines: running → stopped.
- 1 - visible text lines: Seen at 13:02:15 London time (same as UTC).
- 1 - visible text lines: Stop code 1067. An error: the program ended unexpectedly, as in a crash.
- sample 1e90c2e60c2e3a2b4bc2119d dark 1440 {"state":"changes","range":"6h"} path [] shots/1e90c2e60c2e3a2b4bc2119d-dark-1440-pair.png
- sample c6ea95bb45b20aea52fff393 dark 1440 {"state":"command-line","range":"6h"} path ["button IIS web sites: running → stopped at 13:02:15"] shots/c6ea95bb45b20aea52fff393-dark-1440-pair.png
- sample 1e90c2e60c2e3a2b4bc2119d light 1440 {"state":"changes","range":"6h"} path [] shots/1e90c2e60c2e3a2b4bc2119d-light-1440-pair.png

## 2 x MISSING (not compared): built path + controls in order + element styles (2) + visible text lines at step "button IIS web sites"
Screens: windows-services 2
- 2 - controls in order: button Close details
- 2 - visible text lines: IIS web sites W3SVC
- 2 - visible text lines: ×
- 2 ~ built path: null -> MISSING at step 1: button "IIS web sites" · locator.click: Timeout 4000ms exceeded.
- 1 - visible text lines: Now: running. 3 changes in the last 6 hours.
- 1 - visible text lines: Restarted once after 39 minutes down, in the last 6 hours.
- 1 - element styles (2): button.sv-lab[0] backgroundColor: rgb(16, 23, 20)
- 1 - element styles (2): button.sv-lab[0] borderTopColor: rgb(63, 214, 176)
- 1 + element styles (2): button.sv-lab[0] backgroundColor: rgba(0, 0, 0, 0)
- 1 + element styles (2): button.sv-lab[0] borderTopColor: rgba(0, 0, 0, 0)
- 1 - visible text lines: Now: running. No change in the last 6 hours.
- 1 - element styles (2): button.sv-lab[2] backgroundColor: rgb(16, 23, 20)
- 1 - element styles (2): button.sv-lab[2] borderTopColor: rgb(63, 214, 176)
- 1 + element styles (2): button.sv-lab[2] backgroundColor: rgba(0, 0, 0, 0)
- 1 + element styles (2): button.sv-lab[2] borderTopColor: rgba(0, 0, 0, 0)
- sample fff6f491739dc037e4e7d256 dark 1440 {"state":"stopped-back","range":"6h"} path ["button IIS web sites"] shots/fff6f491739dc037e4e7d256-dark-1440-pair.png
- sample 88eca40f848a522b86874aed dark 1440 {"state":"many","range":"6h"} path ["button IIS web sites"] shots/88eca40f848a522b86874aed-dark-1440-pair.png

## 2 x MISSING (not compared): built path + controls in order + element styles (2) + visible text lines at step "button IIS process activation (app pools)"
Screens: windows-services 2
- 2 - controls in order: button Close details
- 2 - visible text lines: IIS process activation (app pools) WAS
- 2 - visible text lines: ×
- 2 - visible text lines: Now: running. No change in the last 6 hours.
- 2 + element styles (2): button.sv-lab[1] backgroundColor: rgba(0, 0, 0, 0)
- 2 + element styles (2): button.sv-lab[1] borderTopColor: rgba(0, 0, 0, 0)
- 2 ~ built path: null -> MISSING at step 1: button "IIS process activation (app pools)" · locator.click: Timeout 4000ms exceeded.
- 1 - element styles (2): button.sv-lab[1] backgroundColor: rgb(16, 23, 20)
- 1 - element styles (2): button.sv-lab[1] borderTopColor: rgb(63, 214, 176)
- 1 - element styles (2): button.sv-lab[1] backgroundColor: rgb(238, 238, 235)
- 1 - element styles (2): button.sv-lab[1] borderTopColor: rgb(11, 107, 87)
- sample ba685dfdd8800a9acfa47656 dark 1440 {"state":"many","range":"6h"} path ["button IIS process activation (app pools)"] shots/ba685dfdd8800a9acfa47656-dark-1440-pair.png
- sample ba685dfdd8800a9acfa47656 light 1440 {"state":"many","range":"6h"} path ["button IIS process activation (app pools)"] shots/ba685dfdd8800a9acfa47656-light-1440-pair.png

## 2 x MISSING (not compared): built path + controls in order + element styles (2) + visible text lines at step "button SQL Server Agent for instance TENANT04"
Screens: windows-services 2
- 2 - controls in order: button Close details
- 2 - visible text lines: SQL Server Agent for instance TENANT04 SQLAgent$TENANT04
- 2 - visible text lines: ×
- 2 - visible text lines: Now: running. No change in the last 6 hours.
- 2 + element styles (2): button.sv-lab[8] backgroundColor: rgba(0, 0, 0, 0)
- 2 + element styles (2): button.sv-lab[8] borderTopColor: rgba(0, 0, 0, 0)
- 2 ~ built path: null -> MISSING at step 1: button "SQL Server Agent for instance TENANT04" · locator.click: Timeout 4000ms exceeded.
- 1 - element styles (2): button.sv-lab[8] backgroundColor: rgb(16, 23, 20)
- 1 - element styles (2): button.sv-lab[8] borderTopColor: rgb(63, 214, 176)
- 1 - element styles (2): button.sv-lab[8] backgroundColor: rgb(238, 238, 235)
- 1 - element styles (2): button.sv-lab[8] borderTopColor: rgb(11, 107, 87)
- sample 2424661c148a16c1de28d6f7 dark 1440 {"state":"many","range":"6h"} path ["button SQL Server Agent for instance TENANT04"] shots/2424661c148a16c1de28d6f7-dark-1440-pair.png
- sample 2424661c148a16c1de28d6f7 light 1440 {"state":"many","range":"6h"} path ["button SQL Server Agent for instance TENANT04"] shots/2424661c148a16c1de28d6f7-light-1440-pair.png

## 2 x FAIL (built entry failed): built entry + controls in order + details and summaries + element styles (5) + visible text lines
Screens: windows-services 2
- 4 - visible text lines: no
- 4 - visible text lines: —
- 2 - controls in order: button Last hour
- 2 - controls in order: button 6 hours
- 2 - controls in order: button 24 hours
- 2 - controls in order: button Close details
- 2 = details and summaries: same items, other order or attributes
- 2 - visible text lines: Last hour
- 2 - visible text lines: 6 hours
- 2 - visible text lines: 24 hours
- 2 - visible text lines: ×
- 2 - visible text lines: 13:02:15
- 2 - visible text lines: running → stopped
- 2 - visible text lines: 1067
- 2 - visible text lines: 13:40:45
- 2 - visible text lines: stopped → starting
- 2 - visible text lines: 13:41:00
- 2 - visible text lines: starting → running
- 2 - visible text lines: yes
- 2 - element styles (5): div.tools[0] size: 346x121
- 2 - element styles (5): section.card[0] size: 346x1270
- 2 - element styles (5): details.chg[0] size: 320x279
- 2 + element styles (5): div.tools[0] size: 346x69
- 2 + element styles (5): section.card[0] size: 346x1023
- 2 + element styles (5): details.chg[0] size: 320x32
- 2 ~ built entry: null -> locator.click: Timeout 30000ms exceeded.
- 1 - visible text lines: SQL Server instance REPORTING MSSQL$REPORTING
- 1 - visible text lines: Now: running. No change in the last 6 hours.
- 1 - element styles (5): button.sv-lab[6] backgroundColor: rgb(16, 23, 20)
- 1 - element styles (5): button.sv-lab[6] borderTopColor: rgb(63, 214, 176)
- sample 45792fe3b836c7831dcfae33 dark 390 {"state":"changes","range":"6h"} path ["button SQL Server instance REPORTING"] shots/45792fe3b836c7831dcfae33-dark-390-pair.png
- sample d1e5cdc3eb168a423a6170a6 dark 390 {"state":"changes","range":"6h"} path ["button starting"] shots/d1e5cdc3eb168a423a6170a6-dark-390-pair.png

## 2 x MISSING (not compared): built path + controls in order + element styles (2) + visible text lines at step "button SQL Server (default instance)"
Screens: windows-services 2
- 2 - controls in order: button Close details
- 2 - visible text lines: SQL Server (default instance) MSSQLSERVER
- 2 - visible text lines: ×
- 2 - visible text lines: Now: running. No change in the last 6 hours.
- 2 ~ built path: null -> MISSING at step 1: button "SQL Server (default instance)" · locator.click: Timeout 4000ms exceeded.
- 1 - element styles (2): button.sv-lab[3] backgroundColor: rgb(238, 238, 235)
- 1 - element styles (2): button.sv-lab[3] borderTopColor: rgb(11, 107, 87)
- 1 + element styles (2): button.sv-lab[3] backgroundColor: rgba(0, 0, 0, 0)
- 1 + element styles (2): button.sv-lab[3] borderTopColor: rgba(0, 0, 0, 0)
- 1 - element styles (2): button.sv-lab[4] backgroundColor: rgb(238, 238, 235)
- 1 - element styles (2): button.sv-lab[4] borderTopColor: rgb(11, 107, 87)
- 1 + element styles (2): button.sv-lab[4] backgroundColor: rgba(0, 0, 0, 0)
- 1 + element styles (2): button.sv-lab[4] borderTopColor: rgba(0, 0, 0, 0)
- sample 388649ce94faaa2fd3e30acc light 1440 {"state":"paused","range":"6h"} path ["button SQL Server (default instance)"] shots/388649ce94faaa2fd3e30acc-light-1440-pair.png
- sample 85e1e86049e4f0ffcc179b2a light 1440 {"state":"many","range":"6h"} path ["button SQL Server (default instance)"] shots/85e1e86049e4f0ffcc179b2a-light-1440-pair.png

## 1 x MISSING (not compared): built path + controls in order + visible text lines at step "button What stop code 1067 means"
Screens: windows-services 1
- 1 - controls in order: button Close details
- 1 - visible text lines: Stop code 1067
- 1 - visible text lines: ×
- 1 - visible text lines: An error: the program ended unexpectedly, as in a crash.
- 1 - visible text lines: The number Windows keeps when a service stops.
- 1 ~ built path: null -> MISSING at step 1: button "What stop code 1067 means" · locator.click: Timeout 4000ms exceeded.
- sample 5b3158710ce687127c350bd4 dark 1440 {"state":"stopped-back","range":"6h"} path ["button What stop code 1067 means"] shots/5b3158710ce687127c350bd4-dark-1440-pair.png

## 1 x MISSING (not compared): built path + controls in order + details and summaries + headings in order + visible text lines at step "summary More"
Screens: windows-services 1
- 1 - headings in order: About this chart
- 1 - controls in order: summary More
- 1 - controls in order: button Got it
- 1 - details and summaries: summary More
- 1 - visible text lines: About this chart
- 1 - visible text lines: One bar per Windows service. The word in the bar is its state.
- 1 - visible text lines: Read every 15 seconds. A change happened between that reading and the one before.
- 1 - visible text lines: Stop code: the number Windows keeps when a service stops. 0 means Windows recorded no error.
- 1 - visible text lines: More
- 1 - visible text lines: Restart: counted since the recorder last started. A pause and resume is not one. A very fast restart can be missed.
- 1 - visible text lines: No reading means the state is not known. It is never drawn as stopped.
- 1 - visible text lines: A very short state is drawn 3 px wide so it stays visible. Its details give the real times.
- 1 - visible text lines: To watch another service, run the recorder's own command on the server, with the exact name:
- 1 - visible text lines: unravis-blackbox config set services.watch add <name>
- 1 - visible text lines: Got it
- 1 ~ built path: null -> MISSING at step 1: button "About Windows services" · locator.click: Timeout 4000ms exceeded.
- sample 5b7b6a170e3b0351ffff1c70 dark 1440 {"state":"paused","range":"6h"} path ["button About Windows services","summary More"] shots/5b7b6a170e3b0351ffff1c70-dark-1440-pair.png

## 1 x MISSING (not compared): built path at step "button Got it"
Screens: windows-services 1
- 1 ~ built path: null -> MISSING at step 1: button "About Windows services" · locator.click: Timeout 4000ms exceeded.
- sample dfff88ad58170f1564ad0f2a dark 1440 {"state":"paused","range":"6h"} path ["button About Windows services","button Got it"] shots/dfff88ad58170f1564ad0f2a-dark-1440-pair.png

## 1 x MISSING (not compared): built path + controls in order + details and summaries + element styles (1) + headings in order + visible text lines at step "button About Windows services"
Screens: windows-services 1
- 1 - headings in order: About this chart
- 1 - controls in order: summary More
- 1 - controls in order: button Got it
- 1 - details and summaries: summary More
- 1 - visible text lines: About this chart
- 1 - visible text lines: One bar per Windows service. The word in the bar is its state.
- 1 - visible text lines: Read every 15 seconds. A change happened between that reading and the one before.
- 1 - visible text lines: Stop code: the number Windows keeps when a service stops. 0 means Windows recorded no error.
- 1 - visible text lines: More
- 1 - visible text lines: Got it
- 1 - element styles (1): button.btn[0] size: 526x40
- 1 + element styles (1): button.btn[0] size: 192x32
- 1 ~ built path: null -> MISSING at step 1: button "About Windows services" · locator.click: Timeout 4000ms exceeded.
- sample f7a70c0823234c49eed7d2a1 dark 1440 {"state":"many","range":"6h"} path ["button About Windows services"] shots/f7a70c0823234c49eed7d2a1-dark-1440-pair.png

## 1 x MISSING (not compared): built path + controls in order + visible text lines at step "button What stop code 0 means"
Screens: windows-services 1
- 1 - controls in order: button Close details
- 1 - visible text lines: Stop code 0
- 1 - visible text lines: ×
- 1 - visible text lines: Windows recorded no error when it stopped.
- 1 - visible text lines: The number Windows keeps when a service stops.
- 1 ~ built path: null -> MISSING at step 1: button "What stop code 0 means" · locator.click: Timeout 4000ms exceeded.
- sample c1af01375355429c4ef08397 dark 1440 {"state":"many","range":"6h"} path ["button What stop code 0 means"] shots/c1af01375355429c4ef08397-dark-1440-pair.png

## 1 x MISSING (not compared): built path + controls in order + element styles (2) + visible text lines at step "button SQL Server Agent for instance TENANT01"
Screens: windows-services 1
- 1 - controls in order: button Close details
- 1 - visible text lines: SQL Server Agent for instance TENANT01 SQLAgent$TENANT01
- 1 - visible text lines: ×
- 1 - visible text lines: Now: running. No change in the last 6 hours.
- 1 - element styles (2): button.sv-lab[6] backgroundColor: rgb(16, 23, 20)
- 1 - element styles (2): button.sv-lab[6] borderTopColor: rgb(63, 214, 176)
- 1 + element styles (2): button.sv-lab[6] backgroundColor: rgba(0, 0, 0, 0)
- 1 + element styles (2): button.sv-lab[6] borderTopColor: rgba(0, 0, 0, 0)
- 1 ~ built path: null -> MISSING at step 1: button "SQL Server Agent for instance TENANT01" · locator.click: Timeout 4000ms exceeded.
- sample 5a43d1e7b25091355d6d248d dark 1440 {"state":"many","range":"6h"} path ["button SQL Server Agent for instance TENANT01"] shots/5a43d1e7b25091355d6d248d-dark-1440-pair.png

## 1 x FAIL (built entry failed): built entry + controls in order + details and summaries + element styles (2) + headings in order + visible text lines
Screens: windows-services 1
- 3 - controls in order: button Copy
- 3 - visible text lines: Copy
- 1 - headings in order: About this chart
- 1 - controls in order: summary More
- 1 - controls in order: button Got it
- 1 - details and summaries: summary More
- 1 - visible text lines: About this chart
- 1 - visible text lines: One bar per Windows service. The word in the bar is its state.
- 1 - visible text lines: Read every 15 seconds. A change happened between that reading and the one before.
- 1 - visible text lines: Stop code: the number Windows keeps when a service stops. 0 means Windows recorded no error.
- 1 - visible text lines: More
- 1 - visible text lines: Got it
- 1 - visible text lines: Command line
- 1 - visible text lines: unravis blackbox series --group services
- 1 - visible text lines: AI tools (MCP)
- 1 - visible text lines: blackbox_get_series
- 1 - visible text lines: Code mode
- 1 - visible text lines: unravis.blackbox_get_series
- 1 - visible text lines: The same bars as numbers, plus the list of changes and the notes on services not found or left out.
- 1 - element styles (2): button.btn[0] size: 526x40
- 1 - element styles (2): details.cmd[0] size: 998x257
- 1 + element styles (2): button.btn[0] size: 192x32
- 1 + element styles (2): details.cmd[0] size: 998x46
- 1 ~ built entry: null -> locator.click: Timeout 30000ms exceeded.
- sample 7c606b4598744bffe0ba53bc dark 1440 {"state":"command-line","range":"6h"} path ["button About Windows services"] shots/7c606b4598744bffe0ba53bc-dark-1440-pair.png

## 1 x MISSING (not compared): built path + controls in order + element styles (3) + visible text lines at step "button SQL Server instance TENANT04"
Screens: windows-services 1
- 1 - controls in order: button Last hour
- 1 - controls in order: button 6 hours
- 1 - controls in order: button 24 hours
- 1 - controls in order: button Close details
- 1 - visible text lines: Last hour
- 1 - visible text lines: 6 hours
- 1 - visible text lines: 24 hours
- 1 - visible text lines: SQL Server instance TENANT04 MSSQL$TENANT04
- 1 - visible text lines: ×
- 1 - visible text lines: Now: running. No change in the last 6 hours.
- 1 - element styles (3): div.tools[0] size: 346x121
- 1 - element styles (3): button.sv-lab[13] backgroundColor: rgb(16, 23, 20)
- 1 - element styles (3): button.sv-lab[13] borderTopColor: rgb(63, 214, 176)
- 1 + element styles (3): div.tools[0] size: 346x69
- 1 + element styles (3): button.sv-lab[13] backgroundColor: rgba(0, 0, 0, 0)
- 1 + element styles (3): button.sv-lab[13] borderTopColor: rgba(0, 0, 0, 0)
- 1 ~ built path: null -> MISSING at step 1: button "SQL Server instance TENANT04" · locator.click: Timeout 4000ms exceeded.
- sample 95e5a86db071f5f07fa37bb6 dark 390 {"state":"many","range":"6h"} path ["button SQL Server instance TENANT04"] shots/95e5a86db071f5f07fa37bb6-dark-390-pair.png

## 1 x MISSING (not compared): built path + controls in order + element styles (54) + visible text lines at step "button Zoom to 11:38 to 11:42"
Screens: windows-services 1
- 1 - controls in order: button Last hour
- 1 - controls in order: button 6 hours
- 1 - controls in order: button 24 hours
- 1 - controls in order: button Back to the wider range
- 1 - controls in order: button SQL Server Agent for instance TENANT03: running → stopped at 11:12:30
- 1 - controls in order: button 2 changes, SQL Server Agent for instance TENANT03, from 11:40:00
- 1 + controls in order: button 3 changes, SQL Server Agent for instance TENANT03, from 11:12:30
- 1 - visible text lines: Last hour
- 1 - visible text lines: 6 hours
- 1 - visible text lines: 24 hours
- 1 - visible text lines: Zoomed to 11:05 to 11:48
- 1 - visible text lines: Back to the wider range
- 1 - visible text lines: 11:05
- 1 - visible text lines: 11:26
- 1 - visible text lines: 11:48
- 1 + visible text lines: 08:30
- 1 + visible text lines: 11:30
- 1 + visible text lines: 14:30
- 1 + visible text lines: 3
- 1 - element styles (54): div.tools[0] size: 346x201
- 1 - element styles (54): button.btn[0] fontSize: 13px
- 1 - element styles (54): button.btn[0] lineHeight: 19.5px
- 1 - element styles (54): button.btn[1] fontSize: 14px
- 1 - element styles (54): button.btn[1] lineHeight: 21px
- 1 - element styles (54): button.btn[1] size: 170x44
- 1 - element styles (54): section.card[0] size: 346x1555
- 1 - element styles (54): div.lane[0] size: 320x1032
- 1 - element styles (54): ul.lane[0] size: 320x958
- 1 - element styles (54): li.sv[0] size: 320x58
- 1 - element styles (54): div.nw.seg[0] backgroundColor: color(srgb 0.247059 0.698039 0.498039 / 0.3)
- sample 8daf09e0309e9be1b9d02beb dark 390 {"state":"many","range":"6h"} path ["button 2 changes, SQL Server Agent for instance TENANT03, from 11:40:00","button Zoom to 11:38 to 11:42"] shots/8daf09e0309e9be1b9d02beb-dark-390-pair.png

## 1 x FAIL (built entry failed): built entry + controls in order + details and summaries + element styles (4) + headings in order + visible text lines
Screens: windows-services 1
- 2 - visible text lines: no
- 2 - visible text lines: —
- 1 - headings in order: About this chart
- 1 - controls in order: button Last hour
- 1 - controls in order: button 6 hours
- 1 - controls in order: button 24 hours
- 1 - controls in order: summary More
- 1 - controls in order: button Got it
- 1 - details and summaries: summary More
- 1 - visible text lines: Last hour
- 1 - visible text lines: 6 hours
- 1 - visible text lines: 24 hours
- 1 - visible text lines: About this chart
- 1 - visible text lines: One bar per Windows service. The word in the bar is its state.
- 1 - visible text lines: Read every 15 seconds. A change happened between that reading and the one before.
- 1 - visible text lines: Stop code: the number Windows keeps when a service stops. 0 means Windows recorded no error.
- 1 - visible text lines: More
- 1 - visible text lines: Restart: counted since the recorder last started. A pause and resume is not one. A very fast restart can be missed.
- 1 - visible text lines: No reading means the state is not known. It is never drawn as stopped.
- 1 - visible text lines: A very short state is drawn 3 px wide so it stays visible. Its details give the real times.
- 1 - visible text lines: To watch another service, run the recorder's own command on the server, with the exact name:
- 1 - visible text lines: unravis-blackbox config set services.watch add <name>
- 1 - visible text lines: Got it
- 1 - visible text lines: 13:02:15
- 1 - visible text lines: running → stopped
- 1 - visible text lines: 1067
- 1 - visible text lines: 13:40:45
- 1 - visible text lines: stopped → starting
- 1 - visible text lines: 13:41:00
- 1 - visible text lines: starting → running
- sample 9b53a031dd6b959e5a167b81 dark 390 {"state":"changes","range":"6h"} path ["button About Windows services","summary More"] shots/9b53a031dd6b959e5a167b81-dark-390-pair.png

## 1 x FAIL (built entry failed): built entry + controls in order + details and summaries + element styles (3) + headings in order + visible text lines
Screens: windows-services 1
- 3 - controls in order: button Copy
- 3 - visible text lines: Copy
- 1 - headings in order: About this chart
- 1 - controls in order: button Last hour
- 1 - controls in order: button 6 hours
- 1 - controls in order: button 24 hours
- 1 - controls in order: summary More
- 1 - controls in order: button Got it
- 1 - details and summaries: summary More
- 1 - visible text lines: Last hour
- 1 - visible text lines: 6 hours
- 1 - visible text lines: 24 hours
- 1 - visible text lines: About this chart
- 1 - visible text lines: One bar per Windows service. The word in the bar is its state.
- 1 - visible text lines: Read every 15 seconds. A change happened between that reading and the one before.
- 1 - visible text lines: Stop code: the number Windows keeps when a service stops. 0 means Windows recorded no error.
- 1 - visible text lines: More
- 1 - visible text lines: Restart: counted since the recorder last started. A pause and resume is not one. A very fast restart can be missed.
- 1 - visible text lines: No reading means the state is not known. It is never drawn as stopped.
- 1 - visible text lines: A very short state is drawn 3 px wide so it stays visible. Its details give the real times.
- 1 - visible text lines: To watch another service, run the recorder's own command on the server, with the exact name:
- 1 - visible text lines: unravis-blackbox config set services.watch add <name>
- 1 - visible text lines: Got it
- 1 - visible text lines: Command line
- 1 - visible text lines: unravis blackbox series --group services
- 1 - visible text lines: AI tools (MCP)
- 1 - visible text lines: blackbox_get_series
- 1 - visible text lines: Code mode
- 1 - visible text lines: unravis.blackbox_get_series
- 1 - visible text lines: The same bars as numbers, plus the list of changes and the notes on services not found or left out.
- sample 91709c796cd2ae9d167aa11c dark 390 {"state":"command-line","range":"6h"} path ["button About Windows services","summary More"] shots/91709c796cd2ae9d167aa11c-dark-390-pair.png

## 1 x MISSING (not compared): built path + controls in order + element styles (3) + visible text lines at step "button 2 changes, IIS web sites, from 13:40:45"
Screens: windows-services 1
- 1 - controls in order: button Close details
- 1 - controls in order: button Zoom to 13:39 to 13:43
- 1 - visible text lines: IIS web sites W3SVC · 2 changes
- 1 - visible text lines: ×
- 1 - visible text lines: 13:40:45 to 13:41:00 London time. Restarted once after 39 minutes down.
- 1 - visible text lines: 13:40:45
- 1 - visible text lines: stopped → starting
- 1 - visible text lines: 13:41:00
- 1 - visible text lines: starting → running, back after 39 minutes down
- 1 - visible text lines: Zoom to 13:39 to 13:43
- 1 - element styles (3): span.g[1] color: rgb(11, 107, 87)
- 1 - element styles (3): span.g[1] backgroundColor: rgb(245, 245, 243)
- 1 - element styles (3): span.g[1] borderTopColor: rgb(11, 107, 87)
- 1 + element styles (3): span.g[1] color: rgb(255, 255, 255)
- 1 + element styles (3): span.g[1] backgroundColor: rgb(11, 107, 87)
- 1 + element styles (3): span.g[1] borderTopColor: rgb(255, 255, 255)
- 1 ~ built path: null -> MISSING at step 1: button "2 changes, IIS web sites, from 13:40:45" · locator.click: Timeout 4000ms exceeded.
- sample f2f6670c0dde56cc350e9a7f light 1440 {"state":"stopped-back","range":"6h"} path ["button 2 changes, IIS web sites, from 13:40:45"] shots/f2f6670c0dde56cc350e9a7f-light-1440-pair.png

## 1 x MISSING (not compared): built path + controls in order + element styles (2) + visible text lines at step "button Memurai (Redis for Windows)"
Screens: windows-services 1
- 1 - controls in order: button Close details
- 1 - visible text lines: Memurai (Redis for Windows) Memurai
- 1 - visible text lines: ×
- 1 - visible text lines: Now: running. No change in the last 6 hours.
- 1 - element styles (2): button.sv-lab[2] backgroundColor: rgb(238, 238, 235)
- 1 - element styles (2): button.sv-lab[2] borderTopColor: rgb(11, 107, 87)
- 1 + element styles (2): button.sv-lab[2] backgroundColor: rgba(0, 0, 0, 0)
- 1 + element styles (2): button.sv-lab[2] borderTopColor: rgba(0, 0, 0, 0)
- 1 ~ built path: null -> MISSING at step 1: button "Memurai (Redis for Windows)" · locator.click: Timeout 4000ms exceeded.
- sample d59416d8a0a70431000de476 light 1440 {"state":"paused","range":"6h"} path ["button Memurai (Redis for Windows)"] shots/d59416d8a0a70431000de476-light-1440-pair.png

## 1 x MISSING (not compared): built path + controls in order + element styles (1) + visible text lines at step "button SQL Server Agent for instance TENANT03: running → stopped at 11:12:30"
Screens: windows-services 1
- 1 - controls in order: button Close details
- 1 - visible text lines: SQL Server Agent for instance TENANT03 SQLAgent$TENANT03
- 1 - visible text lines: ×
- 1 - visible text lines: running → stopped.
- 1 - visible text lines: Seen at 11:12:30 London time (same as UTC).
- 1 - visible text lines: Stop code 0. Windows recorded no error when it stopped.
- 1 - element styles (1): span.g[0] backgroundColor: rgb(22, 25, 29)
- 1 + element styles (1): span.g[0] backgroundColor: rgb(245, 245, 243)
- 1 ~ built path: null -> MISSING at step 1: button "SQL Server Agent for instance TENANT03: running → stopped at 11:12:30" · locator.click: Timeout 4000ms exceeded.
- sample 80b0100d1be17998c43b90ad light 1440 {"state":"many","range":"6h"} path ["button SQL Server Agent for instance TENANT03: running → stopped at 11:12:30"] shots/80b0100d1be17998c43b90ad-light-1440-pair.png

## 1 x MISSING (not compared): built path + controls in order + element styles (3) + visible text lines at step "button 2 changes, SQL Server Agent for instance TENANT03, from 11:40:00"
Screens: windows-services 1
- 1 - controls in order: button Close details
- 1 - controls in order: button Zoom to 11:38 to 11:42
- 1 - visible text lines: SQL Server Agent for instance TENANT03 SQLAgent$TENANT03 · 2 changes
- 1 - visible text lines: ×
- 1 - visible text lines: 11:40:00 to 11:40:15 London time. Restarted once after 28 minutes down.
- 1 - visible text lines: 11:40:00
- 1 - visible text lines: stopped → starting
- 1 - visible text lines: 11:40:15
- 1 - visible text lines: starting → running, back after 28 minutes down
- 1 - visible text lines: Zoom to 11:38 to 11:42
- 1 - element styles (3): span.g[1] color: rgb(11, 107, 87)
- 1 - element styles (3): span.g[1] backgroundColor: rgb(245, 245, 243)
- 1 - element styles (3): span.g[1] borderTopColor: rgb(11, 107, 87)
- 1 + element styles (3): span.g[1] color: rgb(255, 255, 255)
- 1 + element styles (3): span.g[1] backgroundColor: rgb(11, 107, 87)
- 1 + element styles (3): span.g[1] borderTopColor: rgb(255, 255, 255)
- 1 ~ built path: null -> MISSING at step 1: button "2 changes, SQL Server Agent for instance TENANT03, from 11:40:00" · locator.click: Timeout 4000ms exceeded.
- sample 613eaed6a9c42664f1a5f3c7 light 1440 {"state":"many","range":"6h"} path ["button 2 changes, SQL Server Agent for instance TENANT03, from 11:40:00"] shots/613eaed6a9c42664f1a5f3c7-light-1440-pair.png

## 1 x MISSING (not compared): built path + controls in order + element styles (2) + visible text lines at step "button SQL Server Agent (default instance)"
Screens: windows-services 1
- 1 - controls in order: button Close details
- 1 - visible text lines: SQL Server Agent (default instance) SQLSERVERAGENT
- 1 - visible text lines: ×
- 1 - visible text lines: Now: running. No change in the last 6 hours.
- 1 - element styles (2): button.sv-lab[5] backgroundColor: rgb(238, 238, 235)
- 1 - element styles (2): button.sv-lab[5] borderTopColor: rgb(11, 107, 87)
- 1 + element styles (2): button.sv-lab[5] backgroundColor: rgba(0, 0, 0, 0)
- 1 + element styles (2): button.sv-lab[5] borderTopColor: rgba(0, 0, 0, 0)
- 1 ~ built path: null -> MISSING at step 1: button "SQL Server Agent (default instance)" · locator.click: Timeout 4000ms exceeded.
- sample 8e317e6e787a176b53c5f88d light 1440 {"state":"many","range":"6h"} path ["button SQL Server Agent (default instance)"] shots/8e317e6e787a176b53c5f88d-light-1440-pair.png

## 1 x MISSING (not compared): built path + controls in order + element styles (2) + visible text lines at step "button SQL Server Agent for instance TENANT02"
Screens: windows-services 1
- 1 - controls in order: button Close details
- 1 - visible text lines: SQL Server Agent for instance TENANT02 SQLAgent$TENANT02
- 1 - visible text lines: ×
- 1 - visible text lines: Now: running. No change in the last 6 hours.
- 1 - element styles (2): button.sv-lab[7] backgroundColor: rgb(238, 238, 235)
- 1 - element styles (2): button.sv-lab[7] borderTopColor: rgb(11, 107, 87)
- 1 + element styles (2): button.sv-lab[7] backgroundColor: rgba(0, 0, 0, 0)
- 1 + element styles (2): button.sv-lab[7] borderTopColor: rgba(0, 0, 0, 0)
- 1 ~ built path: null -> MISSING at step 1: button "SQL Server Agent for instance TENANT02" · locator.click: Timeout 4000ms exceeded.
- sample 24f6728731e7ea690e6c91c1 light 1440 {"state":"many","range":"6h"} path ["button SQL Server Agent for instance TENANT02"] shots/24f6728731e7ea690e6c91c1-light-1440-pair.png

## 1 x MISSING (not compared): built path + controls in order + element styles (2) + visible text lines at step "button SQL Server Agent for instance TENANT05"
Screens: windows-services 1
- 1 - controls in order: button Close details
- 1 - visible text lines: SQL Server Agent for instance TENANT05 SQLAgent$TENANT05
- 1 - visible text lines: ×
- 1 - visible text lines: Now: running. No change in the last 6 hours.
- 1 - element styles (2): button.sv-lab[9] backgroundColor: rgb(238, 238, 235)
- 1 - element styles (2): button.sv-lab[9] borderTopColor: rgb(11, 107, 87)
- 1 + element styles (2): button.sv-lab[9] backgroundColor: rgba(0, 0, 0, 0)
- 1 + element styles (2): button.sv-lab[9] borderTopColor: rgba(0, 0, 0, 0)
- 1 ~ built path: null -> MISSING at step 1: button "SQL Server Agent for instance TENANT05" · locator.click: Timeout 4000ms exceeded.
- sample 85cd1690705b306c5bd2467e light 1440 {"state":"many","range":"6h"} path ["button SQL Server Agent for instance TENANT05"] shots/85cd1690705b306c5bd2467e-light-1440-pair.png

## 1 x MISSING (not compared): built path + controls in order + element styles (2) + visible text lines at step "button SQL Server instance TENANT01"
Screens: windows-services 1
- 1 - controls in order: button Close details
- 1 - visible text lines: SQL Server instance TENANT01 MSSQL$TENANT01
- 1 - visible text lines: ×
- 1 - visible text lines: Now: running. No change in the last 6 hours.
- 1 - element styles (2): button.sv-lab[10] backgroundColor: rgb(238, 238, 235)
- 1 - element styles (2): button.sv-lab[10] borderTopColor: rgb(11, 107, 87)
- 1 + element styles (2): button.sv-lab[10] backgroundColor: rgba(0, 0, 0, 0)
- 1 + element styles (2): button.sv-lab[10] borderTopColor: rgba(0, 0, 0, 0)
- 1 ~ built path: null -> MISSING at step 1: button "SQL Server instance TENANT01" · locator.click: Timeout 4000ms exceeded.
- sample b155e634b85130f09a320740 light 1440 {"state":"many","range":"6h"} path ["button SQL Server instance TENANT01"] shots/b155e634b85130f09a320740-light-1440-pair.png

## 1 x FAIL (built entry failed): built entry + controls in order + details and summaries + element styles (19) + visible text lines
Screens: windows-services 1
- 3 - controls in order: button Copy
- 3 - visible text lines: Copy
- 2 + visible text lines: 2
- 1 - controls in order: button IIS web sites: stopped → starting at 13:40:45
- 1 - controls in order: button IIS web sites: starting → running, back after 39 minutes down at 13:41:00
- 1 - controls in order: summary All changes (2)
- 1 + controls in order: button IIS web sites: running → stopped at 13:02:15
- 1 + controls in order: button 2 changes, IIS web sites, from 13:40:45
- 1 + controls in order: button 2 grouped
- 1 + controls in order: summary All changes (3)
- 1 - details and summaries: summary All changes (2)
- 1 + details and summaries: summary All changes (3)
- 1 - visible text lines: 13:02:15 to 13:41:00, running again now. The stop began before this view. Stop code 1067: a crash.?
- 1 - visible text lines: 13:39:00
- 1 - visible text lines: 13:40:00
- 1 - visible text lines: 13:41:00
- 1 - visible text lines: 13:42:00
- 1 - visible text lines: 13:43:00
- 1 - visible text lines: All changes (2)
- 1 - visible text lines: Command line
- 1 - visible text lines: unravis blackbox series --group services
- 1 - visible text lines: AI tools (MCP)
- 1 - visible text lines: blackbox_get_series
- 1 - visible text lines: Code mode
- 1 - visible text lines: unravis.blackbox_get_series
- 1 - visible text lines: The same bars as numbers, plus the list of changes and the notes on services not found or left out.
- 1 + visible text lines: 13:02:15 to 13:41:00, running again now. Stop code 1067: a crash.?
- 1 + visible text lines: 08:30
- 1 + visible text lines: 10:00
- 1 + visible text lines: 11:30
- sample ce8ff569897a78952e34fc96 light 1440 {"state":"command-line","range":"6h"} path ["button 2 changes, IIS web sites, from 13:40:45","button Zoom to 13:39 to 13:43"] shots/ce8ff569897a78952e34fc96-light-1440-pair.png

## 1 x MISSING (not compared): built path + controls in order + element styles (3) + visible text lines at step "button SQL Server Agent (default instance)"
Screens: windows-services 1
- 1 - controls in order: button Last hour
- 1 - controls in order: button 6 hours
- 1 - controls in order: button 24 hours
- 1 - controls in order: button Close details
- 1 - visible text lines: Last hour
- 1 - visible text lines: 6 hours
- 1 - visible text lines: 24 hours
- 1 - visible text lines: SQL Server Agent (default instance) SQLSERVERAGENT
- 1 - visible text lines: ×
- 1 - visible text lines: Now: running. No change in the last 6 hours.
- 1 - element styles (3): div.tools[0] size: 346x121
- 1 - element styles (3): button.sv-lab[5] backgroundColor: rgb(238, 238, 235)
- 1 - element styles (3): button.sv-lab[5] borderTopColor: rgb(11, 107, 87)
- 1 + element styles (3): div.tools[0] size: 346x69
- 1 + element styles (3): button.sv-lab[5] backgroundColor: rgba(0, 0, 0, 0)
- 1 + element styles (3): button.sv-lab[5] borderTopColor: rgba(0, 0, 0, 0)
- 1 ~ built path: null -> MISSING at step 1: button "SQL Server Agent (default instance)" · locator.click: Timeout 4000ms exceeded.
- sample 8e317e6e787a176b53c5f88d light 390 {"state":"many","range":"6h"} path ["button SQL Server Agent (default instance)"] shots/8e317e6e787a176b53c5f88d-light-390-pair.png

## 1 x MISSING (not compared): built path + controls in order + element styles (3) + visible text lines at step "button SQL Server instance TENANT01"
Screens: windows-services 1
- 1 - controls in order: button Last hour
- 1 - controls in order: button 6 hours
- 1 - controls in order: button 24 hours
- 1 - controls in order: button Close details
- 1 - visible text lines: Last hour
- 1 - visible text lines: 6 hours
- 1 - visible text lines: 24 hours
- 1 - visible text lines: SQL Server instance TENANT01 MSSQL$TENANT01
- 1 - visible text lines: ×
- 1 - visible text lines: Now: running. No change in the last 6 hours.
- 1 - element styles (3): div.tools[0] size: 346x121
- 1 - element styles (3): button.sv-lab[10] backgroundColor: rgb(238, 238, 235)
- 1 - element styles (3): button.sv-lab[10] borderTopColor: rgb(11, 107, 87)
- 1 + element styles (3): div.tools[0] size: 346x69
- 1 + element styles (3): button.sv-lab[10] backgroundColor: rgba(0, 0, 0, 0)
- 1 + element styles (3): button.sv-lab[10] borderTopColor: rgba(0, 0, 0, 0)
- 1 ~ built path: null -> MISSING at step 1: button "SQL Server instance TENANT01" · locator.click: Timeout 4000ms exceeded.
- sample b155e634b85130f09a320740 light 390 {"state":"many","range":"6h"} path ["button SQL Server instance TENANT01"] shots/b155e634b85130f09a320740-light-390-pair.png

## Only in the prototype
- 57 controls in order: button Copy
- 57 visible text lines: Copy
- 45 controls in order: button Close details
- 45 visible text lines: ×
- 27 visible text lines: Now: running. No change in the last 6 hours.
- 27 visible text lines: Last hour
- 27 visible text lines: 6 hours
- 27 visible text lines: 24 hours
- 20 visible text lines: no
- 20 visible text lines: —
- 19 visible text lines: Command line
- 19 visible text lines: unravis blackbox series --group services
- 19 visible text lines: AI tools (MCP)
- 19 visible text lines: blackbox_get_series
- 19 visible text lines: Code mode
- 19 visible text lines: unravis.blackbox_get_series
- 19 visible text lines: The same bars as numbers, plus the list of changes and the notes on services not found or left out.
- 18 visible text lines: Tab reaches each service and each mark. Left and Right move between marks. Enter shows details.
- 14 controls in order: button Last hour
- 14 controls in order: button 6 hours
- 14 controls in order: button 24 hours
- 13 visible text lines: stopped → starting
- 13 visible text lines: 13:41:00
- 12 visible text lines: 13:40:45
- 10 visible text lines: 13:02:15
- 10 visible text lines: running → stopped
- 10 visible text lines: 1067
- 10 visible text lines: starting → running
- 10 visible text lines: yes
- 9 element styles (3): details.cmd[0] size: 998x257
- 6 visible text lines: Time (London)
- 6 visible text lines: Service
- 6 visible text lines: Change
- 6 visible text lines: Restart
- 6 visible text lines: Stop code
- 6 element styles (4): div.tools[0] size: 346x121
- 5 headings in order: About this chart
- 5 controls in order: summary More
- 5 controls in order: button Got it
- 5 details and summaries: summary More
- 5 visible text lines: About this chart
- 5 visible text lines: One bar per Windows service. The word in the bar is its state.
- 5 visible text lines: Read every 15 seconds. A change happened between that reading and the one before.
- 5 visible text lines: Stop code: the number Windows keeps when a service stops. 0 means Windows recorded no error.
- 5 visible text lines: More
- 5 visible text lines: Got it
- 5 element styles (3): div.tools[0] size: 346x121
- 5 element styles (4): details.cmd[0] size: 346x497
- 4 visible text lines: IIS web sites W3SVC
- 4 element styles (4): section.card[0] size: 998x790
- 4 element styles (4): details.chg[0] size: 964x144
- 3 visible text lines: The number Windows keeps when a service stops.
- 3 visible text lines: Restart: counted since the recorder last started. A pause and resume is not one. A very fast restart can be missed.
- 3 visible text lines: No reading means the state is not known. It is never drawn as stopped.
- 3 visible text lines: A very short state is drawn 3 px wide so it stays visible. Its details give the real times.
- 3 visible text lines: To watch another service, run the recorder's own command on the server, with the exact name:
- 3 visible text lines: unravis-blackbox config set services.watch add <name>
- 3 visible text lines: IIS process activation (app pools) WAS
- 3 visible text lines: SQL Server instance REPORTING MSSQL$REPORTING
- 3 visible text lines: Memurai (Redis for Windows) Memurai

## Only in the built screen
- 9 element styles (3): details.cmd[0] size: 998x46
- 6 element styles (4): div.tools[0] size: 346x69
- 5 element styles (3): div.tools[0] size: 346x69
- 5 element styles (4): details.cmd[0] size: 346x46
- 4 element styles (4): section.card[0] size: 998x678
- 4 element styles (4): details.chg[0] size: 964x32
- 2 element styles (2): button.sv-lab[1] backgroundColor: rgba(0, 0, 0, 0)
- 2 element styles (2): button.sv-lab[1] borderTopColor: rgba(0, 0, 0, 0)
- 2 element styles (2): button.sv-lab[2] backgroundColor: rgba(0, 0, 0, 0)
- 2 element styles (2): button.sv-lab[2] borderTopColor: rgba(0, 0, 0, 0)
- 2 element styles (2): button.sv-lab[8] backgroundColor: rgba(0, 0, 0, 0)
- 2 element styles (2): button.sv-lab[8] borderTopColor: rgba(0, 0, 0, 0)
- 2 element styles (2): section.card[0] size: 998x678
- 2 element styles (2): details.chg[0] size: 964x32
- 2 element styles (2): details.cmd[0] size: 998x46
- 2 visible text lines: 08:30
- 2 visible text lines: 11:30
- 2 visible text lines: 14:30
- 2 element styles (5): div.tools[0] size: 346x69
- 2 element styles (5): section.card[0] size: 346x1023
- 2 element styles (5): details.chg[0] size: 320x32
- 2 element styles (4): button.lg[4] backgroundColor: rgba(0, 0, 0, 0)
- 2 element styles (4): button.lg[4] borderTopColor: rgba(0, 0, 0, 0)
- 2 element styles (3): span.g[1] color: rgb(255, 255, 255)
- 2 element styles (3): span.g[1] backgroundColor: rgb(11, 107, 87)
- 2 element styles (3): span.g[1] borderTopColor: rgb(255, 255, 255)
- 2 visible text lines: 2
- 1 element styles (2): button.sv-lab[0] backgroundColor: rgba(0, 0, 0, 0)
- 1 element styles (2): button.sv-lab[0] borderTopColor: rgba(0, 0, 0, 0)
- 1 element styles (1): button.btn[0] size: 192x32
- 1 element styles (2): button.sv-lab[6] backgroundColor: rgba(0, 0, 0, 0)
- 1 element styles (2): button.sv-lab[6] borderTopColor: rgba(0, 0, 0, 0)
- 1 element styles (2): button.btn[0] size: 192x32
- 1 element styles (2): span.g[0] backgroundColor: rgb(5, 8, 7)
- 1 element styles (3): button.sv-lab[13] backgroundColor: rgba(0, 0, 0, 0)
- 1 element styles (3): button.sv-lab[13] borderTopColor: rgba(0, 0, 0, 0)
- 1 controls in order: button 3 changes, SQL Server Agent for instance TENANT03, from 11:12:30
- 1 visible text lines: 3
- 1 element styles (54): div.tools[0] size: 346x69
- 1 element styles (54): button.btn[0] fontSize: 14px
- 1 element styles (54): button.btn[0] lineHeight: 21px
- 1 element styles (54): button.btn[1] fontSize: 13px
- 1 element styles (54): button.btn[1] lineHeight: 19.5px
- 1 element styles (54): button.btn[1] size: 192x44
- 1 element styles (54): section.card[0] size: 346x1569
- 1 element styles (54): div.lane[0] size: 320x1046
- 1 element styles (54): ul.lane[0] size: 320x972
- 1 element styles (54): li.sv[0] size: 320x72
- 1 element styles (54): div.nw.seg[0] backgroundColor: color(srgb 1 0.482353 0.447059 / 0.42)
- 1 element styles (54): div.nw.seg[0] borderTopColor: rgb(255, 123, 114)
- 1 element styles (54): div.nw.seg[0] size: 24x18
- 1 element styles (54): div.seg[0] backgroundColor: color(srgb 0.247059 0.698039 0.498039 / 0.3)
- 1 element styles (54): div.seg[0] borderTopColor: color(srgb 0.247059 0.698039 0.498039 / 0.7)
- 1 element styles (54): div.seg[0] size: 144x18
- 1 element styles (54): span.g[0] paddingRight: 3px
- 1 element styles (54): span.g[0] paddingLeft: 3px
- 1 element styles (54): span.g[0] fontSize: 11px
- 1 element styles (54): span.g[0] fontWeight: 700
- 1 element styles (54): span.g[0] lineHeight: 12px
- 1 element styles (54): span.g[0] color: rgb(3, 19, 14)

## Missing steps
- 2 button IIS web sites
- 2 button IIS process activation (app pools)
- 2 button SQL Server Agent for instance TENANT04
- 2 button SQL Server (default instance)
- 2 button SQL Server Agent (default instance)
- 2 button SQL Server instance TENANT01
- 1 button What stop code 1067 means
- 1 summary More
- 1 button Got it
- 1 button About Windows services
- 1 button What stop code 0 means
- 1 button SQL Server Agent for instance TENANT01
- 1 button SQL Server instance TENANT04
- 1 button Zoom to 11:38 to 11:42
- 1 button 2 changes, IIS web sites, from 13:40:45
- 1 button Memurai (Redis for Windows)
- 1 button SQL Server Agent for instance TENANT03: running → stopped at 11:12:30
- 1 button 2 changes, SQL Server Agent for instance TENANT03, from 11:40:00
- 1 button SQL Server Agent for instance TENANT02
- 1 button SQL Server Agent for instance TENANT05

## By screen
- 57 FAIL windows-services
- 26 MISSING windows-services

## By fixture value
- 57 FAIL range=6h
- 26 MISSING range=6h
- 25 FAIL state=keyboard
- 19 MISSING state=many
- 19 FAIL state=command-line
- 10 FAIL state=changes
- 4 MISSING state=paused
- 3 MISSING state=stopped-back
- 1 FAIL state=not-installed
- 1 FAIL state=stopped-back
- 1 FAIL state=gaps
