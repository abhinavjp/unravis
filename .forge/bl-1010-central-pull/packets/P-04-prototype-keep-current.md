# P-04 Prototype: keep this computer current, last pulled

Wave: W0 (docs only: a standalone HTML file and review notes; it feeds the BL-1011 decision round). Risk: low. Release: rc.85. Covers REQ-060 to REQ-064 and decisions D-1, D-7, D-9.

## Outcome

One standalone HTML file with an embedded snapshot of the owner's real Servers data (27 machines, the 28 Nov pull of BG-SRV-UK-01) that shows the Servers screen switch, the last pulled line, the Blackbox view line, the filing note for logs that name no computer and the more-than-8 note, with every state in REQ-062. The owner opens it by double-click. It is never wired into the app, a dev server or a token.

## Write scope

- `docs/prototypes/servers-keep-current/servers-keep-current-prototype.html` (new)
- `docs/prototypes/research/servers-keep-current.md` (new, one page)
- `docs/prototypes/reviews/servers-keep-current-design-gate.md` (new)
- `docs/prototypes/reviews/servers-keep-current-r1.md` (new)
- `docs/prototypes/reviews/servers-keep-current-r2.md` (new, only if round 1 requires it)

## Must not change

- Anything under `web/`, `internal/` or `cmd/`.
- `docs/prototypes/registry.json` is updated by the pipeline step, not by hand here.
- No real host name, address or secret in the snapshot beyond the minion ids already shown on the owner's screen.

## Changes

1. Run `docs/prototypes/PIPELINE.md` steps 0 to 8: read KNOWN-CONFUSIONS, one research note (Elastic Fleet last activity, Velociraptor resume, from `research/G-central-pull-primary.md` section 3), build with the prototype skill and Impeccable, auto gate, self-check, goldfish round 1, fix, round 2 only if needed.
2. Include the three decisions the prototype holds, as visible alternatives with a switch: where the line lives (D-9: saved Blackbox row, status pop-up, host card), what happens to old time-stamped copies (D-7), and the name clash line (D-6).
3. Show all states: empty, loading, error with a plain reason, 27 machines with a filter, a very long machine id, behind, stopped with a resume point, keyboard order.
4. Name the CLI, MCP and Code mode line next to each screen element in a notes panel (BL-1011 rule).

## Proof

- Real data path: the embedded snapshot is read from the owner's own saved list through `unravis servers list -o json` and `unravis blackbox status -o json` on the owner's PC, then scrubbed of addresses (memory rule: prototypes are standalone HTML with an embedded real-data snapshot).
- Opened for the owner in Chrome by the agent, plus a copy on the Desktop; no run command is given to the owner.

## Depends on

None. Output goes to the BL-1011 decision round; P-15, P-16, P-17, P-18 wait for its approval.

## Eval

1. `node tools/prototypes/precheck.mjs docs/prototypes/servers-keep-current/servers-keep-current-prototype.html` exits 0.
2. `grep -c 'minion' docs/prototypes/servers-keep-current/servers-keep-current-prototype.html` is 0 outside a hover title (REQ-063); the precheck word list is the judge.
3. `test -s docs/prototypes/reviews/servers-keep-current-design-gate.md && test -s docs/prototypes/reviews/servers-keep-current-r1.md` exits 0 and the r1 file's first lines contain `Cost:`.
4. `grep -c 'CLI' docs/prototypes/servers-keep-current/servers-keep-current-prototype.html` is at least 3 and the same count holds for `MCP` and `Code mode` (the notes panel).
5. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: `unravis servers list` (reads), `unravis servers pull` and `unravis servers keep-current` (writes), named in the notes panel.
- MCP: `servers_list`; pull and keep-current `later: BL-955`.
- Code mode: `unravis.servers_list`; pull and keep-current `later: BL-955`.
- Eval: eval 4 above counts the three names in the file.
