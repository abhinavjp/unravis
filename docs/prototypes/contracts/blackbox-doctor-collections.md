# Contract: blackbox-doctor-collections

Prototype file: `docs/prototypes/blackbox-doctor-collections/index.html` (reviews in `docs/prototypes/reviews/blackbox-doctor-collections-*.md`)  
Approved by the owner: 23 Dec 2026 (decision card cmsg_01VVUHoHEyyvssnDwyqE3iAcWvRWrvvrD52iCBaxYxtFc5: "Approve and build")

Container: not its own window. A section of the `doctor` view of the Blackbox status pop-up (see `blackbox-doctor-journey.md`), under today's verdict, steps and folds.

| Component | Widget type | Notes |
|---|---|---|
| Heading and counts | `h4` + one line | "N on, N off, N broken". Replaces the prototype's second headline. |
| Problem cards | One card per thing to do | Tone bar, mark, name, one sentence, Redis or MongoDB settings button, folded steps with Copy. A stopped recorder is one card. |
| By area | Tiles (button, `aria-expanded`) | Mark, area, on/total, "off" count. |
| Area panel | List rows | One row per collection, "See fix" for a fault, folded "Turn it on" for an off one. |

Data: `collections[]` of GET `/api/blackbox/this-pc/doctor` (full run only). A partial re-check has none, so after a change the screen asks for the full report again and hides the list if that fails.

Built files: `web/src/components/BlackboxDoctorCollections.svelte`, `web/src/lib/blackboxDoctorCollections.ts`.

Deviations:
1. The list sits under the existing verdict and steps, and the prototype's headline is one counts line (owner, decision card cmsg_01VVUHoHEyyvssnDwyqE3iAcHFMLbuXTv9uenP91fiNBZM: "Add it underneath").
2. The stopped-recorder card has no "Start the recorder" button: "Ask Windows, then run it" for that step is already above it on the same screen.
3. Fix lines are the recorder's own, so a card can have more steps than the prototype's example (Redis has two).
4. The copy of the permission fix names the SYSTEM account, which is the account the recorder runs as.
