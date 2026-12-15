# Requirements ledger and release-scope gate

Owner rule (nachi, 2026-12-13, cmsg_0154i2a1DFEjyop1DCimMhQMC28jtQcDpXhERtNsWQ1S3C): completeness before correctness. Something the owner asked for or approved that is not in the released artifact is a factory failure, found by a script, never by the owner.

## The chain (each link is a file a script can read)

owner message (`docs/audit/owner-statements`, cmsg id and exact words) -> requirement row (`docs/audit/requirements.jsonl`) -> backlog item (`docs/BACKLOG.md`, tag `rc.N`) -> approved prototype (`docs/prototypes/contracts/*.md`, `docs/requirements/screens.json`) -> implementing commit (subject names the id, changes non-doc non-test code) -> test (spec or Go test naming the id) -> marker in the built artifact (UI string, CLI verb, route) -> release (`docs/requirements/rc-scope.json`).

## What a release must satisfy (`node tools/requirements/check.mjs --rc auto [--exe unravis.exe --require-artifact]`)

- S1 Every backlog item tagged `rc.N` is in the rc.N scope or deferred with the owner's message id. No silent omissions.
- S2 Every scope item has an implementing commit. A commit that only mentions the id (a backlog edit, a docs change) is not one.
- S3 Every marker of every scope item is in the built `unravis.exe`. This is the "released artifact" link; run it on the packaged build, not the dev tree.
- S4 Scope approvals and deferrals cite an owner message id (`cmsg_...`). "Approved" is never a claim without the id.
- S5 Prototype coverage (`tools/requirements/proto-coverage.mjs`): the text every approved prototype shows must be in the binary, per `screens.json`; the percentage may only rise (ratchet) and `mustHave` strings must be present. It starts from the prototype, so a screen that was never built fails with no code or test to point at.
- S8 Regression ratchet: every marker in `shipped-markers.json` (a delivered ask, text found in the source and in a real build) must still be in the built app. Add an item there when an ask is delivered and has text a build contains; a delivered feature cannot silently disappear. Backend-only or process items have no text and need a packaged-app journey instead.
- S0 The scope file exists and declares this rc (an undeclared scope is a gap, an empty list is a decision).
- S7 An item ticked done for this rc must be in the scope with markers (a claim nothing can check fails), and a scope item's `absent` strings (a wrong default, a removed choice) must NOT be in the built app.
- S6 `tools/requirements/check-approved-edits.mjs`: an approved contract or prototype may change only with `Owner-Cite: cmsg_...` in the PR body or in the changed text. A contract is never edited to match the build.

Deferral is allowed; silence is not. An item the owner asked for "immediate" goes in the next rc scope, or has a deferral that cites the owner's own words.

Where it runs: `Promote-Develop.ps1` runs `--only S0,S1,S2,S4,S7` against the scope and backlog at the commit being promoted (a promote that would drop approved work refuses before any branch exists); `Invoke-VerifyRelease.ps1` step B3a runs `--only S0,S3,S5,S7 --exe <installed unravis.exe> --require-artifact` against the scope at the tag. `tools/requirements/test-check-adversarial.mjs` proves, with one wrong-in-one-way world per case, that a never-built screen (S5), an omitted requirement (S1, S0, S4), a wrong default (S7 absent) and a false completion claim (S7, S2, S3) are each caught, and that the real BL-1089 scope fails against an rc.90-shaped binary.

Convention (S2 depends on it): a pull request that changes product code names its backlog id (BL-1089, BL-AUD-009) in the title or body, or says `BL-none: <reason>`; `tools/ci/check-pr-backlog-id.mjs` runs in the fast gate (warns until 2026-12-17, then fails). S2 counts the id in a PR's title on its merge commit as the implementing claim for everything that PR changed.

## How a thread uses it

1. New owner ask or approval: add the backlog item with its `rc.N` tag and the owner message id in the text; add it to `rc-scope.json` under that rc with `approvedRef` and `markers` (the exact UI strings, CLI verbs or routes that prove it shipped).
2. Before cutting an rc: `node tools/requirements/check.mjs --rc auto` (source), then on the packaged exe `--exe <path> --require-artifact`.
3. Never tick an item or call it shipped on the strength of a merged PR or passing tests; ticks need the item's own Done-also-needs (live path) and the markers must be in the artifact.
4. Regenerate the audit when the chat or backlog changed a lot: `docs/audit/README.md`.

## Files

- `rc-scope.json`: per rc, `items[{id,title,approvedRef,markers,owner}]` and `deferrals[{id,ref,reason}]`.
- `screens.json`: approved prototypes, artifact, `minPct` ratchet, `mustHave`.
