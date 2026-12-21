# Round 2 adversarial review (simulation, Playwright, 1920x1080 to 1024x640, dark and light)

Verified OK: Back/Next/Place/Close always visible at 1920x1080, 1536x864, 1366x768, 1280x720 and at 125-150% scaling equivalents; one scroller only (.shell-body); no console errors; values and open sections survive resize; double-click Check is safe; Back/forward keeps data.

## Findings (most severe first)

1. HIGH - Review hides typed MongoDB. Open MongoDB, type address `dbhost:27017` and user, Next (warning), Next ... Review shows "No connection added." because it reads S.mOk (tested OK) not the typed value. Same for a failed test. Expected: show the address with "Not checked" / "Last check failed".
2. HIGH - Stale "Works". Check connection succeeds (localhost), then switch to SQL login and change user/password (or Where, or certificate mode). Chip stays "Connected", summary "Works", Review says "Checked: works." Only editing Server resets it. Expected: any connection field change clears the result.
3. HIGH - Keyboard focus lost. Focus Next (or Back, Skip to review, rail step) and press Enter: document.activeElement becomes BODY (foot() re-renders buttons, show() never moves focus). Same after Place. Tab then restarts at the top bar.
4. MED - Leave dialog is not modal: Tab leaves it (keep, leave, then BODY and background buttons). After Place, X/Escape still says "Leave without placing it? Nothing has been saved yet" (false, it is placed).
5. MED - Unescaped HTML in read-out (innerHTML): MongoDB paste `mongodb://h:27017/?<img src=x onerror=window.PWN=1>=1` executes script (PWN=1). Escape in the real implementation.
6. MED - `mongodb://u%zz@h:1` throws "URI malformed" (decodeURIComponent), address is half-filled (`h:1`), paste stays open, old "Used:" read-out stays. Also after any failed read the previous "Used:" note stays beside the error.
7. MED - 2000-character host in paste: read-out is 14,797px wide, .shell-body scrollWidth 14,848 (horizontal scroll). Add word-break/overflow-wrap to .box/.ig/.no and the review dd.
8. MED - skipWarned is one-time: warn once, then add a different untested server; Next passes with no warning.
9. MED - Sections: when Where=another computer, Paste mode or a failed test, sync() reopens SQL on every input, so a user cannot keep it collapsed (type in Mongo address: SQL reopens). Both open = 1,677px of scroll; at 1280x720 the content area is about 330px, and Check connection starts below the fold (y=796 at 1366x768).
10. LOW - Parsing keeps old state: TrustServerCertificate tick and user from a previous read survive a new string without them. Port accepts `abc`. `Encrypt=optional` is reported as "You asked for no encryption".
11. LOW - Review omits SQL port. Done button in Placed state does nothing (simulation).
12. LOW - 1024x640 (extreme): 76px page horizontal overflow from the yellow bar/shell bar (prototype chrome, not the dialog); at 175-200% scaling equivalents the content area is 148-225px high.

Simulated vs verified: all behaviour is simulated (no server). Layout, focus and data-retention results above are measured in the real DOM.

VERDICT: FAIL
