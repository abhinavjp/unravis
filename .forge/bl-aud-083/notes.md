# BL-AUD-083: servers copy progress prototype coverage

## Goal
The approved prototype `web/prototype/servers-copy-progress-PROTOTYPE.html` (copy progress, Servers step 6) was 74% present in rc.90 (20/27).
Build what it shows on real data, or list each omission for nachi. Done when its `docs/requirements/screens.json` minPct is at least 95
or each remaining string is a cited deviation. The screen had no entry in screens.json at all.

## Current behaviour (read from code)
- Step 6 is `web/src/components/servers/PullStep.svelte` (+ `CopyProgress.svelte`, `CopyStatus.svelte`, `CopySource.svelte`), words in
  `web/src/lib/copy/serversCopy.ts`. It follows the later integrated prototype `servers-wizard-copy-progress-PROTOTYPE.html`
  (contract `docs/prototypes/contracts/servers-wizard.md`: "v5 wizard plus the approved copy-progress steps 6 and 7").
- Baseline measured on external2/integration 348b4f8d (scratch build of cmd/audit-explorer): 74% 20/27. Missing:
  1. "No data for 48 s. Still waiting." (quiet status line)
  2. "Nothing received for 3 minutes. It may be stuck." (stuck status line)
  3. "Copying stopped. Files already copied are kept." (stopped status line)
  4. "Estimating time" (ETA chip before a speed is known)
  5. "Files come through a slow connection ..." (help "?" beside the slow note)
  6. "Continue copying" (button on a stopped copy)
  7. "Files already copied are kept. Only the unfinished file starts again." (help "?" beside the resume button when stuck)

## Decision per string
- 4, 5, 7: additive, no conflict with the wizard prototype: build them.
- 1, 2, 3, 6: the same state has other approved wording in the integrated wizard prototype, which the build follows
  ("Still waiting for data", "Copy may be stuck", "Stopped", "Resume the copy"; BL-734 was live-verified with "Resume the copy").
  Building both would give one action two names. Not built; listed for nachi (no drift record written in his name).

## Acceptance
- Running copy with no measured speed yet shows the chip "Estimating time"; with a speed it shows "about N min left"; a stopped or
  finished copy shows neither.
- Slow state: "?" beside "Slow link. Waiting keeps your progress." opens the slow-connection help.
- Stuck state: "?" beside "Resume the copy" opens the resume help.
- Failure states: no ETA chip on stopped/finished copies; help closed by default; keyboard reachable (plain buttons).

## Reuse map
- `web/src/lib/servers.ts` `etaText`: reused; new `etaChipText` wraps it with the "Estimating time" fallback (one place for the rule).
- `web/src/components/servers/HelpTip.svelte`: reused for both "?" helps (same widget as step 1).
- `web/src/components/servers/CopyProgress.svelte` metrics chips: reused, gets a `running` prop.
- `tools/e2e/specs/servers-skip-copied.spec.ts`: its page.route fake transport pattern is reused for the new spec.

## Surfaces
- CLI / MCP / Code mode: not applicable: wording and help on an existing screen; the copy job state these read from is already
  exposed (`unravis servers pull-status --id ID --job JOB`, op `servers.pull.status`). No new capability.
- Help docs / What's New: a fragment for the help "?" and the Estimating time chip.
