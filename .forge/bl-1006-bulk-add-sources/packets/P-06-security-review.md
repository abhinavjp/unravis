# P-06 security-review (Opus)

Wave W1, after P-02, P-03 and P-04 are built on the feature branch; the merge to develop waits for the verdict. Risk medium. This packet REVIEWS credentials handling; it changes no product code. Model: Opus (owner rule: Opus only for security and design review; a plain sampler does not get one). The groomer does not do this review.

## Outcome

A written security review of the bulk add change with a go or no-go, in the repository.

## Write scope

- `docs/sources/BL-1006-SECURITY-REVIEW-RESULT.md` (new; one file)

## Must not change

Everything else. The reviewer reads and writes only this file.

## Changes

The reviewer is not handed a conclusion. Questions, each answered with a verdict, the quoted code and a smallest fix:

A. **The new `text` mode.** Can a secret-like key in the pasted text reach a log line, an error, a response, a panic message, the dashboard's request log (`internal/server/httplog.go`) or a crash dump? Is the 422 body free of the text in every branch? Does a JSON body that is both huge and escaped (6x `\u00XX`) fail safely (413) without echo?
B. **`Parse` run on a server input.** `sourcelist.Parse` was written for a file the person named; now a browser sends it. Check depth, size and duplicate-key limits against a hostile body; panic safety; time on a 256 KiB body (it runs before `importMu`: can many parses starve the server? `h.adds.allow()` limits only apply).
C. **Who can call the route.** The route needs the dashboard session token. List who holds it (the window, the in-process CLI path, anything that reads the launch link). Does the screen add a way for a page script or another origin to call the route (CSRF, DNS rebinding, `Origin` and `Host` checks)? Does the 429 apply limit still cover the text mode?
D. **The `actor` label.** `X-Unravis-Door: cli` can be sent by a browser or script. Confirm it is a label only and nothing else reads it; confirm a forged label cannot make a write look like a read or hide a call.
E. **The matrix cell.** Confirm that flipping `Gui` to Allow changes no run-time gate (only `CLIHuman` is checked at `internal/clisrv/handler.go:232`) and that `Auto`, `MCP`, `Sandbox` are still Deny and pinned. Is there any path by which an MCP or Code mode call can reach `importSourceList` (the bridge, `mcp.NewLocal`, a loopback request with the token)?
F. **The browser side.** Where can the pasted text live (component state, undo history of the textarea, the browser's form restore, drag and drop temp, the clipboard, autofill, screenshots taken by the e2e tool)? Is it dropped on refusal, close and navigation? Does a refused secret stay in the textarea's undo stack or the browser's session restore?
G. **The starter file.** It reads saved connection labels and ids. Does `GET /api/connections/recent` expose anything the starter could copy by mistake (the address with an embedded login, a username)?
H. **What the design cannot do**, to be written plainly in the result and copied to the PR: a person who pastes a password under an innocent key name (`name`, `label`) is not caught (only the key names are checked, and `connection`, `database` and `label` refuse address-shaped values); the saved connection's user is not checked to be read-only.

## Proof

The result file, with a numbered list of findings (severity: blocker, fix before merge, note), the quoted code, the failure scenario and the smallest fix, ending in a line `Verdict: GO` or `Verdict: NO-GO` and the list of changes to the packets.

## Depends on

P-02, P-03, P-04 built (not merged to develop).

## Eval

1. `test -f docs/sources/BL-1006-SECURITY-REVIEW-RESULT.md` exits 0.
2. `grep -c "^Verdict: \(GO\|NO-GO\)$" docs/sources/BL-1006-SECURITY-REVIEW-RESULT.md` prints 1.
3. `grep -c "^[A-H]\. \|^## [A-H]\b\|^### [A-H]\b" docs/sources/BL-1006-SECURITY-REVIEW-RESULT.md` is at least 8 (each question A to H has an answer).
4. When the verdict is NO-GO, the merge does not happen: `node tools/factory/factory.mjs gate bl-1006-bulk-add-sources merge-sentinel pass --evidence docs/sources/BL-1006-SECURITY-REVIEW-RESULT.md` is run only after `grep -c "^Verdict: GO$"` prints 1.
5. `git diff --name-only origin/develop` for the commit of this packet lists only `docs/sources/BL-1006-SECURITY-REVIEW-RESULT.md`.

## Parity

- CLI: `unravis sources import-list --file FILE [--yes]` (reviewed, not changed).
- MCP: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Code mode: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Eval: question E of the review is the written proof that no MCP or Code mode path reaches the route; Eval 3 checks it was answered.
