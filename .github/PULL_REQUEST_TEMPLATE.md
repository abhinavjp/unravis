## What and why
<!-- One or two sentences. The backlog id (BL-...) if there is one. -->

## Gate evidence (docs/ci/THREAD-GATE.md)
<!-- Paste the last lines of `bash tools/ci/prepush.sh`, or say which step could not run and why. "Checked" alone is not evidence. -->
- [ ] Branch contains the tip of `develop`; pushed once after the gate
- [ ] `bash tools/ci/prepush.sh`: ready to push
- [ ] No generated files (`web/dist`, `cmd/unravis-setup/ui`, `cmd/unravis-lite/ui`)
- [ ] New or changed tests are Windows-safe (`node tools/ci/windows-risk.mjs` is clean or each line has `// winok: <reason>`)
- [ ] Goroutines, locks, channels or timers added: `go test -race` run on these packages: <!-- list, or "none added" -->
- [ ] A test fails without this change (name it):
- [ ] Nothing added to a baseline or known-failure file (or: backlog id and reason)
- [ ] If people can see this change in the app: a What's new note is in `docs/whatsnew/fragments/` (see `docs/whatsnew/README.md`). Otherwise: "no visible change", with the reason: `No visible change: <reason>`
- [ ] UI change: Playwright flows (`UIT-...`, 1440 and 390, dark and light, empty/loading/error/long/many, keyboard), screenshot report read by a fresh reviewer (`docs/prototypes/reviews/<slug>-ui-r1.md`), findings fixed, flows re-run (docs/prototypes/PIPELINE.md step 10). Otherwise: "no UI change"
- [ ] UI change: matches the approved prototype, or deviations are listed and approved (list them under "Deviations" below; docs/prototypes/PIPELINE.md step 9). Otherwise: "no UI change"
- [ ] Reachable: a person gets to what this builds by clicks from the home screen, and a Playwright test that starts at the home screen follows that path (CLI or MCP only: the test that makes the call). Or this is `backend only`: not ticked, not in What's new (fill the field below)
- [ ] Parity: if this changes the web UI, the "## Parity" section below names the CLI, MCP and Code mode equivalent (or `no: <reason>` or `later: BL-id`). Otherwise: "no UI change"
- [ ] Help: every new CLI command, MCP tool or Code mode function has help text an AI can use alone (Short line, example, flag usage, tool and input descriptions)
- [ ] Part of a split feature (backend, prototype, UI)? The same `Group:` is on every part in docs/BACKLOG.md; this PR stays on a feature branch or behind an off-by-default `Flag:` until all parts are ready. Otherwise: "not a grouped feature"

## Click path from the home screen
<!-- Home > More > ... (the clicks) and the test file that follows them. Or "CLI path: ..." / "MCP path: ..." with its test. Or "backend only: not done" with the BACKLOG id of the UI item that will reach it. Group: <slug or none>. -->

<!-- completeness:start -->
## Does a person reach this? (docs/ci/COMPLETENESS-GATES.md)
<!-- Answer for every feature or capability this PR adds. A backend that nobody can reach is not done. -->
- Entry point (screen, CLI command or MCP tool):
- Click path from home (or CLI / MCP call):
- Test name (a spec that starts at home and reaches it):
- Backend only? Say so, and say which PR adds the screen:
<!-- completeness:end -->

## Parity (docs/ci/COMPLETENESS-GATES.md; CI fails a web UI change without it)
<!-- Anything the UI can do must also be possible through the CLI, the MCP tools and Code mode. Per line, write one of: a `backticked command or tool` (it exists or this PR adds it), `no: <reason, 12+ characters>`, or `later: BL-123 <reason>` (an item in docs/BACKLOG.md). A restyle, copy or layout change with nothing new to do: replace the three lines with one: "No new capability: <what changed>". Delete this whole section only if no web UI file changed. -->
- CLI:
- MCP:
- Code mode:

## Reuse map
<!-- Required when Blackbox, ops, MCP or Code Mode files change (tools/ci/check-blackbox-matrix.mjs, R5). 3 to 6 lines: file and function, reused or why not, what you made reusable. Or delete this heading and write one line: "Reuse map: none, <reason>". -->

## Mock versus live data (UI changes)
<!-- Routes the tests answer themselves (MOCK) and what ran on the real demo app. Say what was NOT run on a real server. "no UI change" if none. -->

## Deviations from the approved prototype
<!-- Container, widget, layout or state that differs, with the reason and who approved. "none" if it matches. -->

## Failures that are not from this change
<!-- A test that also fails on a clean develop: name it and the backlog item. Otherwise "none". -->
