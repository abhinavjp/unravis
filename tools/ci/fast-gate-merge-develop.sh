#!/usr/bin/env bash
# Fast gate, manual runs only: check out the same merge commit a pull request would have (first parent = the develop tip).
# Every job of .github/workflows/fast-gate.yml that reads `HEAD^1` runs this first (the step is skipped for pull_request and push events).
#
# A pull request is checked as its merge commit with develop (first parent = the develop tip; every HEAD^1 in the gate relies on it).
# A manual run (the fallback, `unravis-ci fallback <pr>`) checks out the branch alone, where HEAD^1 would be an older commit of
# the same branch and the scope would be wrong. So the manual run builds the same merge commit here and fails if there is none.
set -euo pipefail
branch_sha="$(git rev-parse HEAD)"
# The merge needs the history of both sides; a shallow checkout (GitHub) is completed first, a full clone (the local runner) is not.
if [ "$(git rev-parse --is-shallow-repository)" = "true" ]; then git fetch --no-tags --unshallow origin; fi
git fetch --no-tags origin "+refs/heads/develop:refs/remotes/origin/develop"
if git merge-base --is-ancestor "$branch_sha" origin/develop; then
  echo "::error::This branch has nothing that develop does not have, so there is nothing to check. Run the workflow on the branch of the pull request."
  exit 1
fi
git checkout --quiet --detach origin/develop
if ! git -c user.name=fast-gate -c user.email=fast-gate@localhost merge --no-ff --no-edit "$branch_sha"; then
  echo "::error::The branch does not merge into develop without conflicts (the pull request could not be merged either). Merge develop into the branch and run again."
  exit 1
fi
echo "Checked ${branch_sha} merged into develop $(git rev-parse --short HEAD^1)."
