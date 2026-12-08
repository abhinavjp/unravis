# Keeper handover (Mongo login dialog): design gate

Prototype: `prototype/keeper-handover/mongo-login-handover-PROTOTYPE.html`. Pipeline step 3, items b (Impeccable read-through of critique.md and audit.md) and c (AI Slop Detector). Dialog only; the state bar and "pretend to be Windows" box are ignored.

## Run 1

Checked: 1440x900 and 390x844, light and dark, Ready / Waiting / Done (8 screenshots), plus computed contrast of every dialog text node in all six theme/state combinations (no text below 4.5:1), overflow (none), control sizes.

| Priority | Evidence | Harm | Fix |
|---|---|---|---|
| P1 | "How is it handled?" sits inside `fieldset#fs`, which is `disabled` in Waiting and Done. Computed link colour is unchanged (teal, underlined), and only inputs get `opacity:.7`, so the link looks live but is dead. Seen in 1440 light Waiting. | The only explanation of where the password goes is unreachable while the password is in flight and Windows is asking, the moment a worried user most wants it. A live-looking dead control is an established UI failure. | Move `#assureWrap` out of the fieldset (like the `?` button, which stays live), or hide the link while waiting. |
| P1 | `secs:20`: "Waiting 20 s" counts down, then the Timed out state. The copy says the Windows window may be on the server's screen over remote desktop. | A visible 20 s clock on a dialog meant to be calm and low-pressure. Finding a UAC window on a remote desktop can take longer, so the attempt is lost and the user must retry. Time limit with no way to extend. | Raise to about 2 minutes, or drop the seconds ("Take your time, Cancel when you like"). If 20 s is only a demo constant, say so in the prototype header. |

No P0.

### Decorative or restating (all below P1, listed as requested)
- Waiting: the shield line above ("Windows will ask you to approve this once") and the blue status ("Windows is asking for your approval") say the same thing, with the same shield icon twice. Hide the assurance line while waiting.
- Header "LocalPC" + "This PC" restate each other.
- Done: the "Recording" chip, the check icon and "Recording started on this PC" all say one thing. The last line "keeps its own sealed copy" repeats How-line 3.
- Back and the X do the same thing in Ready (both close).
- Waiting shows an amber warning triangle ("Needs you") next to a calm blue status. A normal wait reads as a fault.
- "Not read" chip is unexplained for a first-time investigator. "Test only" does not say what it tests.
- Done leaves the full form on screen, dimmed, instead of making the success message the main thing.
- 390 px: "Login database" is clipped under the footer on load. The Show password box (18 px), `?` (26 px) and X (36 px) are under 44 px.

### Impeccable read-through
Hierarchy is clear: one filled primary, outlined secondaries, one column. Focus ring, Esc, focus trap and reduced-motion are handled. Dark theme holds. Unknowns: real screen-reader output, and the real Windows prompt.

**Verdict: pass with 2 P1 fixes (dead How link while waiting, 20 s clock); no P0.**
