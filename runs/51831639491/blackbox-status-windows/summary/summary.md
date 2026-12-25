# Gate summary

```
{"states":11133,"pass":11104,"fail":29,"missing":0}
```

## 16 x FAIL: picture + visible text lines
Screens: recorder 4, disk-space 4, files 4, gaps 2, time-zone 2
- 16 + visible text lines: To find out what is wrong, open PowerShell as administrator on web and run:
- 16 + visible text lines: unravis-blackbox doctor
- 16 + visible text lines: It only reads and changes nothing. Please send me what it prints.
- 16 ~ picture: null -> null
- 8 + visible text lines: Not read
- 4 - visible text lines: a network service
- 4 - visible text lines: D:
- 4 - visible text lines: #% free
- 4 + visible text lines: Not named by the recorder
- 4 - visible text lines: D:\UnravisBlackbox
- 4 + visible text lines: \\web-b\UnravisBlackbox
- sample a8bcf9fd4fe11d7d0458bce6 dark 1440 {"who":"other","data":"real","prob":"none","outcome":"pass","drives":"real","screen":"status"} path ["button Open status: web","button Recorder Recording Every 15 s. Last read 3 Dec, 16:14.","button Copy a note for the server admin"] shots/a8bcf9fd4fe11d7d0458bce6-dark-1440-pair.png
- sample 6ef864a71fb4cf1ead0303cd dark 1440 {"who":"other","data":"real","prob":"none","outcome":"pass","drives":"real","screen":"status"} path ["button Open status: web","button Disk space All fine 63% free.","button Copy a note for the server admin"] shots/6ef864a71fb4cf1ead0303cd-dark-1440-pair.png
- sample f322b4f5b4c294951ac0102f dark 1440 {"who":"other","data":"real","prob":"none","outcome":"pass","drives":"real","screen":"status"} path ["button Open status: web","button Gaps Old gaps 682 gaps, longest 21.6 h.","button Copy a note for the server admin"] shots/f322b4f5b4c294951ac0102f-dark-1440-pair.png
- sample f1803f811c9a956ca141ea73 dark 1440 {"who":"other","data":"real","prob":"none","outcome":"pass","drives":"real","screen":"status"} path ["button Open status: web","button Files All fine 149 files, kept 7 days.","button Copy a note for the server admin"] shots/f1803f811c9a956ca141ea73-dark-1440-pair.png

## 13 x FAIL: visible text lines
Screens: sql-server-guide-ask-a-sql-server-admin 9, gaps 2, time-zone 2
- 13 + visible text lines: To find out what is wrong, open PowerShell as administrator on web and run:
- 13 + visible text lines: unravis-blackbox doctor
- 13 + visible text lines: It only reads and changes nothing. Please send me what it prints.
- sample f282c5c02bd3a7a6bd6afa5f dark 1440 {"who":"pc","data":"real","prob":"sqlperm","outcome":"pass","drives":"real","screen":"status"} path ["button Open status: web","button SQL Server No access The login NT SERVICE\\UnravisBlackboxSql can sign in but cannot read the health numbers. Give it access, or chang","button Give the login access","button Copy script","button Next","button Copy a note for the server admin"] shots/f282c5c02bd3a7a6bd6afa5f-dark-1440-pair.png
- sample 73df9f777481a687aa81cb4a dark 1440 {"who":"pc","data":"real","prob":"sqlperm","outcome":"same","drives":"real","screen":"status"} path ["button Open status: web","button SQL Server No access The login NT SERVICE\\UnravisBlackboxSql can sign in but cannot read the health numbers. Give it access, or chang","button Give the login access","button Copy script","button Next","button Copy a note for the server admin"] shots/73df9f777481a687aa81cb4a-dark-1440-pair.png
- sample d542671e5b13b3aa9eb77e1f dark 1440 {"who":"pc","data":"real","prob":"sqlperm","outcome":"other","drives":"real","screen":"status"} path ["button Open status: web","button SQL Server No access The login NT SERVICE\\UnravisBlackboxSql can sign in but cannot read the health numbers. Give it access, or chang","button Give the login access","button Copy script","button Next","button Copy a note for the server admin"] shots/d542671e5b13b3aa9eb77e1f-dark-1440-pair.png
- sample c27cbc6900010599b4ba942c dark 1440 {"who":"pc","data":"many","prob":"none","outcome":"pass","drives":"real","screen":"status"} path ["button Open status: web","button SQL Server No access The login NT SERVICE\\UnravisBlackboxSql can sign in but cannot read the health numbers. Give it access, or chang","button Give the login access","button Copy script","button Next","button Copy a note for the server admin"] shots/c27cbc6900010599b4ba942c-dark-1440-pair.png

## Only in the prototype
- 4 visible text lines: a network service
- 4 visible text lines: D:
- 4 visible text lines: #% free
- 4 visible text lines: D:\UnravisBlackbox

## Only in the built screen
- 29 visible text lines: To find out what is wrong, open PowerShell as administrator on web and run:
- 29 visible text lines: unravis-blackbox doctor
- 29 visible text lines: It only reads and changes nothing. Please send me what it prints.
- 8 visible text lines: Not read
- 4 visible text lines: Not named by the recorder
- 4 visible text lines: \\web-b\UnravisBlackbox

## Missing steps

## By screen
- 9 FAIL sql-server-guide-ask-a-sql-server-admin
- 4 FAIL recorder
- 4 FAIL disk-space
- 4 FAIL gaps
- 4 FAIL files
- 4 FAIL time-zone

## By fixture value
- 29 FAIL drives=real
- 29 FAIL screen=status
- 26 FAIL data=real
- 25 FAIL outcome=pass
- 23 FAIL prob=none
- 20 FAIL who=other
- 9 FAIL who=pc
- 6 FAIL prob=sqlperm
- 3 FAIL data=many
- 2 FAIL outcome=same
- 2 FAIL outcome=other
