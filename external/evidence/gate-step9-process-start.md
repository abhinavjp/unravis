# Step 9's two package failures are a Windows process-start artefact of this host

The gate run on `d9191c18a` reported `3 failing, 39 in baseline, 2 new`:

```
NEW FAILURE pkg.api-audit-explorer/internal/pipesec
NEW FAILURE pkg.api-audit-explorer/internal/remote/sshdirect
```

A `pkg.` entry is a package-level failure with no failing test — a build failure, a timeout, or a test binary that never ran. This
workstream changes no file in either package: `git diff --name-only origin/develop...HEAD -- internal/pipesec internal/remote/sshdirect`
prints nothing.

## The same two packages, in the order the runs were made

| # | Tree | Command | Result |
| --- | --- | --- | --- |
| 1 | `origin/develop` `2b99a1fbf`, detached LF worktree, untouched by this workstream | the two packages alone, twice | `ok 2.803s` / `ok 18.598s`, then `ok 2.442s` / `ok 19.176s` |
| 2 | the same tree | `CGO_ENABLED=0 go test -count=1 -timeout 10m -json ./...`, then the gate's own `compare-go-failures.mjs` | `1 failing, 39 in baseline, 0 new` |
| 3 | `d9191c18a` (this branch) | the two packages alone, twice | `fork/exec …\pipesec.test.exe: Access is denied` and `fork/exec …\sshdirect.test.exe: Access is denied`, both times |
| 4 | the untouched tip first, then this branch, back to back | the two packages alone | the same two `Access is denied` lines on **both** trees |

Run 4 is the one that settles it: the untouched tree failed the same way, minutes after runs 1 and 2 had passed on that very tree. The
tree did not change; the host did. Windows refuses to start the two freshly built test binaries (`ERROR_ACCESS_DENIED` from
`CreateProcess`), and the comparison reports that as a package-level failure with no failing test.

The comparison output of run 2 is `clean-2b99a1fbf-all-compare.log`; its raw JSON (18.5 MB) is kept outside the repository.

## What this does and does not settle

- **Settled:** the two failures are not caused by this branch. The same two packages fail the same way, at the same moment, on an
  untouched checkout of develop, and they passed on that checkout minutes earlier.
- **Settled:** no file of `internal/pipesec` or `internal/remote/sshdirect` is in this branch's diff.
- **Not settled, and not claimed:** that the gate passes. It does not, on this host. No baseline entry was added, no check was weakened
  and no test was changed.
