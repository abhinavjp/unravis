# Unravis: deliver the external workstream

Your executor name is `external`. Follow [HANDLER.md](HANDLER.md): it holds the rules for every handler. This page only adds the allocation of 16 December and what differs.

- Your prefix is `external`: branches start with `external/`, not with the executor name.
- Your one pull request into `develop` is the draft from `external/integration`, with `external/PROGRESS.md` there as the progress board. Make each `external/<id-lower>` branch from it, run the gate and the review, then merge it back with `git merge --no-ff`. Merge `develop` into it daily. CI runs only on that pull request.
- `node docs/backlog/groom/pick.mjs --executor external` is the truth about what is still yours; the table below is the original order.

## Your allocation (about 18 h primary, 15 h reserve; estimates, not a target)
Work top to bottom. The full backlog line in `docs/BACKLOG.md` is the requirement. `node docs/backlog/groom/pick.mjs --id <ID>` shows its state; `docs/backlog/groom/verified.json` has code notes for some. Lines may be stale: read the code first and build only what is left. If nothing is left, record the proof on the line and move on.

| Order | Package | Items | Notes |
|---|---|---|---|
| Primary A | Recorder resilience (~9.5 h) | BL-630, BL-710, SWP-1129-1 | Windows service code. Footprint before/after for SWP-1129-1. |
| Primary B | Small contracts (~5 h) | BL-CF-05, SWP-1126-5, FID-17 | BL-CF-05 may touch `web/src`. |
| Primary C | SQL coverage research (~4 h) | BL-806 | Documents only, primary sources, cite each. Keep the coverage-matrix edit small: unmerged `claude/bbx-sqlread` edits it too. |
| Reserve 1 | MCP limits (~5 h) | SWP-1125-1, SWP-1125-3 | Audit integrity and denial of service: security review. |
| Reserve 2 | Tray glance cost (~3 h) | SWP-1206-2 | Measure before and after. |
| Reserve 3 | Case unlock gaps (~3 h) | BL-712 | Erases data: security review; reproduce each gap with a test first. |
| Reserve 4 | Small hardening (~4 h) | BL-750, SWP-1206-5, BL-714 | Windows junction and process behaviour. |

Start reserve items once every primary item is done or blocked, without asking.

Not yours, even if related: everything else in the backlog. Another executor (Claude) is working on BL-1005, BL-1082 to BL-1085, BL-1110, BL-1174, BL-1176 to BL-1178 and on `tools/release/`, `internal/cicli/`, `internal/localci/`, factory usage status and the hourly report: do not edit those. New problems you find go in your report.
