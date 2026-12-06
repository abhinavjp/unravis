# OPS-R4b plan: typed MongoDB live read through the Keeper (2026-12-06)

Status: plan. Nothing built. Spec: `OPS-READER-SPEC.md` section 6 (revised after `OPS-R4-REVIEW-RESULT.md`). R4a (the Keeper refuses SYSTEM and session 0 except ping and status) is PR 739 and must be merged first. Owner decision (nachi, asleep, coordinator's recommendation taken 2026-12-06): typed reads only, MongoDB first, SQL later.

## Packets, in dependency order (each a small PR to develop, tests that fail without the change)

| Id | Packet | Depends | Review |
|---|---|---|---|
| R4b-1 | Policy store in the Keeper: a sealed file with a generation number; entries bind (saved-link id, fingerprint of host + username + authSource, database, collection, allowed typed operations). Read whole on every call and fail closed. Keeper operations `ops.mark`, `ops.unmark` (refuse SYSTEM, session 0 and a caller that is not elevated in an interactive session; audited) and `ops.marks` (list, for the person). A saved link that was rewritten no longer matches its fingerprint: reads as unmarked. | R4a | Opus (secret and policy handling) |
| R4b-2 | The seatless composite operation `ops.read` and its class (1 run, 1 waiter, not the audit budget): resolve the marked source, check, open the hosted repository, run ONE typed read (analyze, requests, activity, breakdown, coverage, stats, slowest, rollup), close. Caps inside the Keeper: limit 5000, answer 2 MiB, 60 s. Payload and record never returned; field names only when asked. The MCP field allow-list is applied before streaming; the URL query string is dropped. Added to `systemOps` (R4a) as the only secret-related operation SYSTEM may call. A hook `CallerCheck` runs first (R4b-3 fills it). | R4b-1 | Opus |
| R4b-3 | The caller check for `ops.read`: process SID = pipe SID = `S-1-5-18`; process handle held through the check (no PID-reuse window); image path equals the install path recorded in HKLM; hash equals the install manifest; Authenticode signer pin; `WinVerifyTrust` only after the SID check. Read-only login check (`bbmongo/privileges.go`) on every read or with a short cache. | R4b-2 | Opus; **unverified until nachi runs the elevated SYSTEM spike** (`go test -count=1 -v -run SYSTEM ./tools/ops-spike/...`) |
| R4b-4 | The Keeper log: `ops.read` fails closed (no audit line, no read); a log-only `reason` field (check number, image path, hash, policy generation); refusals folded; one request id in both logs (the ops-audit log and the Keeper log). | R4b-2 | Sonnet |
| R4b-5 | The reader side: `unravis ops audit --live --source ID` (typed, windowed, capped like the other verbs, answer marked untrusted where it carries text) and its parity twins (MCP tool, Code mode), plus `unravis sources mark-ai-readable` as the CLI twin of the mark (UI is a separate prototype-first item, OPS-UI). | R4b-2, R4b-4 | Sonnet + parity check |
| R4b-6 | Docs and Salt: `docs/ops` notes, the Salt module verb, `SALT-AGENT-REQUIREMENT.md` unchanged in meaning; a live check through Salt on BG-SRV-UK-01 (read-only; needs nachi). | R4b-5 | none |

## Rules for every packet
- The Keeper never takes query text and never returns a secret. A refusal answers a bare `refused`; the reason goes only to the Keeper log.
- Nothing is claimed verified on a real server until it has run there. Unverified today: the SYSTEM identity check from a Salt-launched process, a Keeper under its real virtual service account, a real MongoDB source through the Keeper, the Salt path.
- The marking UI ("AI-readable" on a source) needs the prototype pipeline first (owner UI rule); R4b has no UI.
- Footprint: the composite operation holds one run slot at most 60 s and one connection; numbers are measured in R4b-2 and stated in its PR.
