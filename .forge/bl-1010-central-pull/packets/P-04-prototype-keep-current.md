# P-04 Prototype: keep this computer up to date, last pulled

> **DEFERRED LAST (owner order, 8 Dec 2026). Release label: later. This note overrides the Release and Wave fields below.** The owner's main flow is: the RC agent reaches the Salt master, the master reaches the minion, and the minion reaches that server's own Unravis. There is no common (central) Unravis for now. This packet belongs to the central flow (one PC Unravis copying Blackbox files from many servers, its saved-computer screens, the pull scheduler or keep-up-to-date), so it is NOT built in rc.84 or rc.85 and nothing in rc.84 or rc.85 waits for it. The rest of this packet is unchanged and is built only when the owner re-opens the central flow. Owner answers already given: D-2 (any server can be selected, no restriction; still no remote write without his typed message) and D-8 A (low priority and a short pause for scheduled copies only, after the security review approves the command).

Item folder: `.forge/bl-1010-central-pull/` (spec.md, decisions.md, context.md). Wave: W0 step 1 (docs only: a standalone HTML file and review notes; it feeds the BL-1011 decision round). Risk: low. Release: rc.84 (prototypes for BL-1011 are rc.84, SHARED-RULES R6; the screens it describes are built in rc.85). Covers REQ-060 to REQ-064, REQ-081 to REQ-084, REQ-087, REQ-091, REQ-093 and decisions D-1, D-6, D-7, D-9, D-10.

## Outcome

One standalone HTML file with an embedded snapshot of the owner's real Servers data (27 computers, the 28 Nov pull of BG-SRV-UK-01) that shows the Servers screen switch, the last pulled line, the Blackbox view line, the filing note for logs that name no computer and the more-than-8 note, with every state in REQ-062 and the safeguard sentences of REQ-081 to REQ-084 and REQ-091 to REQ-093. The owner opens it by double-click. It is never wired into the app, a dev server or a token.

## Write scope

- `docs/prototypes/servers-keep-current/servers-keep-current-prototype.html` (new)
- `docs/prototypes/research/servers-keep-current.md` (new, one page)
- `docs/prototypes/reviews/servers-keep-current-design-gate.md` (new)
- `docs/prototypes/reviews/servers-keep-current-r1.md` (new)
- `docs/prototypes/reviews/servers-keep-current-r2.md` (new, only if round 1 requires it)

## Must not change

- Anything under `web/`, `internal/` or `cmd/`.
- `docs/prototypes/registry.json` is updated by the pipeline step (PIPELINE step 9, when the owner approves), not by hand here.
- No real host name, address or secret in the snapshot beyond the minion ids already shown on the owner's screen.

## Changes

1. Run `docs/prototypes/PIPELINE.md` steps 0 to 8: read `docs/prototypes/KNOWN-CONFUSIONS.md`, one research note (Elastic Fleet last activity, Velociraptor resume, from `docs/research/rc-agent-grooming/research/G-central-pull-primary.md` section 3), build with the prototype skill and Impeccable, auto gate, self-check, goldfish round 1, fix, round 2 only if needed.
2. Include the decisions the prototype holds, as visible alternatives with a switch: where the line lives (D-9: saved Blackbox row, status pop-up, host card), what happens to old time-stamped copies (D-7), the name clash line (D-6) and the confirm before a smaller window deletes local files (D-10).
3. Show all states: empty, loading, error with a plain reason, 27 computers with a filter, a very long computer name, "Not caught up", "Paused, will carry on" with the resume point, "Not copying: this computer is no longer in the saved list", paused after refusals ("Ask the Salt master administrator to allow this computer"), "Skipped: the PC drive is nearly full", "The clock on this PC looks wrong", the first-copy estimate ("about 24 hours; 26 computers are ahead of it"), the double-click guard ("Already copying this computer"), keyboard order. State words are exactly those of REQ-063.
4. Name the CLI, MCP and Code mode line next to each screen element in a notes panel (BL-1011 rule).

## Proof

- Real data path: the embedded snapshot is read from the owner's own saved list through `unravis servers list -o json` and `unravis blackbox status -o json` on the owner's PC, then scrubbed of addresses (memory rule: prototypes are standalone HTML with an embedded real-data snapshot).
- Opened for the owner in Chrome by the agent, plus a copy on the Desktop; no run command is given to the owner.

## Depends on

None. Output goes to the BL-1011 decision round; P-15, P-16, P-17, P-18 wait for its approval (`docs/prototypes/registry.json` lists the screen `servers-keep-current` and `docs/prototypes/contracts/servers-keep-current.md` exists).

## Eval

1. Scope check: `git diff --name-only $BASE..HEAD | grep -vxF -f <(sed -n '/^## Write scope/,/^## Must not/s/^- `\([^`]*\)`.*/\1/p' .forge/bl-1010-central-pull/packets/P-04-*.md) | wc -l` prints 0 (`$BASE` = the `Base: <sha>` of the first commit, SHARED-RULES R3).
2. `node tools/prototypes/precheck.mjs docs/prototypes/servers-keep-current/servers-keep-current-prototype.html` exits 0.
3. `grep -c 'minion' docs/prototypes/servers-keep-current/servers-keep-current-prototype.html` is 0 outside a hover title (REQ-063); the precheck word list is the judge.
4. `test -s docs/prototypes/reviews/servers-keep-current-design-gate.md && test -s docs/prototypes/reviews/servers-keep-current-r1.md` exits 0 and `head -5 docs/prototypes/reviews/servers-keep-current-r1.md | grep -c '^Cost:'` prints 1.
5. `grep -c 'CLI' docs/prototypes/servers-keep-current/servers-keep-current-prototype.html` is at least 3 and the same count holds for `MCP` and `Code mode` (the notes panel).
6. For each of the nine state sentences of Changes 3 the file holds one distinctive phrase: `grep -c 'Already copying this computer\|looks wrong\|no longer in the saved list\|Ask the Salt master administrator\|nearly full\|computers are ahead' docs/prototypes/servers-keep-current/servers-keep-current-prototype.html` is at least 6.
7. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.

## Parity

- CLI: `unravis servers list` (reads), `unravis servers pull` and `unravis servers keep-current` (writes), named in the notes panel.
- MCP: `servers_list`; pull and keep-current `later: BL-955`.
- Code mode: `unravis.servers_list`; pull and keep-current `later: BL-955`.
- Eval: eval 5 above counts the three names in the file.
