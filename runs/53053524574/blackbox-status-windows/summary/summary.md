# Gate summary

```
{"states":15449,"pass":15446,"fail":3,"missing":0}
```

## 2 x FAIL: controls in order + picture + visible text lines
Screens: overview 2
- 2 = controls in order: same items, other order or attributes
- 2 - visible text lines: The previous settings are back.
- 2 + visible text lines: Putting the settings back…
- 2 ~ picture: null -> null
- sample a7a6faefed1ff86c1cfe1922 light 1440 {"who":"pc","data":"real","prob":"sqlperm","outcome":"other","drives":"real","screen":"status"} path ["button Open status: web","tab Settings changes","button Show the changes","button Undo this change","button Put them back"] shots/a7a6faefed1ff86c1cfe1922-light-1440-pair.png
- sample cbf671a2a8011a3504d2ae20 light 390 {"who":"pc","data":"many","prob":"none","outcome":"other","drives":"real","screen":"status"} path ["button Open status: web","tab Settings changes","button Show the changes","button Undo this change","button Put them back"] shots/cbf671a2a8011a3504d2ae20-light-390-pair.png

## 1 x FAIL: controls in order + element styles (3) + picture + visible text lines
Screens: overview 1
- 1 + controls in order: button Check this PC
- 1 - visible text lines: The previous settings are back.
- 1 + visible text lines: Putting the settings back…
- 1 + visible text lines: Check this PC
- 1 - element styles (3): div.pop-body[0] size: 390x698
- 1 - element styles (3): div.pop-foot[0] size: 390x77
- 1 - element styles (3): div.foot-row[0] size: 358x52
- 1 + element styles (3): div.pop-body[0] size: 390x654
- 1 + element styles (3): div.pop-foot[0] size: 390x121
- 1 + element styles (3): div.foot-row[0] size: 358x96
- 1 ~ picture: null -> null
- sample cc3b9094c19c8e114fd742dd light 390 {"who":"pc","data":"real","prob":"none","outcome":"pass","drives":"slow","screen":"status"} path ["button Open status: web","tab Settings changes","button Show the changes","button Undo this change","button Put them back"] shots/cc3b9094c19c8e114fd742dd-light-390-pair.png

## Only in the prototype
- 3 visible text lines: The previous settings are back.
- 1 element styles (3): div.pop-body[0] size: 390x698
- 1 element styles (3): div.pop-foot[0] size: 390x77
- 1 element styles (3): div.foot-row[0] size: 358x52

## Only in the built screen
- 3 visible text lines: Putting the settings back…
- 1 controls in order: button Check this PC
- 1 visible text lines: Check this PC
- 1 element styles (3): div.pop-body[0] size: 390x654
- 1 element styles (3): div.pop-foot[0] size: 390x121
- 1 element styles (3): div.foot-row[0] size: 358x96

## Missing steps

## By screen
- 3 FAIL overview

## By fixture value
- 3 FAIL who=pc
- 3 FAIL screen=status
- 2 FAIL data=real
- 2 FAIL outcome=other
- 2 FAIL drives=real
- 2 FAIL prob=none
- 1 FAIL prob=sqlperm
- 1 FAIL data=many
- 1 FAIL outcome=pass
- 1 FAIL drives=slow
