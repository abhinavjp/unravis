#!/usr/bin/env bash
# Blackbox expectations check (docs/blackbox/COLLECTION-EXPECTATIONS.md). It prints "skipped (no relevant change)" when nothing it watches changed.
# A rule failure (exit 1) fails the hook; "could not run" (exit 2) is only a warning, like the other advisory helpers.
node tools/ci/check-blackbox-expectations.mjs --base origin/develop --head HEAD
rc=$?
if [ "$rc" -eq 1 ]; then exit 1; fi
if [ "$rc" -ne 0 ]; then printf "blackbox-expectations: warning: could not run (exit %s)\n" "$rc" >&2; fi
exit 0
