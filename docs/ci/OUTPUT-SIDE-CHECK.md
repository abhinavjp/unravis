# Output-side check for the screen gate (design)

Status: design, 13 Dec. Not built. Written by the CI-speed thread after the reuse fix in this PR.

## The problem

The gate decides "which screens can this change have touched" from **file tables** (`gates/<slug>/deps.mjs`): a changed file maps to screen prefixes, and anything it cannot place means "all". Replaying the last 120 develop merges, 67 touched a mapped screen and **all 67 came out "all"** (`internal/clicore`, `internal/blackbox`, `capabilities`, `.github/workflows` and `web/public` are the top reasons). So the input side never narrows a Go or web change. It also has to be hand-maintained, and a wrong row is a silent hole.

## The idea

Ask the **built app** what each screen depends on, then check that, instead of guessing from source files.

For every captured state the gate already drives a real page against the real exe. Record, per state:

1. **Endpoints**: every HTTP request the page made (method, path, query shape) and a hash of each response body (after stripping the fields that are time or id dependent, using the same normaliser the picture check uses for text).
2. **Assets**: the content hash of every script, stylesheet, font and image the page loaded (these are the `web/dist` chunks, already content-hashed by the bundler).
3. **Page inputs**: the fixture and path (already recorded).

A state is **unchanged** when, run against the new exe with the same fixture and path, its endpoints return the same hashes and it loads the same asset hashes, and its (already proven) prototype side is unchanged. No source file table is consulted.

## How it saves time

Recording is free (the capture already loads the page). Checking is an HTTP refetch of each state's endpoints with no browser: about 10,000 states with about 8 requests each, many shared across states (the same `/api/...` call under the same fixture), so the distinct set is a few hundred to a few thousand calls, a minute or two, against 8,000 s for a full capture (screen11).

- A Go change that does not change any response, or a refactor, leaves every endpoint hash equal: **every screen reused**, no table needed.
- A change to one endpoint changes only the states that called it.
- A web change rebuilds `web/dist`; only chunks whose content hash changed matter, and a state is affected only when it loaded one of them. Shared chunks (the framework, the stylesheet) still invalidate everything that loaded them, which is the correct answer.

## What it must not do

- **Never reuse on an unknown.** A state whose request list could not be recorded (tooling error, page crash), or a response that cannot be replayed (a POST, a stream, a WebSocket, anything with side effects), makes that state *recapture*, not reuse.
- **Never reuse across a different fixture.** Responses under a fixture depend on the stub set the demo uses; the fixture hash is part of the key.
- **Do not trust timing.** Only content hashes count.
- **Rendering code that is not an asset or a response** (a CSS rule changed inside the same chunk) changes the chunk hash, so it is caught; a change in the browser, the fonts installed on the PC, or the gate's own capture code is not an output of the app and stays covered by the existing capture-code hash and tool-version recording.
- **Same attestation guarantee.** The attestation still names every state; reused ones carry `reused: true` plus the endpoint and asset hashes that justified it, so a reviewer can see why.

## Plan

1. Record endpoints and assets per state during capture (additive field `inputs` in the report; no behaviour change). Measure how many distinct calls there are and how stable the normalised hashes are across two runs of the same exe (this is the risk: if response bodies carry time or random ids the normaliser must remove them, and any residue shows up as false invalidation, not as a false reuse).
2. Add `--verify-outputs <baseline>`: refetch, compare, and build the reuse set from hashes. It runs before `affectedScreens`; a state is reused when **either** the file table proves it untouched **or** the output check does, and never when the output check says it changed.
3. Dry-run it against the last 120 develop merges on recorded baselines (replay, as done for the file tables) and report: states reused, states wrongly reused (must be 0 against a full run for the same pair), time.
4. Only then let the output check *replace* the file table for Go and web changes. Keep the file table as the fallback when the recording is missing.

## Open risks

- Responses that are stable per run but differ between machines (paths, host names). The demo fixture should already pin these; step 1 measures it.
- Endpoints reached only by a user action later in the path: the recording is per state (the whole page load after the last step), so it is covered.
- Soundness proof: for 20 historical changes, run the check and a full capture on the same pair and require that every state the check reused is byte-identical in the full run's structural result.
