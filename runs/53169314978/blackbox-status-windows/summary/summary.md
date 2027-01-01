# Gate summary

```
{"states":15448,"pass":15445,"fail":3,"missing":0}
```

## 3 x FAIL: controls in order + picture + visible text lines
Screens: overview 3
- 3 - visible text lines: The previous settings are back.
- 3 + visible text lines: Putting the settings back…
- 3 ~ picture: null -> null
- 2 = controls in order: same items, other order or attributes
- 1 + controls in order: button Check this PC
- 1 + visible text lines: Check this PC
- sample 493d2e8dc01f0f5aa777f844 light 1440 {"who":"pc","data":"real","prob":"none","outcome":"pass","drives":"three","screen":"status"} path ["button Open status: web","tab Settings changes","button Show the changes","button Undo this change","button Put them back"] shots/493d2e8dc01f0f5aa777f844-light-1440-pair.png
- sample 4a5463dd6792e216df7cd036 light 390 {"who":"pc","data":"real","prob":"redis","outcome":"pass","drives":"real","screen":"status"} path ["button Open status: web","tab Settings changes","button Show the changes","button Undo this change","button Put them back"] shots/4a5463dd6792e216df7cd036-light-390-pair.png
- sample 0d819a6c44b437b338421956 light 390 {"who":"pc","data":"real","prob":"redis","outcome":"other","drives":"real","screen":"status"} path ["button Open status: web","tab Settings changes","button Show the changes","button Undo this change","button Put them back"] shots/0d819a6c44b437b338421956-light-390-pair.png

## Only in the prototype
- 3 visible text lines: The previous settings are back.

## Only in the built screen
- 3 visible text lines: Putting the settings back…
- 1 controls in order: button Check this PC
- 1 visible text lines: Check this PC

## Missing steps

## By screen
- 3 FAIL overview

## By fixture value
- 3 FAIL who=pc
- 3 FAIL data=real
- 3 FAIL screen=status
- 2 FAIL outcome=pass
- 2 FAIL prob=redis
- 2 FAIL drives=real
- 1 FAIL prob=none
- 1 FAIL drives=three
- 1 FAIL outcome=other
