# Gate summary

```
{"states":11136,"pass":11103,"fail":33,"missing":0}
```

## 23 x FAIL: picture + visible text lines
Screens: redis-form-use-a-saved-connection-server-port-off-this-serve-ef0447 19, redis-form-use-a-saved-connection-server-port-off-this-serve-05ad23 4
- 23 - visible text lines: ACL SETUSER unravis-bb reset on >PASTE_A_PASSWORD -@all +ping +info +slowlog|get +latency|latest +client|list
- 23 + visible text lines: ACL SETUSER unravis-bb reset on >PASTE_A_PASSWORD -@all +ping +info +slowlog|get +latency|latest +client|list +cluster|info
- 23 ~ picture: null -> null
- sample c2d74736a16ffb3f15a4ea1d dark 1440 {"who":"pc","data":"real","prob":"none","outcome":"pass","drives":"real","screen":"status"} path ["button Open status: web","button Redis Not set up Not found on this PC. Set it up only if you use it.","button Set up Redis recording","textbox Server","textbox Port","textbox User name (optional)","textbox Password (optional)","button Copy a Redis security note"] shots/c2d74736a16ffb3f15a4ea1d-dark-1440-pair.png
- sample bc3c2086eae3a819359b1996 dark 1440 {"who":"pc","data":"real","prob":"sqlperm","outcome":"pass","drives":"real","screen":"status"} path ["button Open status: web","button Redis Not set up Not found on this PC. Set it up only if you use it.","button Set up Redis recording","textbox Server","textbox Port","textbox User name (optional)","textbox Password (optional)","button Copy a Redis security note"] shots/bc3c2086eae3a819359b1996-dark-1440-pair.png
- sample 143e11344bc3de46f933dc36 dark 1440 {"who":"pc","data":"real","prob":"sqlperm","outcome":"same","drives":"real","screen":"status"} path ["button Open status: web","button Redis Not set up Not found on this PC. Set it up only if you use it.","button Set up Redis recording","textbox Server","textbox Port","textbox User name (optional)","textbox Password (optional)","button Copy a Redis security note"] shots/143e11344bc3de46f933dc36-dark-1440-pair.png
- sample 02901662715bf4739dc1beab dark 1440 {"who":"pc","data":"real","prob":"sqlperm","outcome":"other","drives":"real","screen":"status"} path ["button Open status: web","button Redis Not set up Not found on this PC. Set it up only if you use it.","button Set up Redis recording","textbox Server","textbox Port","textbox User name (optional)","textbox Password (optional)","button Copy a Redis security note"] shots/02901662715bf4739dc1beab-dark-1440-pair.png

## 8 x FAIL: visible text lines
Screens: redis-form-use-a-saved-connection-server-port-off-this-serve-ef0447 6, redis-form-use-a-saved-connection-server-port-off-this-serve-05ad23 2
- 8 - visible text lines: ACL SETUSER unravis-bb reset on >PASTE_A_PASSWORD -@all +ping +info +slowlog|get +latency|latest +client|list
- 8 + visible text lines: ACL SETUSER unravis-bb reset on >PASTE_A_PASSWORD -@all +ping +info +slowlog|get +latency|latest +client|list +cluster|info
- sample c2d74736a16ffb3f15a4ea1d dark 390 {"who":"pc","data":"real","prob":"none","outcome":"pass","drives":"real","screen":"status"} path ["button Open status: web","button Redis Not set up Not found on this PC. Set it up only if you use it.","button Set up Redis recording","textbox Server","textbox Port","textbox User name (optional)","textbox Password (optional)","button Copy a Redis security note"] shots/c2d74736a16ffb3f15a4ea1d-dark-390-pair.png
- sample 511ed8188ed0f23ea2c83b53 dark 390 {"who":"pc","data":"real","prob":"redis","outcome":"pass","drives":"real","screen":"status"} path ["button Open status: web","button Redis Refused Redis refused the saved password.","button Change the whole connection","textbox Server","textbox Port","textbox User name (optional)","textbox Password","button Copy a Redis security note"] shots/511ed8188ed0f23ea2c83b53-dark-390-pair.png
- sample b2c26eb25a6f19f4b99f585f dark 390 {"who":"pc","data":"fine","prob":"none","outcome":"pass","drives":"real","screen":"status"} path ["button Open status: web","button Redis Recording Reads the basic health numbers.","button Change connection","option Orders cache (example) (not this PC) (password saved)","button Copy a Redis security note"] shots/b2c26eb25a6f19f4b99f585f-dark-390-pair.png
- sample 60114d40fda103231d8a640e dark 390 {"who":"pc","data":"many","prob":"none","outcome":"pass","drives":"real","screen":"status"} path ["button Open status: web","button Redis Refused Redis refused the saved password.","button Change the whole connection","option Orders cache (example) (not this PC) (password saved)","button Copy a Redis security note"] shots/60114d40fda103231d8a640e-dark-390-pair.png

## 1 x FAIL: picture
Screens: redis-form-use-a-saved-connection-server-port-off-this-serve-ef0447 1
- 1 ~ picture: null -> null
- sample c6094b4ab422ec96b256c1ea dark 1440 {"who":"pc","data":"many","prob":"none","outcome":"same","drives":"real","screen":"status"} path ["button Open status: web","button Redis Refused Redis refused the saved password.","button Change the whole connection","option Orders cache (example) (not this PC) (password saved)","button Choose encryption"] shots/c6094b4ab422ec96b256c1ea-dark-1440-pair.png

## 1 x FAIL: controls in order + details and summaries + picture + visible text lines
Screens: redis 1
- 1 - controls in order: summary What to record Now: Standard
- 1 + controls in order: summary What to record
- 1 - details and summaries: summary What to record Now: Standard
- 1 + details and summaries: summary What to record
- 1 - visible text lines: Now: Standard
- 1 ~ picture: null -> null
- sample 0bab9f64b53bde6eb6622fdb dark 1440 {"who":"pc","data":"real","prob":"none","outcome":"pass","drives":"slow","screen":"status"} path ["button Open status: web","button Redis Not set up Not found on this PC. Set it up only if you use it.","button Set up Redis recording","button Start recording","button Back to status"] shots/0bab9f64b53bde6eb6622fdb-dark-1440-pair.png

## Only in the prototype
- 31 visible text lines: ACL SETUSER unravis-bb reset on >PASTE_A_PASSWORD -@all +ping +info +slowlog|get +latency|latest +client|list
- 1 controls in order: summary What to record Now: Standard
- 1 details and summaries: summary What to record Now: Standard
- 1 visible text lines: Now: Standard

## Only in the built screen
- 31 visible text lines: ACL SETUSER unravis-bb reset on >PASTE_A_PASSWORD -@all +ping +info +slowlog|get +latency|latest +client|list +cluster|info
- 1 controls in order: summary What to record
- 1 details and summaries: summary What to record

## Missing steps

## By screen
- 26 FAIL redis-form-use-a-saved-connection-server-port-off-this-serve-ef0447
- 6 FAIL redis-form-use-a-saved-connection-server-port-off-this-serve-05ad23
- 1 FAIL redis

## By fixture value
- 33 FAIL who=pc
- 33 FAIL screen=status
- 28 FAIL drives=real
- 23 FAIL outcome=pass
- 22 FAIL data=real
- 20 FAIL prob=none
- 7 FAIL data=many
- 6 FAIL outcome=same
- 6 FAIL prob=redis
- 4 FAIL outcome=other
- 4 FAIL data=fine
- 3 FAIL prob=sqlperm
- 3 FAIL prob=mongo
- 2 FAIL drives=slow
- 1 FAIL prob=service
- 1 FAIL drives=three
- 1 FAIL drives=full
- 1 FAIL drives=share
