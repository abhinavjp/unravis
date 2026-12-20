#!/usr/bin/env bash
# CI vehicle only. Commits one collected tree to runs/<run>/<name>/ on the external2/evidence branch, so the pictures can be read with git
# from github.com. Each job writes its own folder; a push that loses a race fetches the new tip and commits again.
set -euo pipefail
src="$1"; name="$2"
repo="$RUNNER_TEMP/evidence-repo-$name"
rm -rf "$repo"; mkdir -p "$repo"; cd "$repo"
git init -q
git config user.name "github-actions[bot]"
git config user.email "41898282+github-actions[bot]@users.noreply.github.com"
git remote add origin "https://x-access-token:${GITHUB_TOKEN}@github.com/${GITHUB_REPOSITORY}.git"
for try in 1 2 3 4 5 6; do
  if git fetch -q --depth 1 origin external2/evidence 2>/dev/null; then git checkout -q -B ev FETCH_HEAD; else git checkout -q --orphan ev; git rm -rq --cached . 2>/dev/null || true; fi
  dest="runs/${GITHUB_RUN_ID}/$name"
  rm -rf "$dest"; mkdir -p "$dest"; cp -r "$src"/. "$dest"/
  git add "$dest"
  git commit -q -m "Evidence of run ${GITHUB_RUN_ID} ($name) at ${GITHUB_SHA}"
  if git push -q origin HEAD:external2/evidence; then echo "pushed $dest"; exit 0; fi
  sleep $((try * 7))
done
echo "could not push the evidence"; exit 1
