#!/usr/bin/env bash
# The gate every thread runs BEFORE `git push` (docs/ci/THREAD-GATE.md). It repeats what the fast gate (.github/workflows/fast-gate.yml,
# required check `fast-build`) and its advisory lint job will say, plus a Windows scan, so a red run on GitHub is no surprise.
#   bash tools/ci/prepush.sh [--base origin/develop] [--no-fetch] [--skip-tests] [--skip-web]
# Works in Git Bash on Windows and in a Linux container. Run it from anywhere inside the clone. Exit 0 = safe to push, 1 = fix first.
# Judges the committed HEAD for the diff-based steps (gofmt, windows-risk, scope); vet, tests and lint run on your working tree, so
# commit first and keep it clean. It writes to a temp dir, except `go mod tidy` (step 10), which rewrites go.mod/go.sum when they
# are untidy. It never runs `npm run build` (that rewrites the generated web folders, which must not be in a pull request).
# Every step prints a start line and a result line (ok, FAILED or SKIPPED with the reason) and the run ends with a summary of all of
# them, so a run that stopped early cannot look like one that passed (helpers in tools/ci/prepush-lib.sh). Step 8 and the desktop
# packages in step 9 take the machine-wide desktop-first-instance lock: it reports the holder every 30 s and fails after 45 minutes
# (PREPUSH_LOCK_WAIT_SECS, PREPUSH_LOCK_PROGRESS_SECS; docs/ci/THREAD-GATE.md).
set -uo pipefail

if [[ " $* " == *" --scoped "* ]] && [ "${PREPUSH_SCOPED_CHILD:-}" != "$PPID" ]; then
  command -v timeout >/dev/null 2>&1 || { echo "prepush: scoped run requires timeout" >&2; exit 2; }
  scoped_limit="${PREPUSH_SCOPED_LIMIT_SECS:-295}"
  if [[ ! "$scoped_limit" =~ ^[1-9][0-9]{0,2}$ ]] || [ "$scoped_limit" -gt 295 ]; then
    echo "prepush: PREPUSH_SCOPED_LIMIT_SECS must be between 1 and 295" >&2; exit 2
  fi
  # exec makes timeout's PID the parent of the inner bash, binding the marker to this invocation.
  export PREPUSH_SCOPED_CHILD="$$"
  exec timeout -k 3s "${scoped_limit}s" bash "$0" "$@"
fi
base="origin/develop"; fetch=1; tests=1; web=1; PP_SCOPE=full
[[ " $* " == *" --scoped "* ]] && PP_SCOPE=scoped
PP_RUN_START="$SECONDS"; PP_RUN_ID="$$-$RANDOM-$RANDOM"
PP_STARTED_AT="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
pp_script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)" || exit 2
# shellcheck source=tools/ci/prepush-lib.sh
. "$pp_script_dir/prepush-lib.sh"
tmp=""; finished=0
cleanup() {
  [ -n "${watch_pid:-}" ] && kill "$watch_pid" 2>/dev/null
  # The timeout's hard kill may arrive while a leaked log writer keeps a pipe open.
  if [ "$PP_SCOPE" = scoped ] && [ "$PP_FINAL_WRITTEN" = 0 ]; then pp_write_result ended-early; fi
  pp_close_log
  if [ "$PP_SCOPE" != scoped ] && [ "$PP_FINAL_WRITTEN" = 0 ]; then pp_write_result ended-early; fi
  if [ "$finished" = 0 ]; then printf '\nprepush: ENDED EARLY, this run is NOT a pass.\n'; pp_summary; fi
  [ -z "$PP_RESULT_PATH" ] || printf 'prepush: gate result: %s\n' "$PP_RESULT_PATH"
  [ -z "$tmp" ] || rm -rf "$tmp"
}
trap cleanup EXIT; trap 'exit 130' INT; trap 'exit 143' TERM
if ! root="$(git rev-parse --show-toplevel)" || ! cd -- "$root"; then
  # The invocation can be outside a checkout. Leave evidence in the script's checkout.
  cd -- "$pp_script_dir/../.." && pp_result_init
  exit 2
fi
pp_result_init

while [ $# -gt 0 ]; do
  case "$1" in
    --base) [ $# -ge 2 ] || { echo "--base needs a value" >&2; exit 2; }; base="$2"; shift ;;
    --no-fetch) fetch=0 ;;
    --scoped) ;;
    --skip-tests) tests=0 ;;
    --skip-web) web=0 ;;
    *) echo "unknown option: $1" >&2; exit 2 ;;
  esac
  shift
done

pp_project_tmp
pp_temp_dir
tmp="$(mktemp -d)" && [ -d "$tmp" ] || { tmp=""; echo "prepush: cannot make a temporary folder (TMPDIR is '${TMPDIR:-}'), so nothing was checked" >&2; exit 2; }
fails=(); warns=()
fail() { fails+=("$1"); printf 'FAIL: %s\n' "$1"; }
warn() { warns+=("$1"); printf 'WARN: %s\n' "$1"; }
# finish [ok-text [sync]]: finalize the result, optionally sync, then print the summary and exit.
finish() {
  if pp_write_result final; then PP_FINAL_WRITTEN=1; fi

  # Sync records the prepush and completeness results on the linked work item. It cannot change the verdict.
  if [ "${2:-}" = sync ] && command -v node >/dev/null 2>&1; then
    local pp_result=pass
    [ "${#fails[@]}" -eq 0 ] || pp_result=fail
    node tools/factory/sync.mjs --prepush "$pp_result" --completeness --base "$base" --commit 2>&1 | sed "s/^/  /" || true
  fi

  finished=1
  printf '\n========================================\n'
  pp_summary
  printf '\n'
  local w f
  for w in "${warns[@]+"${warns[@]}"}"; do printf 'WARN  %s\n' "$w"; done
  if [ "${#fails[@]}" -gt 0 ]; then
    for f in "${fails[@]}"; do printf 'FAIL  %s\n' "$f"; done
    # Never the words of the passing line here: a script that looked for "ready to push" read "NOT ready to push" as a pass (PR 1313, 23 Dec 2026).
    printf 'prepush: BLOCKED, do not push (%d problem(s)).\n' "${#fails[@]}"; exit 1
  fi
  [ -z "${1:-}" ] || printf '%s\n' "$1"
  [ "${2:-}" != sync ] || printf 'After the review, let the Factory merge it (no session has to wait): docs/ci/THREAD-GATE.md, "Hand the merge to the Factory".\n'
  exit 0
}

# A test must never open a real window (the "Unravis test" box, 2026-11-26). On Windows a watcher records every visible window that a
# *.test.exe opens while the tests run and closes it; the gate fails when it saw one. Elsewhere there is no desktop, so it does nothing.
watch_pid=""; watch_log="$tmp/test-windows.log"; watch_stop="$tmp/test-windows.stop"
watch_start() {
  case "$(uname -s 2>/dev/null)" in MINGW*|MSYS*|CYGWIN*) ;; *) return 0 ;; esac
  command -v powershell.exe >/dev/null 2>&1 || return 0
  [ -z "${watch_noroot:-}" ] || return 0 # already skipped and warned once this run
  # Root pid 0 would make the watcher count every *.test.exe on the PC (another run's too): skip it instead (BL-623).
  local root; root="$(cat /proc/$$/winpid 2>/dev/null)"
  case "$root" in ''|*[!0-9]*|0) watch_noroot=1; warn "the window watcher was skipped: /proc/$$/winpid is unreadable or not a process id, so this run cannot catch a test that opens a window"; return 0 ;; esac
  : >"$watch_log"; rm -f "$watch_stop" "$watch_stop.ready" "$watch_stop.done"
  powershell.exe -NoProfile -ExecutionPolicy Bypass -File "$(cygpath -w tools/ci/watch-test-windows.ps1)" -Log "$(cygpath -w "$watch_log")" -StopFile "$(cygpath -w "$watch_stop")" -RootPid "$root" >/dev/null 2>&1 &
  watch_pid=$!
  local i; for i in $(seq 1 100); do [ -e "$watch_stop.ready" ] && return 0; kill -0 "$watch_pid" 2>/dev/null || break; sleep 0.2; done
  [ -e "$watch_stop.ready" ] || { warn "the window watcher did not start: this run cannot catch a test that opens a window"; watch_pid=""; }
}
watch_stop_and_judge() {
  [ -n "$watch_pid" ] || return 0
  : >"$watch_stop"; wait "$watch_pid" 2>/dev/null; watch_pid=""
  [ -e "$watch_stop.done" ] || warn "the window watcher stopped early: this run cannot vouch that no test opened a window"
  if [ -s "$watch_log" ]; then
    fail "a test opened a real window on the desktop (the watcher closed it): a test must use a fake box (tools/ci/no-real-dialogs.mjs)"
    sed 's/^/    pid|program|class|title: /' "$watch_log" | head -10
  fi
}

# On Windows the agent's CI jobs and these tests share one per-user first-instance name (the app's single-instance mutex): two runs
# at once fail with "another Unravis copy owns the name". desk_lock runs a command under the same machine-wide lock the agent takes
# (resource desktop-first-instance in .github/local-ci.yml). Elsewhere, or with no Go toolchain, it just runs the command.
desk_lock() {
  case "$(uname -s 2>/dev/null)" in MINGW*|MSYS*|CYGWIN*) ;; *) "$@"; return $? ;; esac
  if [ ! -x "$tmp/homestretch.exe" ]; then
    CGO_ENABLED=0 go build -o "$tmp/homestretch.exe" ./cmd/homestretch >/dev/null 2>&1 || { warn "could not build the CI lock helper: this run may collide with the CI agent"; "$@"; return $?; }
  fi
  pp_lock_args
  printf 'prepush: taking the machine-wide lock desktop-first-instance (the CI agent and other pre-push runs use it one at a time).\n'
  printf 'prepush: if it is busy this says who holds it every %ss and gives up after %ss (PREPUSH_LOCK_WAIT_SECS, 0 = no limit).\n' "${PREPUSH_LOCK_PROGRESS_SECS:-30}" "$PP_LOCK_WAIT_SECS"
  "$tmp/homestretch.exe" ci exclusive desktop-first-instance "${PP_LOCK_ARGS[@]}" -- "$@"
}
# lock_failed CODE WHAT: a command run through desk_lock failed; a lock that never came free is told apart from a test that failed.
lock_failed() {
  if [ "$1" = "$PP_LOCK_BUSY" ]; then
    fail "$2 did not run: the desktop-first-instance lock was not free in time (see the lines above for who holds it)"
    pp_lock_hint
  else fail "$2"; fi
}

# Give the package runner the same lock command and wait limits as desk_lock.
# printf %q encodes literal shell words; go-test-run parses them without executing a shell.
desktop_test_command() {
  UNRAVIS_CI_EXCLUSIVE_CMD=""
  case "$(uname -s 2>/dev/null)" in MINGW*|MSYS*|CYGWIN*) ;; *) return 0 ;; esac
  if [ ! -x "$tmp/homestretch.exe" ]; then
    CGO_ENABLED=0 go build -o "$tmp/homestretch.exe" ./cmd/homestretch >/dev/null 2>&1 || return 2
  fi
  pp_lock_args
  local helper="$tmp/homestretch.exe"
  command -v cygpath >/dev/null 2>&1 && helper="$(cygpath -m "$helper")"
  printf -v UNRAVIS_CI_EXCLUSIVE_CMD '%q ' "$helper" ci exclusive desktop-first-instance "${PP_LOCK_ARGS[@]}" --
}

# low command...: run it at below-normal priority, so the PC stays usable. nice starts programs only, so a shell function runs as it is.
# golangci-lint waits for another run of itself, and that wait has no end of its own: one hung run would hold every later push check for ever.
# --foreground keeps the lint in this script's process group: without it the 295 s limit of a scoped run cannot reach the lint, which then goes on alone.
lint_capped() {
  if [ "$(type -t "$1")" = function ]; then "$@"; return; fi
  local rc=0; low timeout --foreground -k 10s "${PREPUSH_LINT_LIMIT:-45m}" "$@" || rc=$?
  if [ "$rc" = 124 ] || [ "$rc" = 137 ]; then echo "golangci-lint did not finish within ${PREPUSH_LINT_LIMIT:-45m}: it may have waited for another golangci-lint that hangs. This is a failure, not a pass." >&2; fi
  return "$rc"
}
low() { if [ "$(type -t "$1")" = function ]; then "$@"; else nice -n 5 "$@"; fi; }

# heavy WHAT OUT command...: run one heavy command under a machine-wide slot (tools/ci/heavy-slot.mjs, BL-1250), so several pre-push runs on
# this PC take turns. OUT is a file for the command's stdout and stderr, or - to leave them alone. Lock order: slot first, desktop lock
# second; never call heavy from inside desk_lock. CI, scoped runs and other systems run the command directly.
heavy() {
  local what="$1" out="$2" on=1; shift 2
  case "$(uname -s 2>/dev/null)" in MINGW*|MSYS*|CYGWIN*) ;; *) on=0 ;; esac
  if [ -n "${CI:-}" ] || [ "$PP_SCOPE" = scoped ] || [ -n "${PREPUSH_HEAVY_SLOT_HELD:-}" ] || [ "${PREPUSH_HEAVY_SLOTS:-}" = 0 ] || [ ! -f tools/ci/heavy-slot.mjs ]; then on=0; fi
  if [ "$on" = 1 ] && [ ! -x "$tmp/homestretch.exe" ]; then
    CGO_ENABLED=0 go build -o "$tmp/homestretch.exe" ./cmd/homestretch >/dev/null 2>&1 || { warn "could not build the CI lock helper: $what runs without the PC-wide limit on heavy checks"; on=0; }
  fi
  if [ "$on" = 1 ]; then
    local o=() me; [ "$out" = - ] || o=(--out "$out")
    # The Windows id of this shell: a queued check gives up when the run it belongs to was killed.
    me="$(cat /proc/$$/winpid 2>/dev/null)"; case "$me" in ''|*[!0-9]*|0) ;; *) o+=(--caller "$me") ;; esac
    node tools/ci/heavy-slot.mjs --hs "$tmp/homestretch.exe" --what "$what" "${o[@]+"${o[@]}"}" -- "$@"
  elif [ "$out" = - ]; then "$@"
  else "$@" >"$out" 2>&1; fi
}
PP_NO_SLOT=76 # heavy-slot.mjs: the wait for a slot ran out and the command was never started
PP_CUT_OFF=77 # heavy-slot.mjs: the command started and was stopped before it ended
# heavy_failed CODE WHAT: a command run through heavy failed; a slot that never came free is told apart from a check that failed.
heavy_failed() {
  if [ "$1" = "$PP_NO_SLOT" ]; then fail "$2 did not run: it got no heavy-check slot on this PC (the line above says why). Run this again later"
  elif [ "$1" = "$PP_CUT_OFF" ]; then fail "$2 was cut off before it ended, so its result is incomplete. Run this again"
  else fail "$2"; fi
}

pp_begin 1
if [ "$fetch" = 1 ]; then git fetch --no-tags --quiet origin "+refs/heads/develop:refs/remotes/origin/develop" || warn "could not fetch develop; judging against the copy you have"; fi
if ! git rev-parse --verify --quiet "$base" >/dev/null; then fail "no $base to compare with (run: git fetch origin develop)"; pp_end; printf '\nprepush: cannot continue.\n'; finish; fi
if [ -n "$(git status --porcelain --untracked-files=no)" ]; then
  PP_DIRTY=1
  warn "uncommitted changes: this gate judges the committed HEAD, commit first"
fi
if git merge-base --is-ancestor HEAD "$base"; then
  fail "this branch has nothing that develop does not have"
elif ! git merge-base --is-ancestor "$base" HEAD; then
  behind="$(git rev-list --count "HEAD..$base")"
  fail "branch is $behind commit(s) behind $base: merge or rebase it first (git merge $base), then run this again. A conflict in docs/BACKLOG.md: node tools/ci/merge-backlog.mjs settles it. The fast gate judges the merge with develop."
else
  echo "ok: branch contains $base"
fi
pp_end

if [ "$PP_SCOPE" = scoped ] && [ "${#fails[@]}" -gt 0 ]; then
  pp_skip_rest "branch is not current"
  finish
fi
changed="$(git diff --no-renames --name-only "$base" HEAD)"
if [ -z "$changed" ]; then
  echo "nothing changed against $base"
  pp_skip_rest "nothing changed against $base"
  finish
fi

pp_begin 2
bad="$(printf '%s\n' "$changed" | grep -iE '^(web/dist|cmd/unravis-(setup|lite)/ui)/' || true)"
if [ -n "$bad" ]; then
  fail "generated web files changed (the promotion rebuilds them):"
  printf '%s\n' "$bad" | head -10 | sed 's/^/    /'
  echo "  restore:  git restore --source=$base --staged --worktree -- web/dist cmd/unravis-setup/ui cmd/unravis-lite/ui"
  echo "  (new untracked files there: git clean -fd -- web/dist cmd/unravis-setup/ui cmd/unravis-lite/ui, after checking git status)"
else echo "ok"; fi
pp_end

pp_begin 3
if [ "$PP_SCOPE" = scoped ]; then
  scope="$(node tools/ci/impact.mjs --base "$base" --head HEAD 2>&1)" || { fail "impact selection failed: $scope"; scope=""; }
else
  scope="$(node tools/ci/fast-scope.mjs --base "$base" --head HEAD 2>&1)" || { fail "fast-scope failed: $scope"; scope=""; }
fi
printf '%s\n' "$scope" | head -12
getv() { printf '%s\n' "$scope" | sed -n "s/^$1=//p" | head -1; }
go_on="$(getv go)"; web_on="$(getv web)"; packages="$(getv packages)"
pp_end

if [ "$PP_SCOPE" = scoped ] && [ "${#fails[@]}" -gt 0 ]; then pp_skip_rest "impact selection failed"; finish; fi
if [ "$PP_SCOPE" = scoped ] && [ "$packages" = all ]; then packages="./..."; fi
# Cheap, and never skipped by --skip-tests or --skip-web (docs/ci/COMPLETENESS-GATES.md). Every question is printed as a FAIL.
pp_begin 13
if ! command -v node >/dev/null 2>&1; then warn "node is missing: the completeness gate did not run"
else
  node tools/completeness/check.mjs --mode pr --base "$base" --head HEAD >"$tmp/c.out" 2>&1; rc=$?
  if [ "$rc" = 0 ]; then echo "ok: pr check"
  elif [ "$rc" = 1 ]; then
    while IFS= read -r line; do [ -z "$line" ] || fail "completeness: $line"; done <"$tmp/c.out"
  else fail "completeness check could not run (exit $rc)"; head -10 "$tmp/c.out"; fi
  node tools/completeness/check.mjs --check-baseline --base "$base" >"$tmp/c.out" 2>&1; rc=$?
  if [ "$rc" = 0 ]; then echo "ok: baseline did not grow"
  elif [ "$rc" = 1 ]; then
    while IFS= read -r line; do [ -z "$line" ] || fail "completeness baseline: $line"; done <"$tmp/c.out"
  else fail "completeness baseline check could not run (exit $rc)"; head -10 "$tmp/c.out"; fi
  # Every button is clicked (docs/ci/THREAD-GATE.md): no control without a hook and a click test, and the allow list may only shrink.
  node tools/ci/check-button-coverage.mjs >"$tmp/c.out" 2>&1; rc=$?
  if [ "$rc" = 0 ]; then echo "ok: every watched button is clicked or on the allow list"
  elif [ "$rc" = 1 ]; then
    while IFS= read -r line; do [ -z "$line" ] || fail "button coverage: $line"; done <"$tmp/c.out"
  else fail "button coverage check could not run (exit $rc)"; head -10 "$tmp/c.out"; fi
  node tools/ci/check-button-coverage.mjs --check-allow --base "$base" >"$tmp/c.out" 2>&1; rc=$?
  if [ "$rc" = 0 ]; then echo "ok: button allow list did not grow"
  elif [ "$rc" = 1 ]; then
    while IFS= read -r line; do [ -z "$line" ] || fail "button allow list: $line"; done <"$tmp/c.out"
  else fail "button allow list check could not run (exit $rc)"; head -10 "$tmp/c.out"; fi
  node tools/ci/check-fidelity-attest.mjs --base "$base" --head HEAD ${PREPUSH_PR_BODY_FILE:+--pr-body-file "$PREPUSH_PR_BODY_FILE"} >"$tmp/c.out" 2>&1; rc=$?
  if [ "$rc" = 0 ]; then cat "$tmp/c.out"; else while IFS= read -r line; do [ -z "$line" ] || fail "fidelity: $line"; done <"$tmp/c.out"; fi
  # What the pull request text must answer for this change (docs/ci/PR-TEXT.md). CI checks the text itself; here it is a reminder.
  node tools/ci/pr-text.mjs --base "$base" --outline ${PREPUSH_PR_BODY_FILE:+--pr-body-file "$PREPUSH_PR_BODY_FILE"} >"$tmp/c.out" 2>&1; rc=$?
  if [ "$rc" = 0 ]; then cat "$tmp/c.out"; echo "ok: pull request text outline"
  elif [ "$rc" = 1 ]; then fail "blackbox matrix: the change needs its matrix row or rule (see below; docs/blackbox/COLLECTION-MATRIX-CHECK.md)"; cat "$tmp/c.out"
  else fail "pull request text checks could not run (exit $rc)"; head -20 "$tmp/c.out"; fi
  # Factory routing (tools/factory/check-routing.mjs): a branch that changes product code needs a work item at stage implement or later,
  # or a "no-factory: <reason>" line in a commit message or the PR body. It warns until the date in tools/factory/routing.json, then fails.
  # Auto-start: a branch with product code and no work item gets one (commit touches only .forge/<item>/state.json); never fails the run.
  node tools/factory/auto-start.mjs --base "$base" --commit 2>&1 | sed "s/^/  /" || true
  node tools/factory/check-routing.mjs --base "$base" >"$tmp/c.out" 2>&1; rc=$?
  if [ "$rc" = 0 ]; then cat "$tmp/c.out"
  elif [ "$rc" = 1 ]; then while IFS= read -r line; do [ -z "$line" ] || fail "$line"; done <"$tmp/c.out"
  else fail "routing check could not run (exit $rc)"; head -10 "$tmp/c.out"; fi
  # The release list problem that release-scope.yml would report on this branch's own backlog items (BL-1301).
  node tools/ci/check-scope-own.mjs --base "$base" >"$tmp/c.out" 2>&1; rc=$?
  if [ "$rc" = 1 ]; then while IFS= read -r line; do [ -z "$line" ] || fail "release list: $line"; done <"$tmp/c.out"
  elif [ "$rc" != 0 ]; then fail "release list check could not run (exit $rc)"; head -10 "$tmp/c.out"; fi
  # A new backlog number that another pushed branch or another branch's claim already uses for a different item (BL-1308).
  only_local="--no-fetch"; [ "$fetch" = 0 ] || only_local=""
  node tools/ci/check-new-ids.mjs --base "$base" $only_local >"$tmp/c.out" 2>"$tmp/c.err"; rc=$?
  cat "$tmp/c.err"
  if [ "$rc" = 0 ]; then cat "$tmp/c.out"
  elif [ "$rc" = 1 ]; then while IFS= read -r line; do [ -z "$line" ] || fail "backlog number: $line"; done <"$tmp/c.out"
  else fail "backlog number check could not run (exit $rc)"; fi
  # Seconds each, and they used to fail inside step 4 after the wait for a slot (BL-1260).
  for cheap in tools/ci/check-hidden-windows.mjs tools/factory/matrix/check-matrix.mjs; do
    node "$cheap" >"$tmp/c.out" 2>&1 || { fail "$cheap"; head -20 "$tmp/c.out"; }
  done
fi
pp_end

gofiles="$(git diff --no-renames --diff-filter=d --name-only "$base" HEAD -- '*.go')"
if [ -n "$gofiles" ]; then
  pp_begin 5
  unformatted=()
  while IFS= read -r f; do [ -n "$f" ] || continue; [ -z "$(git show "HEAD:$f" | gofmt -l)" ] || unformatted+=("$f"); done <<<"$gofiles"
  if [ "${#unformatted[@]}" -gt 0 ]; then fail "not gofmt-clean: ${unformatted[*]}  (gofmt -w them)"; else echo "ok: $(printf '%s\n' "$gofiles" | grep -c .) changed Go file(s) are gofmt-clean"; fi
  pp_end

  pp_begin 6
  echo "(report; add '// winok: <reason>' to a line that is fine)"
  if node tools/ci/windows-risk.mjs --base "$base" --head HEAD >"$tmp/wr.out" 2>&1; then cat "$tmp/wr.out"; else cat "$tmp/wr.out"; fail "windows-risk scan crashed (see above)"; fi
  if grep -q ' \[' "$tmp/wr.out"; then warn "windows-risk found lines that tend to fail only on Windows: they pass here and go red after the merge"; else pp_note "no risky lines"; fi
  pp_end
else
  pp_skip 5 "no Go file changed"
  pp_skip 6 "no Go file changed"
fi

# Everything that waits for no lock and no slot runs before the first step that does (BL-1260): a lint finding used to show after the Go
# tests, 16 minutes in on a normal day. The stop below is asked twice: before vet and lint, and again after them.
cheap_stop() {
  if [ "${#fails[@]}" -gt 0 ] && [ "${PREPUSH_FAILFAST:-1}" != 0 ]; then
    echo; echo "prepush: a cheap check failed, so the slow steps ($1) are not run yet. Fix the failures above and run again. (PREPUSH_FAILFAST=0 runs them anyway.)"
    pp_skip_rest "a cheap check failed: fix it first"
    finish
  fi
}
cheap_stop "tool tests, vet, Go tests, lint, web"

if [ "$go_on" = "true" ]; then
  pp_begin 7
  # shellcheck disable=SC2086
  low go vet $packages || fail "go vet"
  # shellcheck disable=SC2086
  GOOS=windows low go vet $packages || fail "go vet GOOS=windows"
  # shellcheck disable=SC2086
  GOOS=linux low go vet $packages || fail "go vet GOOS=linux"
  pp_end

  gl="$(command -v golangci-lint || ls "$HOME/go/bin/golangci-lint"* 2>/dev/null | head -1 || true)"
  if [ "$PP_SCOPE" = scoped ] && [ "$(getv lint)" != true ]; then
    pp_skip 11 "lint not selected by impact"
  elif [ -n "$gl" ]; then
    pp_begin 11
    echo "(as the Linux CI job sees it: advisory in CI, but it shows red on the pull request)"
    GOOS=linux lint_capped "$gl" run --allow-serial-runners --new-from-rev="$base" || fail "golangci-lint (same rules as the PR's lint job)"
    pp_end
  else
    warn "golangci-lint not installed: go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0"
    pp_skip 11 "golangci-lint is not installed" skipped
  fi
else
  echo; echo "(Go not affected: Go steps skipped)"
  for n in 7 8 9 10 11; do pp_skip "$n" "Go is not affected by this change"; done
fi
cheap_stop "tool tests, Go tests, web"

if [ "$PP_SCOPE" = scoped ] && [ "$(getv widen)" != true ]; then
  pp_skip 4 "CI tools not selected by impact"
else
pp_begin 4
bad_t=0
# One pool instead of a serial loop (measured in docs/ci/INSTANT-BASELINE.md: 268 s serial on a tools-only change). Each command keeps its
# weight and `serial` marker from tools/ci/tool-tests.txt, so slow ones start first. The memo is on (PREPUSH_MEMO=0 turns it off): it skips a command that passed before with byte-identical inputs (tools/instant/nodetests/memo.mjs; local only, CI always runs everything). PREPUSH_TOOL_JOBS is the pool size (default 6, at below-normal priority: measured 264 s serial, 113 s at 6). --retry-failed gives a failed command one more go, alone, because a timing test can fail only because the PC was busy.
node tools/ci/prepush-tool-list.mjs tools/ci/test-*.mjs tools/factory/test-*.mjs tools/factory/watchdog/test-watchdog.mjs tools/factory/watchdog/test-release-resume.mjs tools/factory/watchdog/test-release-stall.mjs tools/factory/watchdog/test-alerts.mjs tools/factory/dashboard/test-dashboard.mjs tools/factory/dashboard/test-home.mjs tools/factory/dashboard/test-truth.mjs tools/factory/dashboard/test-trace.mjs tools/factory/matrix/test-matrix.mjs tools/decisions/test-decisions.mjs tools/factory/evidence/test-evidence.mjs tools/factory/test-routing.mjs tools/factory/test-ledger-hub.mjs tools/factory/sweep/test-sweep.mjs -- \
  "node tools/factory/factory.mjs validate" "node tools/factory/factory.mjs ledger validate" \
  "node --test tools/prototypes/test-attest.mjs" "node --test tools/prototypes/test-spec-check.mjs" "node --test tools/prototypes/test-check-screen-data.mjs" "node tools/prototypes/check-screen-data.mjs" "node --test tools/release/test-drift-gate.mjs" "node tools/release/test-check-blackbox-reliability.mjs" "node tools/ci/no-real-dialogs.mjs" \
  "node tools/security/check-action-pins.mjs" >"$tmp/tool-list.txt" || { bad_t=1; fail "could not build the tool test list"; }
memo_flag=--memo; [ "${PREPUSH_MEMO:-1}" = 0 ] && memo_flag=""
if [ "$bad_t" = 0 ]; then
  : >"$tmp/t.out"
  heavy "tool tests" "$tmp/t.out" node tools/ci/run-tool-tests.mjs --retry-failed --nice $memo_flag --list "$tmp/tool-list.txt" --jobs "${PREPUSH_TOOL_JOBS:-6}" --quiet || { rc=$?; bad_t=1; heavy_failed "$rc" "tool tests (the failed commands first, then their output)"; if grep -q '^Failed commands:' "$tmp/t.out"; then sed -n '/^Failed commands:/,$p' "$tmp/t.out"; else tail -40 "$tmp/t.out"; fi; }
fi
# The changed tools once more on Linux, where GitHub runs them: a path rule of Windows passes here and fails there. Needs Docker and the node:22 image already on this PC; without them it says so and GitHub is the first to know. PREPUSH_LINUX_TOOLS=0 turns it off.
if [ "$bad_t" = 0 ] && [ "$PP_SCOPE" = scoped ]; then
  echo "tool tests on Linux: not run in a scoped run (it ends after 295 s); the full run has them"
elif [ "$bad_t" = 0 ] && [ "${PREPUSH_LINUX_TOOLS:-1}" != 0 ]; then
  heavy "tool tests on Linux" "$tmp/tl.out" node tools/ci/linux-tool-tests.mjs --base "$base" || { rc=$?; bad_t=1; heavy_failed "$rc" "tool tests on Linux"; }
  tail -40 "$tmp/tl.out" 2>/dev/null
fi
[ "$bad_t" = 0 ] && { grep -E '^\[flaky\]' "$tmp/t.out" | while IFS= read -r l; do warn "$l"; done; tail -2 "$tmp/t.out" | grep -v '^\[flaky\]'; echo ok; }
pp_end
fi

if [ "$go_on" = "true" ]; then
  if [ "$PP_SCOPE" = scoped ] && [ "$(getv sidecar)" != true ]; then pp_skip 8 "sidecar not selected by impact"; else
  pp_begin 8
  CGO_ENABLED=0 low go build -tags tauri_sidecar ./... || fail "go build -tags tauri_sidecar"
  if [ "$tests" = 1 ]; then
    watch_start
    CGO_ENABLED=0 desk_lock go test -count=1 -tags tauri_sidecar .; rc=$?
    [ "$rc" = 0 ] || lock_failed "$rc" "go test -tags tauri_sidecar ."
  else pp_partial "build only: the test was skipped by --skip-tests"; fi
  pp_end
  fi

  if [ "$tests" = 1 ]; then
    pp_begin 9
    echo "(the fast gate's step)"
    # compare-go-failures.mjs picks docs/desktop/baseline-go-tests.windows.txt on a Windows host by itself.
    # shellcheck disable=SC2086
    [ -n "$watch_pid" ] || watch_start
    # 30m, the floor go-test-run.mjs uses on the CI runner of this PC too: internal/localci alone needs
    # almost 7 minutes on a PC that other sessions use, and a package that reaches the limit fails with no failing test.
    if desktop_test_command; then
      printf '%s\n' $packages >"$tmp/test-packages.txt"
      # Two calls (BL-1257): the ordinary packages under a heavy slot, then the few desktop packages under the desktop lock only. A run
      # that waits for the desktop lock must not keep a slot that another run could use. Both results go into one file.
      CGO_ENABLED=0 heavy "the Go tests" - node tools/ci/go-test-run.mjs --only ordinary --packages-file "$tmp/test-packages.txt" --desktop-packages tools/ci/desktop-packages.json -- -count=1 -timeout 30m -json >"$tmp/go-test.json"
      code=$?
      if [ "$code" -le 1 ]; then
        CGO_ENABLED=0 UNRAVIS_CI_EXCLUSIVE_CMD="$UNRAVIS_CI_EXCLUSIVE_CMD" low node tools/ci/go-test-run.mjs --only desktop --packages-file "$tmp/test-packages.txt" --desktop-packages tools/ci/desktop-packages.json -- -count=1 -timeout 30m -json >>"$tmp/go-test.json"
        rc=$?; [ "$rc" -gt "$code" ] && code=$rc
      fi
    else code=2; fi
    watch_stop_and_judge
    if [ "$code" = "$PP_LOCK_BUSY" ]; then lock_failed "$code" "go test of the affected packages"
    elif [ "$code" = "$PP_NO_SLOT" ] || [ "$code" = "$PP_CUT_OFF" ]; then heavy_failed "$code" "go test of the affected packages"
    elif [ ! -s "$tmp/go-test.json" ] || [ "$code" -gt 1 ]; then fail "go test did not run cleanly (exit $code)"
    else CGO_ENABLED=0 node tools/ci/compare-go-failures.mjs --json "$tmp/go-test.json" --baseline docs/desktop/baseline-go-tests.txt --packages-file "$tmp/test-packages.txt" || {
      fail "new Go test failures (compared with the baseline)"
      echo "If a failure looks unrelated: run that test again twice on a clean develop. A test that fails there too is flaky (docs/ci/THREAD-GATE.md, flaky policy): do not 'fix' it in this change."
    }; fi
    pp_end
  else pp_skip 9 "--skip-tests" skipped; fi

  if printf '%s\n' "$changed" | grep -Eq '^go\.(mod|sum)$'; then
    pp_begin 10
    go mod tidy && git diff --exit-code go.mod go.sum >/dev/null || fail "go mod tidy changes go.mod/go.sum: commit the result"
    pp_end
  else pp_skip 10 "go.mod and go.sum did not change"; fi

fi

if [ "$web" != 1 ]; then pp_skip 12 "--skip-web" skipped
elif [ "$web_on" != "true" ]; then pp_skip 12 "web is not affected by this change"
elif [ "$PP_SCOPE" = scoped ] && [ ! -d web/node_modules ]; then
  # A scoped run has a short limit and is never a full pass, so it installs nothing.
  warn "web/node_modules missing: a full run installs it"
  pp_skip 12 "web/node_modules is missing" skipped
else
  pp_begin 12
  if pp_web_deps; then
    # One slot for both, so a run queues once here. npm test runs even when the check failed, so one run shows both.
    heavy "web: npm run check and npm test" - "$BASH" -c 'cd web || exit 1; r=0; npm run check || { r=1; echo "FAILED: npm run check"; }; npm test || { r=1; echo "FAILED: npm test"; }; exit $r' || heavy_failed "$?" "web: npm run check and npm test (the lines that start with FAILED say which)"
    node tools/codemode/check-dts.mjs || fail "code mode declarations"
    echo "(The web build is not run here: it writes the generated folders. The fast gate builds it.)"
  else fail "the web checks did not run: their packages are not installed (see above)"; fi
  pp_end
fi

if [ "$PP_SCOPE" = scoped ]; then
  pp_post impact
  echo "prepush: sync skipped because this run was scoped."
  finish "prepush: scoped checks complete; this is not a full pass."
fi
pp_post
finish "prepush: ready to push." sync
