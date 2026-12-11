# P-10 switch-spec-and-helper-design

Item folder: `.forge/bl-1007-ai-readable-mark/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`. `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W0-B (new, 2026-12-08, from the owner's answer D-1 B). Risk **high** (it designs a path that starts a process with administrator rights from a web request). Touches credentials: no (documents only). Release: rc.85 or later, never rc.84. Model: Opus, high effort (an administrator path is a design and security task). Replaces the held A plan (P-01 to P-09): the old plan said "this plan is replaced, not edited" if the owner picked B.

## Outcome

One document, `docs/ops/BL-1007-SWITCH-SPEC.md`, that says exactly how a real switch works, so the Opus design review (P-11) can read it and the builders (P-13 to P-18) can build from it. No code. It answers, with a reason for each answer and a mark UNVERIFIED where the code was not read:

1. The path: a button press in the window, then the Windows administrator prompt (UAC) that the person at the keyboard accepts, then a helper with administrator rights that asks the key keeper to mark or unmark. A precedent to read first: `internal/blackbox/elevate_windows.go` (`OSElevator`: `ShellExecute` with the verb `runas`, no `cmd.exe`, an answer file in a one-call folder). UNVERIFIED whether it can be reused as is.
2. What the helper is: the existing command `unravis sources ai-readable mark|unmark` run elevated (the keeper already refuses a caller without an elevated token, `internal/keeper/opspolicy_ops.go:67-73`), or a new small program. Which of the two, and why. The helper must keep every check the keeper makes and add none that weakens it.
3. What the window may send to the helper: only a saved connection id, a database, a collection and the eight read names, each matched against the strict patterns of the old REQ-009 (see the held spec). Never free text, never a path. The helper validates them again itself.
4. How the helper knows the press came from a person at this window and not from another program on the PC (a one-time token that the window creates, the helper checks and the keeper never sees; or the UAC prompt alone; the review decides). What happens when the same press is replayed.
5. What the person sees at the UAC prompt (the program name and publisher the prompt shows, UNVERIFIED), and what happens when the prompt is cancelled or times out (the setting is unchanged; the screen says so).
6. The audit line: the keeper's own line already names the administrator's id (`MarkedBy: c.Caller.SID`, `opspolicy_ops.go`); what the window shows (decision D-4: date and change number; the name is still a later question).
7. What the AI cannot do: no MCP tool, Code mode function, automation grant or sandbox binding can press the switch; the new guard test (P-15) says so in code.
8. Failure and abuse cases: the saved connection changes between press and run (the keeper's fingerprint already stales the mark); two presses; a press while the helper runs; the helper is killed; the policy file is unreadable (fail closed); a non-administrator Windows user (UAC asks for an administrator's password; what the screen says).
9. A comparison with the held A design and the reasons B is acceptable (the owner chose B on 2026-12-08).
10. Re-asks still open from the old decisions: D-2 (several databases on one saved connection) and D-3 (many at once) in the light of BL-1006 D-1 (the owner's answer: the RC Agent reads all sources, so how many saved connections need an allow step is a real number; UNVERIFIED how many of the about 30 sources are MongoDB connections used through `ops_live`), and D-5 (what is ticked when the panel opens). If the document needs the owner's answer, it lists the question in plain words with a recommendation; the packet does not wait for the answer (it builds for the recommendation, as the other items do).

## Write scope

- `docs/ops/BL-1007-SWITCH-SPEC.md` (new)
- `.forge/bl-1007-ai-readable-mark/spec.md` (add a section "Spec for D-1 B" that points at the document and lists the new requirement ids REQ-030 and up; leave the held A requirements in place and marked HELD)
- `.forge/bl-1007-ai-readable-mark/decisions.md` (only if the document needs a new owner question)

## Must not change

Any code, `internal/clicore/cmdtree/sources_aireadable_test.go` (read only here), `docs/ops/OPS-READER-SPEC.md`.

## Changes

1. Read, and quote with file and line: `internal/keeper/opspolicy_ops.go`, `internal/clicore/cmdtree/sources_aireadable.go`, `sources_aireadable_test.go:361-399`, `internal/blackbox/elevate_windows.go`, `internal/clisrv/handler.go:232` (`clicap.Gate`), `internal/clicap/matrix.go:78-84`.
2. Write the ten points above, each as numbered requirements REQ-030 and up with an Eval line (the test name and which packet defines it).
3. State the one rule the helper must keep: the helper can only ever call `ops.mark` and `ops.unmark` for a connection id that exists in the saved list, with the fixed field shapes; there is no argument that selects another keeper operation.
4. List every file the later packets will write, so lane collisions can be checked (`.forge/bl-1007-ai-readable-mark/plan.md`, "Lane places").

## Proof

The document exists, every REQ has an Eval, and P-11 can read it without asking the builder a question.

## Depends on

None for the start (a document). It runs now; the owner's answer D-1 B is the go for this design work only. No product code starts before P-11 gives its verdict and the owner approves the prototype (P-12).

## Eval

1. `ls docs/ops/BL-1007-SWITCH-SPEC.md | wc -l` prints 1.
2. `grep -c '^\*\*REQ-0[3-9][0-9]' docs/ops/BL-1007-SWITCH-SPEC.md` is at least 10.
3. `grep -c 'UNVERIFIED' docs/ops/BL-1007-SWITCH-SPEC.md` is at least 1 (nothing here was run on a real keeper) and `grep -c 'elevate_windows.go' docs/ops/BL-1007-SWITCH-SPEC.md` is at least 1 (the precedent was read).
4. `git diff --name-only $BASE..HEAD | grep -vxF -e docs/ops/BL-1007-SWITCH-SPEC.md -e .forge/bl-1007-ai-readable-mark/spec.md -e .forge/bl-1007-ai-readable-mark/decisions.md | wc -l` prints 0.
5. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.

## Parity

- CLI: `unravis sources ai-readable mark`, `unmark` and `list` (exist; the helper may run them elevated, the document decides).
- MCP: `no: pressing the switch grants an AI access, so no AI door may be able to press it.`
- Code mode: `no: pressing the switch grants an AI access, so no AI door may be able to press it.`
