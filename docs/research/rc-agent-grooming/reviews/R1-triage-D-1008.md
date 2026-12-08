# R1 triage, group D-1008: BL-1008 (`.forge/bl-1008-service-state-recorder/`)

Fixer for BL-1008 only. Inputs read: BRIEF.md, SHARED-RULES.md, the three R1 reviews, the whole item folder. Files changed: `context.md`, `decisions.md`, `spec.md`, `plan.md`, `state.json` (stage advanced), packets P-01 to P-12 (all rewritten in place; P-05 renamed to `P-05-mcp-doors.md`) and the new `P-13-cli-door.md`. No other item's folder, BRIEF, SHARED-RULES or review file was touched.

Where a finding says "one in, one out": P-05 (9 files) was split into P-05 (MCP) and the new P-13 (CLI and schemas); P-02 (9 files) gave its Windows machine test to P-03. Packets stay at 8 hand-written files or fewer (P-07 and P-11 have 8).

| id | verdict | where | what changed or why rejected |
|---|---|---|---|
| ADV-01 | FIXED | spec.md REQ-013; P-06 (rewritten); plan.md overlaps | P-06 is data side only (type mapping, presence), no kinds-list edit, test files renamed `_data_`, runs after BL-1005 P-06 (lane C); coverage row follows BL-1005 D-2 A (`not-recorded` when absent). BL-1005 P-06 must drop its own code (MOVED to the BL-1005 fixer, see Open). |
| ADV-02 | MOVED | BL-1009 P-17; our side in P-05, P-13, P-06, P-07, P-10 | The packet in the finding is BL-1009's. Our side: every door packet regenerates the generated files it changes and lists them (incl. `unravis.d.ts`, the cmdtree goldens when they change), so none of ours goes red on its own. |
| ADV-06 | FIXED | plan.md "Merge lanes"; Depends on of P-01, P-02, P-04, P-05, P-06, P-07, P-09, P-11, P-13 | Lane places per SHARED-RULES R1 written into each packet; wave steps renumbered to 7 because lane D forces P-05, P-13, P-07 in a line and lane C forces P-06 before P-09. |
| ADV-07 | FIXED | P-10 (rewritten); spec.md REQ-017; plan.md | This item takes no contract number. P-10 writes `docs/mcp/contract-fragments/BL-1008-P-10.md`; eval 4 asserts `contract.go` and `CHANGELOG.md` are untouched; BL-1009 P-17 folds. |
| ADV-08 | FIXED | every packet Eval | Every created test is run with `-run '^(names)$' -v ... | grep -c '^--- PASS: '` and an exact count (P-01 9, P-02 10, P-03 3+1, P-04 6, P-05 5, P-06 3+1, P-07 3+3, P-08 4+2, P-13 8). |
| ADV-09 | FIXED | P-10, P-05, P-13, P-02, P-03 | `TestContract` replaced by `TestBL893ChangelogMatchesContract`; `TestReadFlagsMatchToolSchemas` moved to `./internal/clicore/cmdtree` (P-13); every existing test name in an eval was grepped in the tree and has its file:line. No `TestParityRoutes` is used (P-04 uses `TestBBRS3RoutesHaveParityEntry`). |
| ADV-10 | FIXED | P-11 | Test titles start `BL-1008-01:` so the `run-e2e.ps1` pattern `\b(id):` matches; the main eval uses `cd tools/e2e && npx playwright test specs/...`. |
| ADV-11 | FIXED | P-11 Eval 1 | Runs from `tools/e2e`; no `npx playwright test tools/e2e/specs`. |
| ADV-15 | FIXED | P-05, P-13, P-07 | `blackbox.series.json` (group enum, `serviceNotes`) and `blackbox.events.json` in P-13; `ops.blackbox.json` description in P-07; cmdtree goldens regenerated only if red, with the exact `UPDATE_GOLDEN=1` command. |
| ADV-16 | FIXED | spec.md REQ-017; P-10; decisions.md "Not decisions" | Bump removed: the changes are additive (`CHANGELOG.md:5`, `:49`). |
| ADV-18 | MOVED | BL-1005 P-06 `Depends on` | 1005's packet must name the real ids. Our side names them: BL-1008 P-06 is the data-side packet (lane C), the recorder group is P-02, readers P-04 and P-07. |
| ADV-19 | FIXED | P-02 Change 2; P-03; spec.md REQ-008a; plan.md limits | The listing rule is fixed (once at start, on "does not exist", every 30 minutes); P-03 only measures. The rights now include `SC_MANAGER_ENUMERATE_SERVICE` (the original text said connect only but also needed a listing for the `MSSQL$` and `Redis` prefixes): REQ-004 and the P-02 test corrected. |
| ADV-26 | FIXED | state.json | Advanced from `discover` to `prototype` (a prototype packet exists; `validate` passes). Spec and plan gates stay inside discover: the factory cannot record them under their own stages until prototype and clarify are passed, which needs the owner (see Open). |
| ADV-37 | FIXED | P-02 Eval 1 | Counted `-v` form. |
| CLU-13 | FIXED | spec.md REQ-022, REQ-026; P-01, P-02, P-03, P-04, P-05, P-07, P-08, P-13 | Owner-added names not found are written as `notFound` (max 8), shown by `config show` ("added, not found on this host"), the series answer `serviceNotes`, CLI, MCP, ops reader and the lane note. Evals `TestServicesOwnerAddedMissingNameIsListed`, `TestConfigSetServicesShowMarksMissing`. |
| CLU-14 | FIXED | spec.md REQ-023; P-01 Change 5, P-04, P-08 | Owner names, then per-process targets, then defaults by name; `leftOut` lists up to 16 names. Eval `TestServicesTruncationKeepsOwnerAddedNames` (12 SQL names plus 8 added). Worst-case sample size test raised to 4,096 bytes with the lists (`TestServicesSampleSizeCapWorstNotes`). |
| CLU-37 | FIXED | spec.md REQ-024; P-01 Change 4; P-08 | Removing an unknown name is refused with a sentence and changes nothing; a hand-edited bad `services` block is refused by `Validate` (`TestServicesSettingsBadBlockIsRefused`). The "recorder runs with last good settings" half is rejected as not ours: no such fallback exists for any key (`config.go:539-547` refuses the whole file; grep for last good found only disk rows); MOVED to new backlog line BL-1008d (plan.md). |
| CLU-38 | FIXED | spec.md REQ-025; P-02 | Verified `catalogue.go:128-133`: allowed values 5, 15, 30, 60, 300, 900, 3600 and a multiple of the sample interval; `TestServicesEveryBounds` pins 1, 7 and -5 refused, 60 accepted. |
| NEW-04 | FIXED | decisions.md | Each D has `Owner answer: ____ (date). Status: open.`; packets say "answered before merge, else build the recommendation and say so in the PR". |
| NEW-05 | FIXED | every packet | "Item folder `.forge/bl-1008-service-state-recorder/` (spec.md, decisions.md, context.md)" line; the rules a packet depends on are copied into Changes (state words and numbers, restart rules, cap order, safe-name pattern). |
| NEW-06 | FIXED | P-12 Change 0; plan.md live table | Step 0: needs a saved Blackbox named exactly `BG-SRV-UK-01`; check with `unravis blackbox status -o json`; else use the pulled copy's `--id` or ask the owner to save it. `<T>` defined. |
| NEW-07 | FIXED | decisions.md "Words used here" | Eight-line box (recorder, Blackbox, Windows service, AI agent / RC Agent, doors, rc.84 vs RC Agent, UK-01, BL-1011 round). The shared BRIEF.md box is the coordinator's (see Open). "the RC slot" removed from plan.md. |
| NEW-10 | FIXED | decisions.md D-5 | Rewritten as a plain question with what the agent sees under A and B and what is lost under B. |
| NEW-18 | FIXED | decisions.md intro | "Do not stop a builder from starting P-01; P-01 cannot be merged until D-1 to D-4 are answered; P-07 until D-5." |
| NEW-19 | REJECTED | plan.md | 1008 already used `W0 step n`. Only the step numbers changed (7 steps) because of the lane order. |
| NEW-22 | FIXED | plan.md "Names"; context.md; P-11 | One name on screen: "Windows services" (lane, check, picker), `services` as the data type; P-11 Eval 7 greps that "Service state" is not on screen. |
| NEW-31 | FIXED | P-04, P-05, P-07 | The six markers `PLANTED_BINARY_PATH`, `PLANTED_CMDLINE`, `PLANTED_ACCOUNT`, `PLANTED_SID`, `PLANTED_DISPLAY`, `PLANTED_DESCRIPTION` are copied into each packet that tests them. |
| NEW-37 | FIXED | plan.md; every packet header | "Run every Eval in Git Bash from the repository root; Windows-only lines say On Windows." |
| NEW-39 | FIXED | decisions.md D-1, D-4, D-5 | "What you lose if you say ..." added. |
| NEW-47 | FIXED | P-02, P-03, P-05, P-13, P-09 | P-02 and P-05 split (P-13 new; Windows test moved to P-03); P-09 lists the nine words with their numbers and gives the spec heading and path for section H. |
| NEW-48 | FIXED | P-11 Depends on | "Approved when `docs/prototypes/registry.json` lists the lane prototype as approved and `docs/prototypes/contracts/<id>.md` exists; if not, stop" (id UNVERIFIED until BL-1011 registers it). |

Also fixed while reading (no finding id): P-10 and P-11 named a What's new fragment as `.md`; the format is JSON in `docs/whatsnew/fragments/` and a backend-only change writes "no visible change" in the PR body. P-12 live-check file got a fixed name (`docs/blackbox/LIVE-CHECK-SERVICES.md`) so its scope check is decidable, and its evals now count FAIL and PASS rows and grep for secrets (ADV-22 pattern).

## Open for the owner

None new. D-1 to D-5 are unchanged in substance (plain wording only). No new decision file entry was needed.

## Open for the coordinator (not the owner)

1. SHARED-RULES R1 lane D reads "BL-1008 P-05 → BL-1008 P-07"; this item now runs P-05 → P-13 → P-07 (P-13 is new: the CLI half of the old P-05). Lane S also gains P-13 for `schemas/blackbox.series.json` (after P-04). Please add P-13 to the lane text.
2. BL-1005 P-06 (code and test files for the same `services` row) must be cut down as ADV-01 says; BL-1005 P-06 must name BL-1008 P-02, P-04 and P-07 as its recorder dependency (ADV-18).
3. `docs/ui/entrypoints.json` is a lane U file but P-02 (rc.84) only adds one `collectors` line, so P-02 waits for BL-1005 P-04 only, not for the rc.85 screen packets. Please confirm that reading of R1.
4. The shared "Words used here" box for BRIEF.md (NEW-07) is not written; BL-1008 has its own copy in `decisions.md`.
5. Factory state of BL-1008 stays at stage `prototype`; the spec and plan gates cannot be recorded under their own stages until the BL-1011 approval and the owner's decisions are done.
6. BACKLOG.md is not edited here; the proposed lines (BL-1008 fields, BL-1008a to BL-1008d) are in `plan.md`.

## Final packet count

BL-1008: 13 packets (was 12): P-01 to P-12 plus the new P-13 (CLI door and schema files).
