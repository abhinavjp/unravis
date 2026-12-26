# Unravis: deliver external workstream 2

Your executor name is `external-2`. Follow [HANDLER.md](HANDLER.md): it holds the rules for every handler. This page only adds the allocation of 16 December and what differs.

- Your prefix is `external2`: branches start with `external2/`, not with the executor name.
- Your one pull request into `develop` is the draft from `external2/integration`, with `external2/PROGRESS.md` there as the progress board. Make each `external2/<id-lower>` branch from it, run the gate and the review, then merge it back with `git merge --no-ff`. Merge `develop` into it daily. CI runs only on that pull request.
- `node docs/backlog/groom/pick.mjs --executor external-2` is the truth about what is still yours; the table below is the original order.

## Your allocation (about 78 h primary, 44 h reserve; estimates, not a target; finish by Monday 21 December)
The full backlog line in `docs/BACKLOG.md` is the requirement. `node docs/backlog/groom/pick.mjs --executor external-2 [--id <ID>]` shows state. Lines and estimates come from a quick code reading: check the code first and build only what is left.

| Order | Package (own worktree; packages may run in parallel unless noted) | Items | Notes |
|---|---|---|---|
| 1 | IIS charts (~26 h) | BL-AUD-076, then BL-AUD-077 (same files, in sequence) | Prototypes `web/prototype/blackbox-charts-iislog-PROTOTYPE.html`, `...-iisqueue-PROTOTYPE.html`. Do not edit `internal/blackbox/catalogue.go`. |
| 2 | Recorder setup screens (~15 h) | BL-AUD-078, BL-AUD-080, then BL-AUD-081 | Prototypes `web/prototype/blackbox-check.html`, `recorder-connect.html`, `scheduled-cadence.html`; read `docs/prototypes/drift/` for them first. |
| 3 | Servers (~11.5 h) | BL-AUD-083, BL-AUD-084, BL-830 | Prototypes `web/prototype/servers-copy-progress-PROTOTYPE.html`, `servers-wizard-copy-progress-PROTOTYPE.html`. Fake the transport in tests. |
| 4 | Data safety (~17 h) | SWP-1129-3, FID-24, BL-700 | Security review for SWP-1129-3 and FID-24 (escape SQL identifiers). BL-700 copies no names or paths. |
| 5 | Compatibility and parity (~5.5 h) | BL-AUD-061, BL-1057 | Leave `internal/mcpsrv` alone. |
| Reserve 1 | Real-build journeys (~10 h) | REACH-8 | Unreachable journeys: skip with their id. |
| Reserve 2 | Doctor screen strings (~6 h) | BL-AUD-086 | Prototype `docs/prototypes/blackbox-doctor-journey/index.html`. Claude is changing recovery next to it: keep the diff narrow. |
| Reserve 3 | Button coverage (~28 h) | BBMX-2 | Last, because it touches many components: `data-*` hooks and click specs only, no visible change. Merge `develop` often. |

Start reserve items when every primary item is done or blocked, without asking.

**The prototype-gap items (BL-AUD-07x/08x):** the prototypes are already approved, so build what they show on real data. Preview-only or example-data strings are not features: list them for nachi instead of faking them or writing a drift record in nachi's name. Measure with `tools/requirements/proto-coverage.mjs` against a built program (read its header; say "not run" if you cannot build one) and raise `minPct` in `docs/requirements/screens.json` only to what you measured.

**Not yours.** Another external harness owns BL-630, BL-710, SWP-1129-1, BL-CF-05, SWP-1126-5, FID-17, BL-806, SWP-1125-1, SWP-1125-3, SWP-1206-2, BL-712, BL-750, SWP-1206-5, BL-714: do not edit its files (`internal/blackbox/{sqlservice_windows,service_update,logs,catalogue,sqlchecks,sqllogin_file}.go`, `internal/mcpsrv/`, `internal/server/blackbox_glance.go`, `case_key*.go`, `tools/remote/`). Claude is working on BL-1005, BL-1082 to BL-1085, BL-1110, BL-1174, BL-1176 to BL-1179 and on `tools/release/`, `tools/factory/`, `internal/cicli/`, `internal/localci/`, usage status and the hourly report: do not edit those. Everything else in the backlog is not yours either. New problems go in your report.
