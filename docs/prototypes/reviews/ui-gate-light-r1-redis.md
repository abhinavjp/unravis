# UI gate, light theme, round 1: redis (read-only Sonnet reviewer, answer saved unchanged)

Cost: $0.22

### Verdict
The Redis popup holds up well on the light theme. Text, borders, the red/green/amber status boxes and the buttons are all readable, and I found no dark-theme leftovers. The issues are small: some pale controls and notes, one wording problem, and a layout problem with very long names.

### Findings
| # | Severity | Where | What you see | Smallest fix |
|---|---|---|---|---|
| 1 | minor | UIT-CONN-04, 05b, 06a, 06b, 09, 10, 12a, 12b (1440 and 390 tiles) | The disabled "Next" button is pale sage green with white text ("Next"), and its contrast is low. It is clearly different from the enabled dark-green "Next" (UIT-CONN-07b, 08a). "Saving…" (09) is grey on white with a faint border, and "Start the tutorial" there is washed-out grey. | Darken the disabled text colour. Keep the lighter fill so it still reads as disabled. |
| 2 | minor | UIT-CONN-02a, 03, 04, 05b, 06a, 06b, 08a, 09, 10, 12a, 12b (1440 and 390 tiles) | The input boxes ("unravis-bb", the empty Password box) are filled light grey with a thin grey border on a white dialog. The password box in 02a, 04 and 10 looks like an empty grey bar. The border is barely visible, so the field edge is faint. | Use a darker input border, or a white input fill with a visible border. |
| 3 | minor | UIT-CONN-02b (1440 and 390), 02c, 05a | "Back" is plain text with no border, next to the bordered "Close". It does not look like a button. | Give "Back" the same outlined button style as "Close". |
| 4 | minor | UIT-CONN-02a, 03, 04, 06a, 09, 10 | The grey helper lines ("To use another port, change it in the Blackbox settings.", "A suggested name for the recorder's read-only user…", "Next unlocks after a successful check…") are small and pale grey on white. They are readable, but only just. | Use a darker grey for the small text. |
| 5 | minor | UIT-CONN-02a, 03, 10 | The grey message "The recorder has no read-only user on this server yet…" is bold black text with no box, colour or border. In 05b the same kind of text sits inside a red box, so here it does not read as a status message. | Give it a neutral or info box, like the green and red ones. |
| 6 | minor | UIT-CONN-09 (1440 and 390) | The busy message "One moment. The recorder is still answering." sits in a flat grey strip with a thin amber left edge. It runs wider than the dialog's text column. The line above it ("Next unlocks after…") is cut off behind it. | Give the strip the same side margins as the other message boxes. Make sure the line above is not overlapped. |
| 7 | minor | UIT-CONN-12a, 12b (1440) | A very long host name in the dialog title wraps without breaking, which is acceptable. In the page behind, the same name runs off the right edge ("…ghijabcdefghijab"). In 12b the "User name (optional)" label is clipped by the scroll edge at the top of the scrolled area. This is the scrolled state, not a defect in the shot. | Add `overflow-wrap: anywhere` to the host name in the side panel behind the dialog. |
| 8 | minor | UIT-CONN-12b (1440 and 390) | The long error text is bold crimson on pink, so the whole block is heavy. It repeats "Nothing about this was saved or sent anywhere else." many times and repeats the host name. This is a stress case, but at 390 it fills the whole screen. | Not needed for light theme. If you want, show the message in regular weight. |
| 9 | minor | UIT-CONN-02a, 02b, 02c, 03, 04, 05b, 06a, 06b, 07b, 08a, 09, 10, 12a, 12b | The step bar shows grey circles ("2", "3", "4") with pale labels, and ticks in pale green circles for finished steps. Both are low contrast. A tick on pale green is easy to miss. | Darken the tick and the circle outline. |
| 10 | minor | UIT-CONN-01, 02c, 07a, 07c, 08b | The dialog opens over the web-a panel with a grey scrim. Both are readable, and the white dialog stands out clearly. The "Needs access" amber tag in 07c is brown on cream and is readable. Nothing needs fixing. | None. |
| 11 | minor | UIT-CONN-02b, 02c, 02a wording | Jargon that a first-time investigator may not follow: "Undo later", "Recorder access: Already set", "ACL SETUSER… +ping +info", "sealed", "stand-in". The script is shown as raw Redis commands, and "stand-in" is unclear. | Reword "stand-in" as "placeholder". Reword "Undo later" as "How to undo this later". |
| 12 | minor | UIT-CONN-02b, 02c (1440) | "Recorder access Already set" at step 3 is dim grey text under the label. It shows a tick, so it is understandable. | None needed. |

### Not judged
- The 390 tiles are only the dialog on a page background. Their second tiles (p2) show only the page content below the dialog, with no Redis popup in them. I opened the p2 tiles of UIT-CONN-02b, 04 and 12b and read nothing more on the popup from them.
- I did not open the following tiles. I judged those screens from the 1440 shots and the p1 tiles I did read:
  - UIT-CONN-01-redis-390-light-p2
  - UIT-CONN-02a-redis-step1-390-light-p2
  - UIT-CONN-02c-redis-step4-390-light-p1 and p2
  - UIT-CONN-03-redis-empty-390-light-p1 and p2
  - UIT-CONN-04-redis-wrong-password-390-light-p1
  - UIT-CONN-05a-redis-denied-390-light-p1 and p2
  - UIT-CONN-05b-redis-cannot-read-390-light-p1 and p2
  - UIT-CONN-06a-redis-unreachable-390-light-p1 and p2
  - UIT-CONN-06b-redis-down-390-light-p1 and p2
  - UIT-CONN-07a-redis-remove-ask-390-light-p1 and p2
  - UIT-CONN-07b-redis-replace-390-light-p1 and p2
  - UIT-CONN-07c-redis-removed-390-light-p2
  - UIT-CONN-08a-redis-connected-390-light-p1 and p2
  - UIT-CONN-08b-redis-card-recording-390-light-p1 and p2
  - UIT-CONN-09-redis-busy-390-light-p2
  - UIT-CONN-10-redis-masked-390-light-p1 and p2
  - UIT-CONN-12a-redis-long-name-390-light-p1 and p2
- The full-page 390 images (for example UIT-CONN-01-redis-390-light.png) were not opened.
- The 1440 shots UIT-CONN-02c (the step-4 screen) were read. Whether the "Open charts" button is enabled was not judged.
- Colour contrast ratios were judged by eye only, not measured.
