# Fidelity gate: the four limits (LIM-2, 5, 6, 7) and a 15-minute full run

Design memo, 6 Dec 2026. Read-only study of `tools/prototypes/gate/*`, `gates/blackbox-status/*`, PIPELINE step 13, the incremental work in `D:\Scratch\bb-inc`, and the full run `D:\Scratch\gate-out\run31` (7,270 states). Figures marked **(m)** are measured from run31; **(e)** are estimates nobody has run yet.

## 1. The four limits

First fact **(m)**: in run31 the built side reached the end of its path in every state of all four limits (no "built path" failure). The limits do not mean "the app could not be driven". They mean "the comparison says nothing", and every FAIL in them was turned into INFO. Three of the four are product truths, not stub gaps. A stub that answers twice (or a stateful fake recorder) is the right tool for LIM-3 and LIM-4, not for these four.

| Limit (states) | Why it cannot be compared today | Cheapest sound way | Files |
|---|---|---|---|
| **LIM-2** (382: another server with Redis/MongoDB problem 234, or "many problems" 148) | A remote Blackbox sends no Redis/MongoDB facts (approved DEV-7). But disk, stopped recorder and SQL "denied" **are** sent, and `shape()` in built-fixtures already serves them for `who=other`. The limit is too wide. | Drop the `data !== 'real'` half and run `--fixture who=other` (exactly 562 states, the 2-minute slice). Count the FAILs DEV-7/12/13 do not cover. Leftovers get a new or wider DEV for nachi to rule (DEV-12 is unapproved, so widening it is his call). For other/redis and other/mongo add a proof: the built snapshot equals the other/real/none snapshot at the same path (same structure, noise-equal pixels). Only a path through a prototype-only control (a Redis "Refused" card) keeps a narrow, observed limit. | `gates/blackbox-status/deviations.mjs`, `gate/capture.mjs` (equivalence check) |
| **LIM-5** (51: ticking "Text of the heaviest queries") | The UI disables the box and the server refuses the change (`internal/server/blackbox_record.go` ~243) until a security review clears it (DEV-8). | **No tooling.** A stub that answers past the refusal would test a path the app does not ship, behind a security gate. Two honest options for nachi: update the prototype to show the lock, or keep the 51 states prototype-only until the review. Make the limit **observed**: it applies only while the built click really fails on a disabled box, so it retires itself the day the box is enabled. | `gate/deviations.mjs`, `gate/capture.mjs`, `deviations.mjs` |
| **LIM-6** (180: whole-connection form from the SQL "No access" card) | The prototype pre-fills sql01 / blackbox_reader. The app cannot read them (the recorder keeps them in a locked file), so the form starts empty and "Replaced what you typed with Billing server." never appears. | **The one real tooling fix.** A built-side prelude: after "Change the whole connection", type Server name = sql01 and User name = blackbox_reader (what a person would type), then follow the prototype's steps. The built copy has the same "replaced" sentence (`blackboxConnectionCopy.ts`), so the later states line up. The empty-versus-prefilled form becomes a DEV on the first form state only. Record `prelude: [...]` on each state in report.json so a reader sees the path was assisted. `aliasStep` can only replace a step, so the driver needs an insert. A product fix (the recorder reports its login) needs an agent change: deferred backlog, owner go needed. | `gate/driver.mjs`, `gate/deviations.mjs`, `gates/blackbox-status/index.mjs` or `deviations.mjs` |
| **LIM-7** (36: "Copy a note for the server admin" on another server, real data) | The built app does not call SQL "off" on another server a problem (DEV-7, DEV-12), so the button is not there. | Not a packet. Once LIM-2 is narrowed, other/many (SQL "denied") shows the note on another server, so the note is compared there. LIM-7 becomes an observed limit (built misses exactly that button) with a coverage link: the gate checks that some PASS other-server state contains the note. Whether the prototype should drop the button is nachi's call. | `deviations.mjs` (after LIM-2) |

General rule for all limits: each LIM gets an `observed(builtResult)` test. A limit that is predicted but not observed is a FAIL ("stale limit"). This stops a limit from hiding a state that has become reachable.

## 2. Full gate in 15 minutes

Run31 **(m)**: wall 30.7 min. Lane-seconds: enumerate 58, prototype 2,582, built 24,470, diff 1,578 (sum 28,688, so 1,510 s wall on 19 lanes; the other ~330 s are phase barriers, sheets and report writing). Built is 3.37 lane-s per capture. 4,114 base states (dark 1440) plus 1,052 states in each of the three other theme/width pairs.

Budget: 900 s wall. Out of that, enumerate + prototype + diff + overhead is about 1.6 + 2.3 + 1.4 + 1.5 = ~7 min cold, so built capture must fit in ~8 min = ~9,100 lane-s on 19 lanes (−63%).

| # | Lever | Saving (lane-s, wall at 19 lanes) | Risk | Validation |
|---|---|---|---|---|
| 0 | **Stage timers per built capture** (context, routes, goto, open, tour, each step and settle, read, shot) | none, but it turns every (e) below into (m) | none | 562-state slice, timing table in report |
| 1 | **Variant sharing**: one replay per state that needs variants, then switch theme (data-theme flips without reload, `theme.svelte.ts`) and width in place, shot per variant. Keeps planCaptures exactly. | 3,156 replays become 1,052 + 2,104 in-place shots of ~0.5 s: about −6,000 (−5.3 min) **(e)** | width change may differ from a fresh load (`BlackboxCharts` uses matchMedia); the prototype's theme button may reset its path state | full run once: all 1,052 × 3 in-place variants against fresh replays, same structure and noise-equal pair, else that screenId falls back to fresh replays. Then a 3% sample (at least 1 per screenId) every run. |
| 2 | **Fixed waits out**: tour check (up to 1.5 s on "Open status: web", ~7,180 times), `waitForTimeout(150)` on many step names, aria-busy and "Reading what…" timeouts. Seed `unravis.bbCharts.<itemId>` tourSeen in `setupBuilt`; wait on a pending-request counter kept by the stub routes plus two frames. | 15–35% of built **(e)**, so −2 to −6 min | a too-early shot | slice before and after: identical statuses and structural signatures, noise rate not higher |
| 3 | **Leaf replay**: one replay per leaf, capturing every enumerated state on its path | loads 4,114 → 3,265, steps 21,565 → 17,671 **(m)**: about −20% of base built, −2.5 min **(e)** | only sound if reading a screen (`inspect`, mouse move to 0,0, shot) has no side effect | sample of intermediate states against standalone replays: same structure, noise-equal |
| 4 | **Reuse context and routes per lane** with a resettable stub (configureBuilt returns `reset()`; storage cleared) | −0.2 to −0.4 s per replay **(e)**, ~−1 min | state leaking between replays | API transcript (digest of every stubbed answer) equal to a fresh-context replay on 50 states |
| 5 | **Prototype + enumerate cache** (bb-inc `cache.mjs`, keyed by prototype bytes and gate code, so legal in a full run) | −3.3 min when the prototype is unchanged (m: 58 + 2,582 lane-s) | wrong key | already tested in bb-inc; merge and re-run its tests |
| 6 | **More lanes / one exe per worker** (19 now = CPUs/3) | 10–25% **(e)** | more noise, socket errors | slice at 19, 24, 28 lanes: wall, tooling errors, noise rate |
| 7 | **Capture noise down**: Chromium flags (no GPU raster, sRGB, no LCD text, fixed hinting) | no time, but byte-equal pictures make "unchanged" provable by hash and lift cache hits | none | same slice twice: share of differing built hashes (20% today **(m)**) |
| 8 | Skip pair-making and pixel count when both image hashes were seen before | part of ~83 s wall | none | unit test |
| — | ~~Pixels only when structure differs~~ | rejected | same structure is exactly where pixels catch colour and spacing | — |
| — | Changed-file reuse (bb-inc incremental) | partial runs only, not the full run | covered by its soundness rule | already built |

Arithmetic **(e)**: built 24,470 − 6,000 (L1) − 2,800 (L3) = 15,670; −25% (L2) = 11,750; −8% (L4) = 10,800 lane-s = 9.5 min on 19 lanes. Cold total ≈ 9.5 + 7 = 16.5 min: **not enough on 19 lanes**. With 24 lanes (L6) 7.5 + 6 = 13.5 min; with the prototype cache warm about 10 min. So the 15-minute full run needs L1, L2, L3 and either L6 or a warm prototype cache; if L2 measures low, L6 is required. Partial gate: incremental reuse plus the same levers, a one-card change recaptures 600–1,500 states, which is 1–3 min **(e)**, inside 5.

## 3. Review layer

**Deterministic, every state, never by AI:** structural diff (headings, controls, folds, fields, text, container type, element styles); DEV pattern and alias matching; consistency rules R1–R3 on every built state, never downgraded; pixel score; noise carry-over (`noiseLimits` delta 24, fraction 0.0002, from bb-inc); image hash check (`verifyImages`); coverage validity; LIM observation. Any FAIL blocks; no AI verdict can clear a FAIL or approve a DEV (owner only).

**Lookup order before any read** (the noise means a raw pair-hash cache would miss ~20%, about 1,450 needless reads per run): (1) verdict for `verdictKey` with the same pairHash and builtHash; (2) exact hash match in the read cache; (3) noise-equal to a cached pair with the same structure and diff shape (`carryVerdicts`); only then (4) an AI read.

**AI reader**, only for pairs left after the lookup and inside the read scope (sheet representatives, DEV states, delta states):
- Tier A, Haiku 5.5: built now against the last accepted built of the same state. "Any difference a person would notice? List it." If none and the structure is the same, the old verdict carries as `carried: ai-same`.
- Tier B, Sonnet 5.5: prototype against built, with the structural diff and the notes of the DEVs that apply. Answers JSON `{verdict: ai-matches | differs | unsure, what, where}`. Send the two pictures cropped to the dialog, not the 2,880 px pair, so text is not shrunk.
- `differs` or `unsure` goes to `delta.html` for a person. Nothing is read twice: the read is stored under `.fidelity-cache/<slug>/reads/<key>.json`, key = sha256(prompt version, model id, protoHash, builtHash or noise class, structural signature, diffShape, hash of applicable DEV notes).
- Verdicts are written as their own type (`ai-matches`, `ai-same`) with `by`, `model`, `promptHash`, `readKey`, `pairHash`, `builtHash`, the same way the honest-scope rule writes `structural` and not `matches`. Whether readiness accepts AI types is nachi's decision (a flag like `reviewScopeApproved`).
- Cost per pair **(e)**: two crops of up to 1,440 × 900 ≈ 1,700 image tokens each (w×h/750), plus ~1,500 text, about 5k in and 300 out. At list rates (Sonnet 5.5 $2/$10, Haiku 5.5 $0.10/$0.50 per M tokens) that is about 1.3 cents (Sonnet) or 0.07 cents (Haiku) per pair. Through the hub or `claude -p` it costs quota, not dollars. Reads run alongside capture, so they add almost no wall time.

## 4. Not verified

No gate was run for this memo. Still unknown: per-stage built timings (lever 0 measures them); whether the tour opens on every fresh context; whether width switching in place matches a fresh load; whether `inspect` has side effects; whether the Chromium flags remove the noise; how much CPU headroom 24–28 lanes have. The LIM-2 leftover FAIL count needs the 562-state run. The LIM-6 prelude assumes the built "replaced" sentence fires after typed text, as the copy file suggests.

## 5. Work list

| # | Packet | Files | Test | Size | Needs |
|---|---|---|---|---|---|
| P1 | Stage timers per built capture | gate/capture.mjs, driver.mjs, fidelity-gate.mjs | unit: timing sums; slice run prints the table | S | — |
| P2 | API transcript digest per replay | gates/blackbox-status/built-fixtures.mjs, gate/capture.mjs | same fixture twice gives the same digest | S | — |
| P3 | Noise flags + noise probe script | gate/runtime.mjs, new gate/noise-probe.mjs | slice twice: differing-hash share reported | S | — |
| P4 | Observed limits (`observed()`, "stale limit" FAIL); LIM-5 observed | gate/deviations.mjs, gate/capture.mjs, gates/.../deviations.mjs | unit: predicted-not-observed fails | S | — |
| P5 | Merge bb-inc prototype cache + incremental | gate/cache.mjs, incremental.mjs, gates/.../deps.mjs, fidelity-gate.mjs | bb-inc tests | M | — |
| P6 | Event waits, tour seeding | gates/blackbox-status/index.mjs, built-fixtures.mjs | slice: same statuses and signatures | M | P1, P2 |
| P7 | Context and route reuse with stub reset | built-fixtures.mjs, gate/capture.mjs | 50 states: transcript and structure equal to fresh | M | P2 |
| P8 | Variant sharing + soundness sample | gate/capture.mjs, fidelity-gate.mjs, gates/.../index.mjs | full 1,052×3 check once, then sample | M | P3, P7 |
| P9 | Leaf replay | gate/capture.mjs, driver.mjs | intermediate vs standalone sample | M | P7 |
| P10 | Lanes and one exe per worker | fidelity-gate.mjs, runtime.mjs, capture.mjs | 19/24/28 matrix on the slice | S | P1 |
| P11 | LIM-2 narrowed + other-server equivalence proof | gates/.../deviations.mjs, gate/capture.mjs | `--fixture who=other` run, leftover FAILs listed for nachi | M | P4 |
| P12 | LIM-7 coverage link | gates/.../deviations.mjs | note state on other/many is PASS | S | P11 |
| P13 | LIM-6 built-side prelude + DEV for the empty form | gate/driver.mjs, gate/deviations.mjs, gates/.../deviations.mjs | unit: insert; slice: 180 states compared, no MISSING | M | P4 |
| P14 | AI read queue, prompt, verdict types | new gate/reads.mjs, verdicts.mjs, report.mjs, fidelity-gate.mjs | unit: lookup order, key, never clears a FAIL | L | P3, P5 |
| P15 | Read-cache store and prune | gate/reads.mjs (cache part) | unit: prunes only its own folder, verifies hashes | S | P14 |
| P16 | Full-run benchmark, PIPELINE.md update | docs/prototypes/PIPELINE.md | full run ≤ 15 min | S | all |

Opus review: **P15 only** (it deletes files, and its cache can make a state look already read). Everything else can go to Sonnet; P1–P4, P10 and P12 are small enough for Haiku. No packet works around the LIM-5 refusal.
