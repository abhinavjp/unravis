# Leaving GitHub Actions: Home Stretch runs CI and CD

Owner direction, 25 December 2026 (cmsg_01VVUHoHEyyvssnDwyqE3iAcWzECYerNLznj97wJrKuaCN). GitHub stays for source control,
pull requests and collaboration. Factory orchestrates, Home Stretch executes. Zero additional spending, permanently. Home
Stretch must move from the owner's PC to other infrastructure without redesign. The repository will become private later.
Infrastructure work must not displace urgent fixes, Blackbox collectors, charts or releases.

## Cost today

The repository is public and every workflow uses a standard GitHub-hosted runner, which GitHub does not charge for in public
repositories ([billing](https://docs.github.com/en/billing/concepts/product-billing/github-actions)). `tools/ci/check-actions-frozen.mjs`
(fast gate, `ci-tools`) keeps it that way: no new workflow, no new trigger, no other runner. This stops being true the day the
repository becomes private.

## Before the repository can become private

| What breaks | Why | Needed first | Backlog |
|---|---|---|---|
| Update check and download in installed copies | They read `github.com/.../releases` and the `feed-mirror` branch without signing in (`internal/update/fetch.go`, `download.go`) | A free public place for signed releases and feed, and one release on the old address that points installed copies to it | BL-1372 |
| Required checks on `develop` and `master` | GitHub Free has no [protected branches](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-protected-branches/about-protected-branches) in private repositories | Home Stretch is the only merger and refuses a red or missing gate | BL-1373 |
| Release signing | `release.yml` attests the build and `Sign-Release.ps1` refuses without it; [private attestations need Enterprise Cloud](https://docs.github.com/actions/security-for-github-actions/using-artifact-attestations/using-artifact-attestations-to-establish-provenance-for-builds) | A provenance proof Home Stretch makes and signing checks, not weaker than today | BL-1371 |
| Clean-machine release check | `verify-release.yml` uses a new GitHub Windows machine; `blackbox-reliability.yml` refuses to run outside one | A disposable Windows machine at no cost (to be found; not solved) | BL-1371 |
| Free minutes | Private repositories have a small monthly allowance; Windows jobs use it up fast | Workflows retired before the change, or no payment method on the account so GitHub blocks instead of charging | BL-1370, BL-1374 |

## Home Stretch today (read on the owner's PC, 25 December 2026)

`unravis-ci serve` runs from `D:\Projects\unravis-ci-live` as the owner's Windows user, started by a Startup shortcut. It has
no `--post-required`, so it shadows GitHub and nothing requires its result. Cutover needs 20 agreeing pull requests in a row
(`docs/ci/CUTOVER.md`, G1); it is at 0.

- Last 40 compared: 27 agree, 12 disagree (all local fail, GitHub pass), 1 local only, 36 GitHub only. Disagreements: 3 Shutdown
  RPC tests (BL-303), 3 new against the Linux baseline, 2 Salt self-test, 2 Windows shard 2/4 (real error not captured),
  1 CRLF check, 1 lint timeout.
- Slow: the same commit took 58 minutes against about 11 on GitHub. `ci-tools` alone takes up to 26 minutes. Seen with it:
  Defender scanning (suspected, not proven), two other sessions' pre-push runs on the same PC.
- One PC only. `unravis-ci.exe`, `homestretch.exe` and `deployed.sha` name three different commits.

## Order of work

1. BL-1370: make the local gate fast and agreeing, then follow `docs/ci/CUTOVER.md` phase 1. Remove no GitHub trigger before.
2. BL-1374: scheduled jobs (nightly e2e and fuzz, release scope, supply chain, UI audit, mutants, feed mirror) run and are
   seen to pass in Home Stretch, then lose their GitHub trigger one at a time. The runner reads `on.schedule` from the same
   file, so it needs its own schedule setting before a trigger is removed.
3. BL-1371, BL-1372, BL-1373: the private-repository blockers.
4. BL-1375: move Home Stretch to another host (`docs/ci/SECOND-MACHINE.md` is the start). No paid host.

The one exception (owner, cmsg_01VVUHoHEyyvssnDwyqE3iAcPhULQ5B2RcCzD7xPEugeBP): a small GitHub check for Dependabot's pull requests only stays.

## Disk pressure

The agent reads the cleanup job's state file (`unravis-ci serve --storage-state`, by default
`%LOCALAPPDATA%\Unravis\maint\storage-state.json`). A fresh file with `admitHeavy: false` holds new runs; a failed or
ineffective cleanup is logged. A missing file or one older than 20 minutes is logged as stale and holds nothing, so only the
agent's own 10 GB floor applies then.

Memory (the free limit shrinks on a small PC): on Windows the agent also holds new runs while less than 8 GB is free or more than 88% of the commit limit is in
use, and takes work again at 10 GB and 85%. Runs already going are not touched.

## Monitoring gap

Independent liveness belongs to the Factory work. The merged `factory-liveness.yml` is a GitHub workflow: free while the
repository is public, late and sometimes skipped on GitHub's schedule. With one PC and no second host, nothing independent
reports promptly that the PC is off.
