# Drift: recorder-connect tour (the Connect step in the real Blackbox tour)

Prototype: web/prototype/recorder-connect.html (approved 2026-12-01), `connectStep`, `connectIsSeen`, `markConnectSeen`, the status "Start the tutorial" button.
Built in: `web/src/lib/blackboxTour.ts`, `web/src/lib/copy/blackboxTourCopy.ts`, `web/src/components/BlackboxPanel.svelte`, `web/src/components/BlackboxStatusCards.svelte`.

## Deviations

1. **Button names in the text.** The prototype says "Press Connect Redis." and "Press Make it read-only." The real card buttons are labelled "Connect" and "Fix sign-in" (`blackboxRedisCopy.ts`, `blackboxMongoCopy.ts`). The text names the real label: "Press Connect." for none, "Press Fix sign-in." for a MongoDB account that can write. The title still says "Connect Redis" / "Connect MongoDB".
2. **States the prototype has no sentence for** (real kinds `denied` and `not-trusted`), written in the same form with the real button label:
   - denied: "<name> let the recorder sign in, but would not let it read. Press Fix sign-in."
   - not-trusted: "Another program answers where <name> should be, so the recorder did not sign in. Press Check again."
3. **Target.** The prototype points at the row `#rx-<part>` in its status pop-up. The real status pop-up has cards, so the target is the card's action button (`data-tour="connect-access"`), on the first card that needs action only. A card that is already recording has a "Manage" button but is never the target.
4. **Memory key.** Prototype: `proto.tour.connect.<name>`. Real: `unravis.bbConnect.<item id>`, the shape `{ tourSeen: { recordingStart } }`, separate from `unravis.bbCharts.<item id>`. The reset path `clearTourSeen` clears both keys.
5. **Start of a first visit.** The real first-time start runs when the status pop-up is opened from the Blackbox list (after the list is read again), not when a state is switched. A status screen reached some other way (after Add, after Apply) does not start it by itself; the status pop-up's "Start the tutorial" button always works. A server with no first reading time (no recording yet) never starts it by itself, like the charts tour.
6. **Skip.** The "Skip tour" button saves "seen" (as the charts tour already does in the real app); only Esc leaves it for the next visit.
7. **Full tour.** The full tour carries the Connect step for the server it walks (the first running one with a recording). Finishing it marks the Connect step seen for that server.
