# Evidence report

Wraps EXISTING test outputs into one review page. It reads files; it never runs tests, builds or fetches anything.
Dependency-free Node 22 ESM.

```
node tools/factory/evidence/report.mjs --out <dir> \
  [--e2e <file|dir>]... [--e2e-root <dir>] [--uiaudit <dir>] [--matrix <file>] \
  [--sha <sha>] [--branch <name>] [--scope "<text>"] [--copy-shots] [--root R] [--generated-at <iso>]
```

| Option | Meaning |
| --- | --- |
| `--e2e` | Playwright JSON reporter file, or a folder searched recursively for `results*.json` (one per shard). Repeatable. |
| `--e2e-root` | Folder that attachment paths are relative to (the runner's `test-results`). Missing files are listed as "missing screenshot". |
| `--uiaudit` | `tools/uiaudit/report` (or `tools/uiaudit`): `REPORT.md`, `data/*.json`, `shots/*`. Four looks: desktop/phone x dark/light. |
| `--matrix` | JSON from `tools/factory/matrix`. Without it the area, backlog and linked-spec columns are left out and said so. |
| `--sha` | Defaults to `git rev-parse HEAD` in `--root`, else unknown. Branch, scope: unknown unless given. |
| `--copy-shots` | Copy screenshots into `<out>/shots/` so the folder can be moved. Without it the page links to the originals. |
| `--root` | Repo root for `docs/prototypes/registry.json`. Defaults to this checkout. |

Output: `<out>/index.html` (self-contained, no JS, works from `file://`) and `<out>/evidence.json`
(schema: `evidence.schema.json`, stable key order, identical across runs except `generatedAt`).

Exit codes: 0 when a report was written (a failing test is data), 2 on bad usage or an unreadable input (the message names the file).

## Screenshots of passing tests

Playwright only keeps screenshots of failures by default. For evidence of passing tests run the e2e suite with
`E2E_EVIDENCE=1` (`tools/e2e/playwright.config.ts` then sets `use.screenshot: 'on'`; unset it stays `'off'`):

```
cd tools/e2e && E2E_EVIDENCE=1 E2E_REPORT=report/results-shard1.json npx playwright test
node tools/factory/evidence/report.mjs --out /tmp/evidence --e2e tools/e2e/report --e2e-root tools/e2e/test-results --copy-shots
```

## Coverage gap

A screen in the inventory is flagged COVERAGE GAP when it has no e2e spec in the matrix, its linked specs are not in the results,
all linked specs failed or were skipped, or the uiaudit has no captured look for one of the four looks.

## Honesty rules

Unknown values are `null` and shown as "unknown". The "Not verified / unobservable" box lists what could not be seen
(no baseline images, no passing-test screenshots, missing files). Design fidelity only reports whether the attestation file exists,
and quotes a status field verbatim if the file has one.

Test: `node tools/factory/evidence/test-evidence.mjs`
