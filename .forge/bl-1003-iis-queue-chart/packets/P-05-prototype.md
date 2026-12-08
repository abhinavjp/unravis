# P-05 Prototype for "Waiting requests per pool" (BL-1011 family)

Item folder: `.forge/bl-1003-iis-queue-chart/` (context.md, decisions.md, spec.md, plan.md).

Wave W0 step 2 (can start now; it is what the owner approves, not a build). Release: none, it gates rc.85. Risk low. Uses the real pool names and units from P-01.

## Outcome
One standalone HTML file, double-click to open, showing the two cards (D-1 A), the per-pool lines with plain names, the empty-queue captions (D-3 A), the help about the full queue and HTTPERR, the lane picker lane and the "use it from the command line" block, on the scrubbed UK-01 snapshot of P-01 (or, if P-01 is blocked, labelled demo numbers with the banner "Not a reading of a real server"). The owner sees it in the BL-1011 wizard round (the one meeting where he approves all prototypes) after the goldfish reviews.

## Write scope
- `web/prototype/blackbox-charts-iisqueue-PROTOTYPE.html` (new)
- `docs/prototypes/reviews/blackbox-charts-iisqueue-design-gate.md` (new)
- `docs/prototypes/reviews/blackbox-charts-iisqueue-r1.md` (new; r2 only if round 1 had a blocker or 3 majors)

## Must not change
- Any file under `web/src`, `internal/`, `tools/`; the existing prototypes; `docs/prototypes/research/blackbox-chart-groups.md` (BL-1002 P-06 writes it, this packet only reads it); the app, the dev server and the token.

## Changes
1. Follow `docs/prototypes/PIPELINE.md` steps 0 to 8; read `docs/prototypes/KNOWN-CONFUSIONS.md` and the research note `docs/research/rc-agent-grooming/research/A-iis-log-and-queue-primary.md` section 4 first. Reuse the chart-group research pass written by BL-1002 P-06 (`docs/prototypes/research/blackbox-chart-groups.md`) instead of repeating it; if that file does not exist yet, wait for BL-1002 P-06.
2. States, each reachable by `data-state="<name>"`: normal (all pools at zero), one-pool-queueing (size grows, age shown), rejected-burst, age-absent-while-empty (D-3 A caption and B toggle), many-pools (30, busiest 5 and a chooser), long-dotted-names (`api.example.com pool (blue)#2`), pool-recycled, not-readable, no-iis (empty), loading, error, keyboard, 390 px. Plus the lane in the lane picker (D-4 A) and the second card of machine-wide lines with the Integrated-mode note on the ASP.NET line only.
3. A "Use it from the command line" block names `unravis blackbox series --group http`, `blackbox_get_series` and `unravis.blackbox_get_series`.
4. The decisions panel carries D-1, D-3 and D-4 as questions and D-2 as a one-click confirmation (3 to 5 calls, instant Next and Back) and the "waits for prototype" list of `decisions.md`; the wizard round is shared with BL-1002's prototype.
5. The first line of `docs/prototypes/reviews/blackbox-charts-iisqueue-design-gate.md` is `Approved: pending`. Only the coordinator replaces it with `Approved: <date> by nachi` after the BL-1011 round; the build packets P-06 to P-08 check that line (the approval is a meeting, so this is how a builder can see it).
6. Deliver per PIPELINE.md step 8 (open in Chrome for the owner and put a copy on his Desktop; never give run commands).

## Proof
The precheck and the goldfish review files. The owner's approval is the gate (BL-1011).

## Depends on
P-01 (names and units), P-02 (final labels); BL-1002 P-06 (the shared research note, read only). Decisions D-1 to D-4 are asked inside the prototype. Lane: none (`web/prototype/*` and `docs/prototypes/reviews/*` are in no lane of SHARED-RULES R1).

## Eval
1. `node tools/prototypes/precheck.mjs web/prototype/blackbox-charts-iisqueue-PROTOTYPE.html` exits 0.
2. `grep -c 'data-state=' web/prototype/blackbox-charts-iisqueue-PROTOTYPE.html` is at least 12.
3. `grep -c -E '<script[^>]+src=|<link[^>]+href="https?:' web/prototype/blackbox-charts-iisqueue-PROTOTYPE.html` prints 0.
4. `grep -c -i "Integrated" web/prototype/blackbox-charts-iisqueue-PROTOTYPE.html` is at least 1, and every match sits in the ASP.NET line text (check: `grep -n -i "Integrated" web/prototype/blackbox-charts-iisqueue-PROTOTYPE.html | grep -v -i "ASP.NET" | wc -l` prints 0).
5. `grep -c '^- \[ \]' docs/prototypes/reviews/blackbox-charts-iisqueue-design-gate.md` prints 0.
6. `grep -c 'Cost:' docs/prototypes/reviews/blackbox-charts-iisqueue-r1.md` is at least 1.
7. `grep -c -i -E 'CLI|MCP|Code mode' web/prototype/blackbox-charts-iisqueue-PROTOTYPE.html` is at least 3.
8. `head -1 docs/prototypes/reviews/blackbox-charts-iisqueue-design-gate.md` prints `Approved: pending`.
9. `git diff --name-only $BASE..HEAD` lists only paths from `## Write scope` (`$BASE` is the commit the builder branched from, written as `Base: <sha>` in the first commit message; SHARED-RULES R3).

## Parity
- CLI: `unravis blackbox series --group http` (named in the prototype's help block)
- MCP: `blackbox_get_series` (group `http`)
- Code mode: `unravis.blackbox_get_series`
Eval: item 7 checks the three doors are named; the key proof is P-04.
