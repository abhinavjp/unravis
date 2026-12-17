# Why the gate's step 4 failed here: the checkout's line endings, not the branch

The complete integration gate failed at **step 4 (tests of the CI tools)** with three commands:

```
node tools/ci/test-fast-gate-jobs.mjs      exit 1
node tools/decisions/test-decisions.mjs     exit 7
node tools/factory/watchdog/test-watchdog.mjs exit 1
```

All three fail for the same environmental reason and pass on the same commit when the working tree has **LF** line endings:

| Command | CRLF checkout (this machine, `core.autocrlf=true`) | LF checkout of the same commit `f870063c8` |
|---|---|---|
| `node tools/ci/test-fast-gate-jobs.mjs` | exit 1 — "Windows job removed: the edit changed nothing, so it proves nothing (update the mutant)"; the assertion prints the workflow text with `\r\n` | exit 0 |
| `node tools/decisions/test-decisions.mjs` | exit 7 — `SyntaxError: Unexpected non-whitespace character after JSON at position 2743` in `tools/decisions/lib/render.mjs:26` | exit 0 |
| `node tools/factory/watchdog/test-watchdog.mjs` | exit 1 — `not ok 2 - sweep-import-closure-and-installed-layout` | exit 0 |

Evidence: `external/evidence/clean-a0869-tool-*.log` (CRLF, on the earlier base `a0869d662`) and
`external/evidence/lf-tool-*.log` (LF, on `f870063c8`). The LF worktree was created with a one-shot
`git -c core.autocrlf=false worktree add --detach …`; **no git configuration was changed or stored**.

This is not a defect of this workstream's branches: the same three commands fail on a clean checkout of `origin/develop`
with CRLF endings and pass on a clean checkout with LF endings. The repository's `.gitattributes` says text files keep the
checkout's `core.autocrlf` behaviour and that "the web test helpers normalise CRLF->LF at their read point, so they pass on both";
these three tool self-tests do not normalise, so on a Windows machine with `core.autocrlf=true` they cannot pass. They were
not modified here: CI tooling outside this allocation is not ours to fix.

**Consequence for the gate.** `tools/ci/prepush.sh` must be run in a checkout with LF endings on this machine. The gate is
therefore run for each packet in a detached LF worktree at the packet's committed HEAD; the committed blobs are identical
(the gate's own diff-based steps read `git show HEAD:<file>`), only the working tree's line endings differ.

Step 9 (tests of the affected packages) is a different matter: its four "new failures" are runtime/environment failures
reproduced on a clean checkout (`external/evidence/gate-failures-clean-develop.md`), not line-ending artefacts.
