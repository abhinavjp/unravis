# P-06 Prototype for the IIS request log chart group (BL-1011 family)

Item folder: `.forge/bl-1002-iis-log-chart/` (context.md, decisions.md, spec.md, plan.md).

Wave W0 step 2 (can start now; it is what the owner approves, not a build). Release: none, it gates rc.85. Risk low. Needs P-05 for the data and P-01 for the key names.

## Outcome
One standalone HTML file, double-click to open, built on the approved charts prototype family (`web/prototype/blackbox-status-charts-PROTOTYPE.html`), showing the IIS request log group inside Open charts, the lane picker entries, and the check picker row, on the scrubbed UK-01 snapshot from P-05 (or, if D-3 is blocked, labelled demo numbers from `internal/server/blackbox_demo.go` P-02, with a banner "Not a reading of a real server"). The owner sees it in the BL-1011 wizard round (the one meeting where he approves all prototypes) after the goldfish reviews.

## Write scope
- `web/prototype/blackbox-charts-iislog-PROTOTYPE.html` (new)
- `docs/prototypes/research/blackbox-chart-groups.md` (new; one research pass per screen type, reused by BL-1003)
- `docs/prototypes/reviews/blackbox-charts-iislog-design-gate.md` (new)
- `docs/prototypes/reviews/blackbox-charts-iislog-r1.md` (new; r2 only if round 1 had a blocker or 3 majors)

## Must not change
- Any file under `web/src`, `internal/`, `tools/`; the existing prototypes; the app, the dev server and the token (prototypes are standalone, `prototype-standalone-html-always`).

## Changes
1. Follow `docs/prototypes/PIPELINE.md` steps 0 to 8 with the Prototype skill, Impeccable and `audit-ai-design-slop`; read `docs/prototypes/KNOWN-CONFUSIONS.md` first. The research note uses `docs/research/rc-agent-grooming/research/A-iis-log-and-queue-primary.md` section 4 (copy and avoid lists) as its start.
2. The prototype holds these states, each reachable by a selector `data-state="<name>"`: normal, many-sites (3 sites and "show more"), 5xx-stretch (with exact 503 and the HTTPERR help line), slow-stretch, no-times, reset, rollover, behind, unreadable, left-out (D-1 A wording and the B fallback wording as a toggle in a decisions panel, outside the product frame), switched-off (the REQ-027 sentence, D-5 A and B as a toggle), empty (IIS not here), cut-at-cap, log-scale-with-zeros, keyboard, 390 px. Plus the lane picker group with four lanes and the check picker row (D-2 A and B as toggle).
3. A "Use it from the command line" help block names the three doors for the same numbers.
4. The decisions panel carries D-1 to D-5 for the wizard (3 to 5 calls, instant Next and Back) and the "waits for prototype" list of `decisions.md`.
5. The first line of `docs/prototypes/reviews/blackbox-charts-iislog-design-gate.md` is `Approved: pending`. Only the coordinator replaces it with `Approved: <date> by nachi` after the BL-1011 round; the build packets P-07 to P-10 check that line (the approval is a meeting, so this is how a builder can see it).
6. Deliver per PIPELINE.md step 8 (open the file in Chrome for the owner and put a copy on his Desktop; never give run commands).

## Proof
The precheck and the goldfish review files. The owner's approval is the gate (BL-1011).

## Depends on
P-01 (key names), P-05 (data). D-3 (needs `decisions.md` D-3 Status answered, or the labelled demo-numbers banner). Lane: none (`docs/prototypes/research/blackbox-chart-groups.md` and `web/prototype/*` are in no lane of SHARED-RULES R1).

## Eval
1. `node tools/prototypes/precheck.mjs web/prototype/blackbox-charts-iislog-PROTOTYPE.html` exits 0.
2. `grep -c 'data-state=' web/prototype/blackbox-charts-iislog-PROTOTYPE.html` is at least 15.
3. `grep -c -E '<script[^>]+src=|<link[^>]+href="https?:' web/prototype/blackbox-charts-iislog-PROTOTYPE.html` prints 0 (standalone, no network).
4. `grep -c 'W3SVC' web/prototype/blackbox-charts-iislog-PROTOTYPE.html` is at least 3 (real snapshot ids embedded).
5. `grep -c '^- \[ \]' docs/prototypes/reviews/blackbox-charts-iislog-design-gate.md` prints 0 (no open gate item).
6. `grep -c 'Cost:' docs/prototypes/reviews/blackbox-charts-iislog-r1.md` is at least 1.
7. `grep -c 'KNOWN-CONFUSIONS' docs/prototypes/reviews/blackbox-charts-iislog-design-gate.md` is at least 1.
8. `grep -c -i -E 'CLI|MCP|Code mode' web/prototype/blackbox-charts-iislog-PROTOTYPE.html` is at least 3.
9. `head -1 docs/prototypes/reviews/blackbox-charts-iislog-design-gate.md` prints `Approved: pending`.
10. `git diff --name-only $BASE..HEAD` lists only paths from `## Write scope` (`$BASE` is the commit the builder branched from, written as `Base: <sha>` in the first commit message; SHARED-RULES R3).

## Parity
- CLI: `unravis blackbox series --group iisLog` (shown in the prototype's help block)
- MCP: `blackbox_get_series` (group `iisLog`)
- Code mode: `unravis.blackbox_get_series`
Eval: item 8 plus P-03's tests; a prototype adds no code.
