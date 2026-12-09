# BL-1012 Ranked answers: context

Groomed 8 Dec 2026 on branch `claude/rc-agent-grooming` (develop at e17e9178). Read-only on product code.

## Goal

**Problem.** The RC Agent asks Unravis for a host and a UTC window and gets back many series. It must read all of them to find which figure moved first. The PDF (R2) asks the answer to help with that: an ONSET mark where a metric jumps, and a merged view "so the agent sees what moved first". Today the series answer has no such mark and no order (`internal/server/blackbox_series.go:733-737`, lines sorted by key at `:612-624`).

**Outcome.** A series answer and an `ops blackbox` answer can carry one optional field, `ranked`: a short list of the figures that changed in the window, each with when it first changed, by how much against its own normal, in what unit, and a citable record id. Every door reads it from one shared implementation: `blackbox_get_series`, `ops_blackbox`, `unravis blackbox series`, `unravis ops blackbox`, Code mode (same tools), Salt module `unravis.blackbox`. The list says "changed first" and "changed most", never "caused by".

**Done when** (all deterministic, see `spec.md`):
1. The same window gives the same `ranked` list at `points=12` and `points=120`.
2. Golden-file tests of the ranking rules pass (inputs, order, ties, exclusions).
3. The four doors return the same list for the same window (a Go test calls the shared code and each door).
4. A real window on this PC's recorder and on UK-01 returns a list whose first item a person agrees with (W2, live). You will need to: look at the first items of that list for a window you know and tell me whether you agree; nothing on a server is changed for this check.

**Not in scope.** A cause claim. A new collector or agent (deferred items stay deferred). Audit-side ranking (audit has its own `investigate` engine). A new screen (BL-1012 is backend only; the chart screen is not changed). Alerting or push (R12 is dropped). Ranking across hosts. Reference-window input (decision D-2, later).

## What the PDF asked for exactly

The PDF text is `docs/research/rc-agent-grooming/source/Unravis-Developer-Requirements.txt`. The backlog item says "check first what the PDF asked for exactly". Result:

| Line | Text | Meaning |
|---|---|---|
| 30 | "R2 Read-only MCP tools for every collected data type" | R2 is not "ranked answers". R2 is the set of read tools. The triage label "R2 ranked answers" (`docs/research/rc-agent-completion-triage.md`, table row R2) is the backlog's own reading. |
| 153-161 | R2 What / Done when: "tools/list returns them; each answers for a host and UTC window with citable record ids, and refuses rather than guesses when out of scope" | The read tools exist today (`blackbox_get_series` and others, triage "Parity today": all three doors). |
| 168-169 | "resolution (1-60 min) ... ONSET marks where a metric jumps" | Table text is scrambled by the PDF-to-text step. By the order of the tool names (coverage, server_metrics, process_history, ...) these two cells belong to `server_metrics`. UNVERIFIED: pairing by order; the PDF itself is on the owner's PC. The ONSET mark is the closest thing in the PDF to "rose first". |
| 190-192 | `timeline (P2)`: "All data types merged per minute, so the agent sees what moved first" | The second ask. A merged per-minute view across data types. |
| 289 | "Bounded output. Paged, newest-first or ranked as documented, with a stated maximum window per call." | The only use of the word "ranked". It says: if an answer is ranked, document the order. It does not ask for deviation ranking. |
| 313-317 | Acceptance test: "Was the app server busy / Any crash, recycle or restart" etc. | The agent needs to see what moved first in 09:30-10:30 on one host. |

**Settled.** The PDF asks for three things: an ONSET mark per metric, a merged "what moved first" view, and a documented order wherever an answer is ranked. "Biggest deviations first" is the backlog's wording, not the PDF's. The PDF's wording points at time order (what moved first). The backlog adds size order. Decision D-1 asked the owner which one leads; he answered C on 2026-12-08: two lists, "changed first" and "changed most". The build includes both fields either way, so the choice only changes the order of the list.

`grep -n "ranked\|ONSET\|moved first" Unravis-Developer-Requirements.txt` returns lines 169, 192 and 289 (and nothing else).

## Evidence in the repo

| What | Where |
|---|---|
| Series answer shape, no ranked field | `internal/server/blackbox_series.go:166-189`, lines sorted by key `:612-624`, answer built `:733-737` |
| Points and width are cut after bucketing: `bbSeriesPointCount` | `internal/server/blackbox_series.go:452-466`; bucket floor is the recorder cadence `:489-491` |
| Counter rates inside one run | `internal/server/blackbox_series.go:552-565` |
| MCP door: `blackbox_get_series` input has `points` 1-120, `groups` 1-4, window at most 24 h; builds record ids `ID:line:key`, "cite one point as recordId@time" | `internal/mcp/blackbox.go:595-671`, tool text `:782-783` |
| MCP series calls the dashboard route, not the files | `internal/mcp/blackbox.go:579-586` |
| `ops_blackbox` is a separate path: child `unravis ops blackbox`, reads files through `clioffline` | `internal/mcp/ops.go:260-288`, `internal/clicore/cmdtree/ops_blackbox.go:481-573` |
| CLI door `unravis blackbox series` reads the MCP tool code | `internal/clicore/cmdtree/blackbox_reads.go:17,53-65` |
| Salt module passes `ops blackbox` args (`group`, `events`, `summary`) | `tools/salt/_modules/unravis.py:39-45,1086-1089`; 24 h window, 168 h with summary (`:40`) |
| Existing "what rose first" code: per-minute bins, a run of consecutive minutes above a reference, a missing minute breaks the run | `internal/investigate/hostlane.go:32-33,254-290` (3 busy minutes make an onset); `internal/investigate/facts.go:665-690` `findRun`; `internal/investigate/facts_parts.go:532-559` `metricOnset` (factor 2, run 5, min 5 samples: `thresholds.go:186-191`) |
| Existing order of suspects: result first, then earliest onset, then cost, then catalogue order | `internal/investigate/evaluate.go:127-151` |
| Wording rule: a correlation is never a cause | `internal/evidence/wording.go:129-150` ("(Correlation)"), file comment "never a cause" |
| `ROOT-CAUSE-SCENARIOS.md` is a document. Its "Gap ranking" ranks collector gaps by value and cost, not data. It states the goal "show WHEN and WHAT rose first" (line 5) | `docs/blackbox/ROOT-CAUSE-SCENARIOS.md:5,230` |
| No ranking over the Blackbox timeline exists as code. `grep -n "first" internal/timeline/timeline.go` finds only coverage checks (`:555-559`) | grep run 8 Dec |
| Contract rule: a new optional argument or description needs no bump; the contract is 9 | `docs/mcp/CHANGELOG.md:5`, `internal/mcp/contract.go:12` |
| Generated files that change with any tool text change | `internal/capdata/capabilities.json`, `internal/capdata/llms.txt`, `docs/llms.txt` (`internal/capabilities/drift_test.go:28-60`) |
| Parity route list | `internal/server/testdata/parity-routes.txt` |

The hub research note (`research/F-rollups-and-ranked-answers.md`) is snippet-level. The primary-source note is `research/F-rollups-and-ranked-answers-primary.md` (section 4): no vendor page gives an ordering rule or an accuracy figure; Dynatrace says plainly that time correlation alone is not sufficient.

## What is unavailable or unverified

- No live data for tuning. The starting thresholds (spec REQ-005) come from `internal/investigate` and are not checked on a real incident. A tuning step on real recordings is planned (packet P-08, W2).
- Whether a real incident window on UK-01 contains a clean baseline: UNVERIFIED. The 30 Nov 2026 09:30-10:30 Norfolk incident from the PDF section 7 is on a Live host that has no Blackbox (PDF section 3); it cannot be replayed.
- The exact PDF table pairing (above). UNVERIFIED.
- Whether MCP clients show `ranked` before the long `lines` array. The MCP answer is a Go map, so its keys come out in alphabetical order and cannot be placed first; the tool description tells the agent to read `ranked` before `lines`.

## Impact coverage

| Area | Effect |
|---|---|
| Actors | The RC Agent (reads the list first), an investigator using the CLI. No change for people who do not ask for it (opt-in, D-4). |
| States | No samples: `ranked` is an empty list with a reason, never a guess. Window shorter than the baseline rule: `ranked` empty with reason `window-too-short`. Recording gaps: a missing minute is a gap, never zero (REQ-003). |
| Permissions | Read-only. Same grants as the tools. No new identifiers: the list holds series keys and record ids only (the keys are the same text the lines already carry). |
| Integrations | Salt module `unravis.blackbox` passes the new flag. Code mode gets it from the same tool typings (generated from tool descriptions). |
| Regressions | Existing answers unchanged unless `rank` is asked (D-4). Size: at most 10 items in each of two lists (D-1 C), under 8 KB. The MCP frame budget is 256 KiB (`internal/mcp/result.go:23`). |
| Shared code | One package both code paths import (spec REQ-001): the series route runs in the dashboard process, `ops blackbox` runs in a child process through `clioffline`. Neither may hold its own copy. |
| Timing | Needs the per-minute fold of BL-1009 (packet P-03 of `bl-1009-fast-paths`) so that ranking never depends on `points` or `width`. |

## Open human decisions

See `decisions.md`: D-1 (order of the list), D-2 (what "normal" is), D-3 (which figures may appear), D-4 (opt-in or always on).
