# Checks that read the pull request text

`tools/ci/pr-text.mjs` runs every check that reads a pull request's title or description and lists all problems at once:
backlog id, What's new note, reuse map (R5), parity, fidelity attestation, and the owner citation for approved prototypes and contracts.

- **Before opening a pull request:** `node tools/ci/pr-text.mjs --base origin/develop --outline` prints which sections this change needs. A `Matrix: unchanged, <reason>` line in a commit message answers R3 there; the description needs the same line.
  `tools/ci/prepush.sh` prints the same.
- **With a draft:** `node tools/ci/pr-text.mjs --base origin/develop --title "<title>" --pr-body-file <file>` gives the answer CI will give.
- **After a red gate for the text:** edit the description, then re-run the failed job. The `ci-tools` job reads the text as it is at that
  moment, so no commit is needed. (GitHub keeps the old text in the event of a run; before 23 Dec 2026 a re-run failed again.)
  Home Stretch needs no click: when every step that failed reads the text and the pull request is still open, the edit queues the commit again (BL-1370).

## Why

Measured over the pull requests of 16 to 23 Dec 2026 (UTC): 98 red fast gates, of which 44 failed in this step. 26 of them failed on nothing
but a missing backlog id, reuse map, parity answer or owner citation. The middle one took 27 minutes to be green again. Three causes, each removed here:

| Cause | Fix |
|---|---|
| The checks ran one after another and stopped at the first problem. | All run, all are listed. |
| The template had no "Reuse map" section, the most frequent gap. | The template has it; `test-pr-text.mjs` fails if a section goes missing. |
| Nothing said before the push what the text needs, and a re-run read the old text. | The outline in the pre-push run; the live text in CI. |

## A red develop comes first

`tools/ci/develop-health.mjs` runs in the same job. When full CI on develop has failed at least 3 runs in a row over at least 2 hours, a pull
request does not merge until develop is green again, unless its description says why it goes in:

```
Develop-red: <what it repairs, or why it cannot wait>
```

Re-run the job after develop is green; no commit is needed. Shorter breaks only warn. Replayed over 16 to 23 Dec 2026 (12 red periods), the
rule blocks once: 20 Dec 10:27 to 21 Dec 07:41 UTC, when 19 pull requests merged on top of one unrepaired cause.
