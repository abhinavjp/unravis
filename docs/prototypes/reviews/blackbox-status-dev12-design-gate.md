# Blackbox status, DEV-12 (off by choice is not a problem): design gate

Prototype: `web/prototype/dev12/blackbox-status-PROTOTYPE-dev12.html` (a copy of the main prototype, standalone).
Change: one rule for every card. Off by choice or never set up = grey (idle), the word Off (or Not set up where nothing exists to turn on), one plain reason, a quiet outlined action, not counted in "needs you". A turned-on collector that cannot record = red or amber with the fix button, unchanged.

## Run 1 (after the build, 1440x900 and 390x844, dark and light)

### precheck (`node tools/prototypes/precheck.mjs`, out dir in the session scratchpad)
PASS first-screen words 76 (budget 120); label length; sentence length; overflow 390 and 1440; click-dead (26 clicked, 0 dead); layout (no collisions, far icons, gaps); console errors none. WARN contrast skipped (axe-core not installed), same as the main prototype.

### Impeccable (critique and audit read-through; the `detect` launcher was not run, per PIPELINE step 3)
| # | Finding | Action |
|---|---------|--------|
| I1 | Hierarchy: red cards still dominate, grey Off cards recede (dashed outline, no tint). Matches the rule. | none |
| I2 | State is not colour alone: Off has a minus-in-circle icon plus the word, Not set up the same, problem cards keep the exclamation icon plus red bar. | none |
| I3 | Light theme: the dashed border stays visible on white. | none |
| I4 | "Nothing needs you now" in green while SQL, Redis and MongoDB are not recording could over-reassure. The three grey chips right below carry the answer. | kept; goldfish asked about it (see r1) |
| I5 | The idle chip of "Old gaps" and the Off chip share one icon; both mean "calm, not a problem". | accepted, consistent |
| I6 | Detail screens: SQL, Redis, MongoDB off now show State plus one reason line and one quiet button; no filled primary button on an optional action. | done |

### AI Slop (audit-ai-design-slop), 1440 and 390
No P0 or P1. P3: the dashed outline could read as decoration; it has a job (marks "nothing running here") and is dropped on any real problem. No decorative stacking, no fake proof, no new colour, no new component.

Open findings after run 1: none.

## Deliberate choices to check
- Sorted last: the card grid is fixed by design (cards never move), so Off cards keep their place; `weight` ranks idle last wherever a list is sorted (the admin note only lists real problems, so no visible change).
- Recorder paused by the person (`rs === 'user'`) is now grey "Paused by you", not counted, headline grey "Recording is paused". Stopped by a problem (disk, service, room) stays red.

## Run 2 (after round 1 fixes: "Optional." on SQL reasons, headline names the optional ones)
precheck: PASS (76 first-screen words, 0 FAIL, 1 WARN contrast skipped), no console errors. Flow script (Playwright, 5 problem fixtures, paused, other-server notes): no page errors. 390 width: headline wraps to two lines, no overflow. Open findings: none.
