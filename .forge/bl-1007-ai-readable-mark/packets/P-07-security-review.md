# P-07 security-review (Opus)

> **HELD 2026-12-08 (owner answered BL-1007 D-1 B).** This packet was written for the A design (a prepared command, no switch in the window). It is superseded by the B plan (P-10 to P-20) and is NOT built. It stays here for reference: P-10 decides what carries over, and P-13 and P-16 carry over the read helper, the read route and the web library. It has no place in the dependency graph.

Item folder: `.forge/bl-1007-ai-readable-mark/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`.

Wave W1, after P-02, P-03, P-04, P-09, P-05 and P-06 are built on the feature branch; the merge to develop waits for the verdict. Release: rc.85. Risk medium. This packet REVIEWS the Keeper client read, a security policy screen and a pasted administrator command; it changes no product code. Model: Opus (owner rule: Opus only for security and design review). The groomer does not do this review.

## Outcome

A written security review of the AI-readable screen with a go or no-go, in the repository.

## Write scope

- `docs/ops/BL-1007-SECURITY-REVIEW-RESULT.md` (new; one file)

## Must not change

Everything else. The reviewer reads and writes only this file.

## Changes

The reviewer is not handed a conclusion. Questions, each answered with a verdict, the quoted code and a smallest fix:

A. **Can the AI set the mark?** List every door that reaches the keeper: the window, the dashboard routes, the in-process CLI path (`clisrv`), MCP, Code mode, the sandbox bindings, automation. For each, can it send `ops.mark` or `ops.unmark`? Confirm `TestOnlyTheCommandAndTheKeeperNameThePolicyWrites` is unchanged and that its substring match cannot be defeated by building the name from pieces. Is there any way an MCP or Code mode call reaches the dashboard route and then a keeper write (there is no write method; confirm)?
B. **`Client.OpsMarks`.** Does it send only the list operation? Can a reply with extra or hostile fields reach the page? Is it refused when the keeper is stopped or the policy file is damaged, and never shown as allowed (fail closed)? Does it use the keeper's read class and rate limit?
C. **The route.** Allow-list complete: no address, user, auth source, TLS flag or fingerprint can leave. Labels scrubbed (control characters, bidi marks, 10,000 characters) and rendered as text. Who holds the dashboard session token. CSRF, DNS rebinding and `Origin` and `Host` checks for a GET that reads a security policy. The 5-second rule answers `429` with `Retry-After: 5` and replays no earlier answer: does it stop a page script from hammering the keeper, and is the fixed 429 body free of any label? Is the one last-request time shared by all callers a way for a page script to keep the real window locked out (denial of use)?
D. **The handoff command.** Review `buildMarkCommand`, `buildUnmarkCommand` and `buildMarkBlock`, and that the flag is `--ops` (the CLI refuses `--reads`). Can a database, collection or id that the CLI accepts and the screen accepts still do harm in `cmd`, PowerShell or both (`&`, `%`, quotes, `^`, backtick, `$`, newline, a leading `-`, `system.`, unicode look-alikes, very long values)? Is the label ever in a command? Is the block copied only when every line is clean?
E. **The administrator terminal.** The screen tells a person to run a command as administrator. Is the wording safe (never run an AI agent there)? Could a hostile label or keeper text tell the person to run something else? Is any text from the keeper or a saved connection shown in the steps?
F. **What the screen claims.** "Allowed" only when `current` is true and the keeper was read. The stale and orphan words. The sentence about the audit line: is it true (it depends on `TestOpsMarkAndUnmarkWriteAKeeperAuditLine`)? The sentence about what the agent can read: does it match `internal/mcp/ops.go:702` and `docs/ops/OPS-READER-SPEC.md:151`?
G. **Downgrade and policy format.** Confirm no change to the sealed policy format (D-4 A, D-2 A), so an older build does not set the file aside.
H. **The warning in Use settings (P-09) and the take-away flow.** Does the warning read only the one route, never write, and never show another connection's state? When the read fails does it stay silent without blocking Save? Is the take-away command built under the same id pattern and does it carry nothing but the id?
I. **The word scan of the door test.** Can `TestBL1007NoAIReadableWriteDoor` be defeated by a name built from pieces, a Unicode look-alike or a description-only mention, and does its whole-word rule still catch a tool called `mark`? Does `TestBL1007MarkWordScanIsWholeWord` pass "markers" and fail "mark"?
J. **What the design cannot do**, written plainly in the result and copied to the PR: the window cannot tell why a mark was refused; a mark grants reads of whatever the saved sign-in can read, and the keeper checks that sign-in is read-only on every read (not at mark time); an administrator who pastes a command someone else wrote has marked what it says; the screen does not show who marked.

## Proof

The result file, with numbered findings (severity: blocker, fix before merge, note), quoted code, failure scenario and smallest fix, ending in a line `Verdict: GO` or `Verdict: NO-GO` and the list of changes to the packets.

## Depends on

P-02, P-03, P-04, P-09, P-05, P-06 built (not merged to develop). Lane place (SHARED-RULES R1): none (it writes only its own docs file).

## Eval

1. `test -f docs/ops/BL-1007-SECURITY-REVIEW-RESULT.md` exits 0.
2. `grep -c "^Verdict: \(GO\|NO-GO\)$" docs/ops/BL-1007-SECURITY-REVIEW-RESULT.md` prints 1.
3. `grep -c "^[A-J]\. \|^## [A-J]\b\|^### [A-J]\b" docs/ops/BL-1007-SECURITY-REVIEW-RESULT.md` is at least 10 (each question A to J has an answer).
4. The merge happens only after `grep -c "^Verdict: GO$" docs/ops/BL-1007-SECURITY-REVIEW-RESULT.md` prints 1; then `node tools/factory/factory.mjs gate bl-1007-ai-readable-mark merge-sentinel pass --evidence docs/ops/BL-1007-SECURITY-REVIEW-RESULT.md` is run.
5. `git diff --name-only $BASE..HEAD | grep -vxF -e docs/ops/BL-1007-SECURITY-REVIEW-RESULT.md | wc -l` prints 0 (`$BASE` = the `Base: <sha>` line of this packet's first commit, SHARED-RULES R3).

## Parity

- CLI: `unravis sources ai-readable <verb>` (reviewed, not changed).
- MCP: `no: the mark grants an AI access, so the AI it grants must not be able to set it.`
- Code mode: `no: the mark grants an AI access, so the AI it grants must not be able to set it.`
- Eval: question A is the written proof that no MCP, Code mode or sandbox path writes the mark; eval 3 checks it was answered.
