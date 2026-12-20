# Gate summary

```
{"states":10939,"pass":10936,"fail":3,"missing":0}
```

## 3 x FAIL: picture
Screens: redis-form-use-a-saved-connection-server-port-off-this-serve-ef0447 2, redis-form-use-a-saved-connection-server-port-off-this-serve-05ad23 1
- 3 ~ picture: null -> null
- sample 8e56b6e53f3bc011fcdfe5db dark 1440 {"who":"pc","data":"real","prob":"redis","outcome":"same","drives":"real","screen":"status"} path ["button Open status: web","button Redis Refused Redis refused the saved password.","button Change the whole connection","textbox Server","textbox Port","textbox User name (optional)","textbox Password","button Choose encryption"] shots/8e56b6e53f3bc011fcdfe5db-dark-1440-pair.png
- sample 8c0964801f867154fd027eca dark 1440 {"who":"pc","data":"real","prob":"mongo","outcome":"pass","drives":"real","screen":"status"} path ["button Open status: web","button Redis Not set up Not found on this PC. Set it up only if you use it.","button Set up Redis recording","textbox Server","textbox Port","textbox User name (optional)","textbox Password (optional)","button Choose encryption"] shots/8c0964801f867154fd027eca-dark-1440-pair.png
- sample 4bf174298eef054ac946065e dark 1440 {"who":"pc","data":"real","prob":"mongo","outcome":"same","drives":"real","screen":"status"} path ["button Open status: web","button Redis Not set up Not found on this PC. Set it up only if you use it.","button Set up Redis recording","textbox Server","textbox Port","textbox User name (optional)","textbox Password (optional)","button Choose encryption"] shots/4bf174298eef054ac946065e-dark-1440-pair.png

## Only in the prototype

## Only in the built screen

## Missing steps

## By screen
- 2 FAIL redis-form-use-a-saved-connection-server-port-off-this-serve-ef0447
- 1 FAIL redis-form-use-a-saved-connection-server-port-off-this-serve-05ad23

## By fixture value
- 3 FAIL who=pc
- 3 FAIL data=real
- 3 FAIL drives=real
- 3 FAIL screen=status
- 2 FAIL outcome=same
- 2 FAIL prob=mongo
- 1 FAIL prob=redis
- 1 FAIL outcome=pass
