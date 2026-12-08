# P-07 coverage-prototype: the standalone prototype for the BL-1011 decision round

Item folder: `.forge/bl-1005-coverage-screen/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root. `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W0, step 4 (no product code; the owner decides in the BL-1011 round; prototype id `blackbox-coverage`). Release: gates P-08 to P-10, which ship in rc.85 (SHARED-RULES R6: anything that needs prototype approval). Risk: low. Builder: Sonnet, medium effort, with Impeccable and the AI-slop check (project rule), then the goldfish reviews of `docs/prototypes/PIPELINE.md`.

## Outcome
One double-click HTML file with an embedded snapshot of REAL coverage data (This PC's recorder and the saved Blackbox `web`) showing the coverage screen in every state of `spec.md`: all fresh, stopped, one type behind, SQL not readable, saved copy, PC clock wrong, remote host with SQL not reported, never recorded, error, loading, empty, long names (the twelve rows of the States table in `spec.md`). It also shows both entry points (the status pop-up button and the charts-page link) in the existing Blackbox status look. Decisions waiting on the prototype are listed in `decisions.md`.

## Write scope
- `web/prototype/blackbox-coverage-PROTOTYPE.html`
- `web/tests/fixtures/blackbox-coverage-snapshot.json` (the real snapshot the prototype embeds; P-08 reads it as its fixture; no secret, no path, no customer data)
- `docs/prototypes/research/blackbox-coverage.md`
- `docs/prototypes/reviews/blackbox-coverage-design-gate.md`
- `docs/prototypes/reviews/blackbox-coverage-r1.md` (and `-r2.md` only if the pipeline says so)

## Must not change
Any file under `web/src`, any server, dev server or token (rule: prototypes are standalone HTML, never wired into the app). The approved `blackbox-status-charts-PROTOTYPE.html`.

## Changes
1. Capture the snapshot read-only on the owner PC: `unravis blackbox coverage --host web -o json` and `unravis blackbox coverage -o json`, after P-02 has merged so the fields `status`, `say`, `behindHostSeconds` are real. Before P-02, derive them by the rules of `spec.md` and say so in the file header. Strip names the owner does not want shown (host names are kept; no customer data).
2. Build from the approved Blackbox status look (same tokens, pop-up shell). Words from `spec.md`, nothing else on the first screen: headline, table, retention line, SQL line.
3. Run `node tools/prototypes/precheck.mjs web/prototype/blackbox-coverage-PROTOTYPE.html`, Impeccable, the AI-slop check, the checklist, then one goldfish reviewer (steps 3 to 6 of PIPELINE.md). Record in the design-gate file.
4. Open it in Chrome for the owner and copy it to the Desktop (owner rule); never give run commands.

## Proof
Gate output files and the owner's typed approval in the BL-1011 round.

## Depends on
- P-02 merged (real fields; otherwise derived and labelled in the file header).
- Lane U (SHARED-RULES R1): no product file, so no lane slot; the prototype and review files are new. The owner's approval of the prototype is recorded in `decisions.md` (Prototype approval block, `Status: answered`) and in the BL-1011 round; P-08 to P-10 check it.

## Eval
1. `node tools/prototypes/precheck.mjs web/prototype/blackbox-coverage-PROTOTYPE.html` exits 0.
2. `grep -c 'data-state=' web/prototype/blackbox-coverage-PROTOTYPE.html` is at least 12 (one per state row named in Outcome).
3. `grep -c "Not recorded" web/prototype/blackbox-coverage-PROTOTYPE.html` is at least 1, and this exits 0 (banned words absent from the markup; scripts, styles, comments and the embedded snapshot are cut first, because the real snapshot carries keys such as `verdict` and `bucketSeconds`): `node -e "const h=require('fs').readFileSync('web/prototype/blackbox-coverage-PROTOTYPE.html','utf8').replace(/<script[\\s\\S]*?<\\/script>|<style[\\s\\S]*?<\\/style>|<!--[\\s\\S]*?-->/g,'');process.exit(/heartbeat|bucket|verdict/i.test(h)?1:0)"`. The state sections are static markup, so this reads what the owner sees.
4. `grep -c "<script src=\|http://localhost\|fetch(" web/prototype/blackbox-coverage-PROTOTYPE.html` prints `0` (standalone, no live wiring).
5. `test -s docs/prototypes/reviews/blackbox-coverage-design-gate.md` and `test -s docs/prototypes/reviews/blackbox-coverage-r1.md` and `test -s web/tests/fixtures/blackbox-coverage-snapshot.json` exit 0, and `grep -ciE 'password|connectionstring|secret|[A-Z]:[/]Users' web/tests/fixtures/blackbox-coverage-snapshot.json` prints 0.
6. Only the write scope changed: `git diff --name-only $BASE..HEAD | grep -vxF -e web/prototype/blackbox-coverage-PROTOTYPE.html -e web/tests/fixtures/blackbox-coverage-snapshot.json -e docs/prototypes/research/blackbox-coverage.md -e docs/prototypes/reviews/blackbox-coverage-design-gate.md -e docs/prototypes/reviews/blackbox-coverage-r1.md -e docs/prototypes/reviews/blackbox-coverage-r2.md | wc -l` prints 0.

## Parity
- CLI: `unravis blackbox coverage --host web` (the prototype data is its `-o json`; the file header names the exact command).
- MCP: `blackbox_get_coverage`.
- Code mode: `unravis.blackbox_get_coverage`.
Eval 1 to 5 are file checks; the data parity is proved by the built screen in P-09 (Eval 3 there).
