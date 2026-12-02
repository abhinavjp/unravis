#!/usr/bin/env bash
# Helpers of tools/ci/prepush.sh, kept apart so tools/ci/test-prepush-steps.mjs can drive them. Source it; it runs nothing.
# It expects the caller to own two arrays, `fails` and `warns` (a step FAILED when `fails` grew while it ran).
#
# Every step prints one start line and one result line, and the run ends with a summary that lists every step, so a run that
# stopped early (a kill, a lock that never came free) cannot be mistaken for one that passed:
#   == step 5/13 gofmt of the changed Go files
#   step 5/13 gofmt of the changed Go files ... ok
#   step 8/13 tauri_sidecar build and test ... SKIPPED (Go is not affected by this change)

PP_TOTAL=13
PP_NAMES=("" \
  "branch is current with develop" \
  "generated web files are not part of the change" \
  "scope" \
  "tests of the CI tools" \
  "gofmt of the changed Go files" \
  "Windows-risk scan of the added Go lines" \
  "go vet, and cross-vet for Windows and Linux" \
  "tauri_sidecar build and test (takes the desktop-first-instance lock)" \
  "tests of the affected packages, compared with the baseline" \
  "go.mod and go.sum are tidy" \
  "lint of the new code" \
  "web: type check and tests" \
  "completeness: does a person reach this?")
PP_RESULT=()      # index -> "ok", "FAILED", "SKIPPED (reason)", ...
PP_CUR=0; PP_F0=0; PP_W0=0; PP_NOTE=""

# pp_begin N: print the start line and remember where the failure and warning counts stood.
pp_begin() {
  PP_CUR="$1"; PP_F0="${#fails[@]}"; PP_W0="${#warns[@]}"; PP_NOTE=""
  printf '\n== step %s/%s %s\n' "$PP_CUR" "$PP_TOTAL" "${PP_NAMES[$PP_CUR]}"
}
# pp_note TEXT: add a short note to the result line of the current step ("ok (TEXT)").
pp_note() { PP_NOTE="$1"; }
# pp_end: print the result line of the current step.
pp_end() {
  local n="$PP_CUR" res
  [ "$n" -ge 1 ] || return 0
  if [ "${#fails[@]}" -gt "$PP_F0" ]; then res="FAILED"
  else
    res="ok"
    local extra=()
    [ -n "$PP_NOTE" ] && extra+=("$PP_NOTE")
    [ "${#warns[@]}" -gt "$PP_W0" ] && extra+=("$(( ${#warns[@]} - PP_W0 )) warning(s), see WARN above")
    if [ "${#extra[@]}" -eq 1 ]; then res="ok (${extra[0]})"; elif [ "${#extra[@]}" -eq 2 ]; then res="ok (${extra[0]}; ${extra[1]})"; fi
  fi
  PP_RESULT[$n]="$res"
  printf 'step %s/%s %s ... %s\n' "$n" "$PP_TOTAL" "${PP_NAMES[$n]}" "$res"
  PP_CUR=0
}
# pp_skip N REASON: this step does not apply to this run; say so.
pp_skip() {
  PP_RESULT[$1]="SKIPPED ($2)"
  printf '\nstep %s/%s %s ... SKIPPED (%s)\n' "$1" "$PP_TOTAL" "${PP_NAMES[$1]}" "$2"
}
# pp_skip_rest REASON: every step that has no result yet is skipped for the same reason (used when the run ends on purpose).
pp_skip_rest() {
  local i
  for i in $(seq 1 "$PP_TOTAL"); do [ -n "${PP_RESULT[$i]:-}" ] || PP_RESULT[$i]="SKIPPED ($1)"; done
}
# pp_summary: one line per step. A step with no result means the run ended before it.
pp_summary() {
  local i r
  printf '\nSteps:\n'
  for i in $(seq 1 "$PP_TOTAL"); do
    r="${PP_RESULT[$i]:-}"
    if [ -z "$r" ]; then
      if [ "$PP_CUR" = "$i" ]; then r="NOT FINISHED (the run ended while this step was running)"; else r="NOT RUN (the run ended before this step)"; fi
    fi
    printf '  step %2s/%s %s ... %s\n' "$i" "$PP_TOTAL" "${PP_NAMES[$i]}" "$r"
  done
}

# The machine-wide lock of the desktop-first-instance resource (BL-753). Its wait is visible and limited:
#   PREPUSH_LOCK_WAIT_SECS      give up after this many seconds (default 600; 0 = wait for ever)
#   PREPUSH_LOCK_PROGRESS_SECS  print who holds the lock this often while waiting (default 30)
#   PREPUSH_LOCK_STATE_DIR      the CI store folder whose locks/ folder holds the lock file (default: the agent's own)
# pp_lock_args fills PP_LOCK_ARGS (flags for `homestretch ci exclusive`) and PP_LOCK_WAIT_SECS. A value that is not a whole number is
# ignored with a line saying so.
PP_LOCK_ARGS=(); PP_LOCK_WAIT_SECS=600
pp_lock_args() {
  local wait="${PREPUSH_LOCK_WAIT_SECS:-600}" prog="${PREPUSH_LOCK_PROGRESS_SECS:-30}"
  case "$wait" in ''|*[!0-9]*) echo "prepush: PREPUSH_LOCK_WAIT_SECS='$wait' is not a whole number of seconds: using 600" >&2; wait=600 ;; esac
  case "$prog" in ''|*[!0-9]*) echo "prepush: PREPUSH_LOCK_PROGRESS_SECS='$prog' is not a whole number of seconds: using 30" >&2; prog=30 ;; esac
  PP_LOCK_WAIT_SECS="$wait"
  PP_LOCK_ARGS=(--max-wait "${wait}s" --progress-every "${prog}s" --no-steal)
  [ -z "${PREPUSH_LOCK_STATE_DIR:-}" ] || PP_LOCK_ARGS+=(--state "$PREPUSH_LOCK_STATE_DIR")
}
# The code `exclusive` returns when it could not take the lock (EX_TEMPFAIL); it never ran the command.
PP_LOCK_BUSY=75
# pp_lock_hint: what a person can do after the lock was not free.
pp_lock_hint() {
  cat <<HINT
    The desktop-first-instance lock is used by the CI agent's jobs and by other threads' pre-push runs, one at a time. This run waited
    ${PP_LOCK_WAIT_SECS}s for it (0 means no limit) and did not run the test. Nothing was removed.
    To go on: wait for the holder named above and run this again, or raise the limit:  PREPUSH_LOCK_WAIT_SECS=1800 bash tools/ci/prepush.sh
    If the message above says the lock looks stale, remove that one file with the command it printed, then run this again.
HINT
}
