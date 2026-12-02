# Drift: recorder-connect (Mongo connect popup)

Prototype: web/prototype/recorder-connect.html (approved 2026-12-01 06:53Z). Built: BlackboxMongoConnect.svelte in the shared WizardDialog. Contract: docs/prototypes/contracts/recorder-connect.md. Redis record: docs/prototypes/drift/recorder-connect.md. Scope of this PR: the Mongo popup on this PC.

## How it was checked
- A bespoke capture (a real demo build, mocked status, credential and check answers, real clicks) took 11 built states at 1440x900 and 390x844, the prototype's matching states, and the status card for three states. One fresh `claude -p` Sonnet reviewer compared the sets and checked for design slop; its P1 findings were fixed and the shots are in the capture folder of this session, not committed.
- `node tools/prototypes/fidelity.mjs` was run and is not a result for this screen (same limit as the Redis record: one URL and one click per state; the popup needs the drawer, the status popup and a card click). Its FAILs compare the app page with the prototype shell.
- Verified on the mocked path only. Not verified: a real key keeper, a real Mongo or Mongo with authentication, UK-01. No BACKLOG item is ticked for it.

## Fixed after the review
Redis wording shown for Mongo "denied" (a "Check" button that is not on screen), jargon in the "not trusted" line, a stale "Next unlocks" note beside a wide result, the status card pointing at a button it does not have, "Last read" without a zone, the result panel below the fold on phone, "Mongo" and "MongoDB" mixed, the accept tick never showing for a first save (wrong refusal reason), the address hint asking for a full `mongodb://` address, a manage pill that was always green, a dead "(N databases)" read, Replace pressable while a test runs.

## Differences and rulings
| Difference | Ruling |
|---|---|
| No saved-connection select; the address field takes `host:port` of this PC only | Only this PC is wired (no remote Mongo yet). Follow-up. |
| Step 3 "Recorder access" does not exist; the login is saved when you press Test | Same decision as Redis: one step fewer. |
| "I accept this" tick when the account can do more than read | Our decision: the recorder never writes, but a wide account needs a conscious tick. |
| Step 2 script uses a password prompt; no "Choose a password" box | The script asks for it in the Mongo shell, so the screen never sees the password. |
| States "denied" and "not trusted" are built but not in the prototype | They are real recorder states. |
| Status card is a 2x2 grid (SQL, Redis, Mongo, Sites) | The card grid already exists; Mongo joins it. The tutorial button on the card head is the existing one. |
| Manage buttons "Replace sign-in / Check again / Remove saved sign-in" | Matches the Redis popup's wording of the contract. |
| "In an investigation, these readings join the timeline" omitted | Not true until the timeline feed ships. |
| A Mongo that listens only on IPv6 loopback is not recorded | The listener-owner check is IPv4 only; `::1` is refused with a plain sentence. |

## Known gaps after the last fix round
- The server's fixed sentence for `mongo-not-trusted` (`internal/blackbox/mongopassword_words.go`) still says "the Mongo port"; the popup's own line is plainer. No test compares the two.
- "Last good read" has no time zone yet (the Redis popup shows HH:MM only). A zone suffix needs one shared formatter for both popups.
- The phone scroll is checked by a source-shape test and the capture, not on a real phone.
