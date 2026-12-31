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
PP_STATUS=(); PP_START=(); PP_SECS=(); PP_IDS=()
PP_CUR=0; PP_F0=0; PP_W0=0; PP_NOTE=""
PP_LOG_DIR=""; PP_RESULT_PATH=""; PP_TESTED_HEAD=""; PP_FINAL_WRITTEN=0
PP_LOG_PIDS=(); PP_DIRTY=0

# pp_temp_dir [shared]: put a missing /tmp back, then export a TMPDIR that exists. All Git Bash programs of one Windows user share one
# /tmp, set by the first of them to start. It can be the folder of a Home Stretch run that has since been deleted (BL-1389). Then every
# bash prints a warning, which breaks tests that read its output, so an empty folder in the same place is the repair. [shared] is for tests.
pp_temp_dir() {
  local dir shared="${1:-/tmp}"
  if [ ! -d "$shared" ] && command -v cygpath >/dev/null 2>&1; then mkdir -p "$(cygpath -w "$shared")" 2>/dev/null; fi
  for dir in "${TMPDIR:-/tmp}" "${ORIGINAL_TEMP:-}" "${TEMP:-}" "${TMP:-}"; do
    [ -n "$dir" ] || continue
    if command -v cygpath >/dev/null 2>&1; then dir="$(cygpath -u "$dir")"; fi
    if [ -d "$dir" ] && [ -w "$dir" ]; then export TMPDIR="$dir"; return 0; fi
  done
  return 1
}

# pp_project_tmp: on a PC with a storage policy (storage-policy.json: {"root":"D:\\Work"}), send this run's temporary files to
# <root>/<project>/tmp, where StorageGuard.ps1 removes what has been idle for two days. The project is the name of the origin
# repository, so clones and worktrees share it. Without a policy nothing changes. A run inside a run keeps its parent's folder.
pp_project_tmp() {
  local policy="${UNRAVIS_STORAGE_POLICY:-${LOCALAPPDATA:-}/Unravis/maint/storage-policy.json}" root name dir win
  [ -z "${UNRAVIS_OUTPUT_DIR:-}" ] && [ -f "$policy" ] && command -v cygpath >/dev/null 2>&1 || return 0
  root="$(sed -n 's/.*"root"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$policy" | sed 's/\\\\/\//g')"
  name="$(git config --get remote.origin.url 2>/dev/null)"; name="${name%/}"
  [ -n "$name" ] || name="$(git rev-parse --show-toplevel 2>/dev/null)"
  name="${name##*[/\\:]}"; name="${name%.git}"
  case "$root" in [A-Za-z]:*) ;; *) return 0 ;; esac
  case "$name" in ''|.*|*[!A-Za-z0-9._-]*) return 0 ;; esac
  dir="$(cygpath -u "$root/$name/tmp")" && mkdir -p "$dir" 2>/dev/null && [ -w "$dir" ] || return 0
  win="$(cygpath -w "$dir")"
  # A drive-root folder gives the user no right to change permissions, unlike %TEMP%, and tests that set them then fail with
  # "Access is denied" (internal/setup). Without that right the run keeps its usual temporary folder.
  if ! icacls "$win" 2>/dev/null | grep -qiF "\\${USERNAME:-}:(OI)(CI)(F)"; then
    MSYS2_ARG_CONV_EXCL='*' icacls "$win" /grant "${USERNAME:-}:(OI)(CI)F" >/dev/null 2>&1 || return 0
  fi
  export TMPDIR="$dir" TMP="$win" TEMP="$win" GOTMPDIR="$win" UNRAVIS_OUTPUT_DIR="$win"
}

# pp_begin N: print the start line and remember where the failure and warning counts stood.
pp_begin() {
  PP_CUR="$1"; PP_F0="${#fails[@]}"; PP_W0="${#warns[@]}"; PP_NOTE=""
  PP_START[$PP_CUR]="$SECONDS"
  PP_STATUS[$PP_CUR]="ok"
  if [ -n "$PP_LOG_DIR" ]; then
    [ -n "$PP_TESTED_HEAD" ] || PP_TESTED_HEAD="$(git rev-parse --verify --quiet HEAD)"
    local log="$PP_LOG_DIR/$PP_RUN_ID-$PP_CUR.log"
    exec {PP_STDOUT}>&1 {PP_STDERR}>&2
    if [ "${PP_SCOPE:-full}" = scoped ]; then
      exec > >(trap '' TERM; exec tee -a "$log" >&"$PP_STDOUT")
    else
      exec > >(exec tee -a "$log" >&"$PP_STDOUT")
    fi
    PP_LOG_PIDS=("$!")
    if [ "${PP_SCOPE:-full}" = scoped ]; then
      exec 2> >(trap '' TERM; exec tee -a "$log" >&"$PP_STDERR")
    else
      exec 2> >(exec tee -a "$log" >&"$PP_STDERR")
    fi
    PP_LOG_PIDS+=("$!")
  fi
  printf '\n== step %s/%s %s\n' "$PP_CUR" "$PP_TOTAL" "${PP_NAMES[$PP_CUR]}"
}
# pp_note TEXT: add a short note to the result line of the current step ("ok (TEXT)").
pp_note() { PP_NOTE="$1"; }
# A partially run step keeps its console note and records the omitted check.
pp_partial() { pp_note "$1"; PP_STATUS[$PP_CUR]="skipped"; }
pp_close_log() {
  [ "${#PP_LOG_PIDS[@]}" -gt 0 ] || return 0
  exec >&"$PP_STDOUT" 2>&"$PP_STDERR" {PP_STDOUT}>&- {PP_STDERR}>&-
  # A background child can keep a pipe open after its step returns.
  local pid close_secs=5
  [ "${PP_SCOPE:-full}" != scoped ] || close_secs=1
  local deadline=$(( SECONDS + close_secs ))
  for pid in "${PP_LOG_PIDS[@]}"; do
    while kill -0 "$pid" 2>/dev/null; do
      if [ "$SECONDS" -ge "$deadline" ]; then
        kill -KILL "$pid" 2>/dev/null
        break
      fi
      sleep 0.05
    done
  done
  wait "${PP_LOG_PIDS[@]}" 2>/dev/null
  PP_LOG_PIDS=()
}
# pp_end: print the result line of the current step.
pp_end() {
  local n="$PP_CUR" res
  [ "$n" -ge 1 ] || return 0
  if [ "${#fails[@]}" -gt "$PP_F0" ]; then res="FAILED"; PP_STATUS[$n]="failed"
  else
    res="ok"
    local extra=()
    [ -n "$PP_NOTE" ] && extra+=("$PP_NOTE")
    [ "${#warns[@]}" -gt "$PP_W0" ] && extra+=("$(( ${#warns[@]} - PP_W0 )) warning(s), see WARN above")
    if [ "${#extra[@]}" -eq 1 ]; then res="ok (${extra[0]})"; elif [ "${#extra[@]}" -eq 2 ]; then res="ok (${extra[0]}; ${extra[1]})"; fi
  fi
  PP_SECS[$n]=$(( SECONDS - PP_START[n] ))
  PP_RESULT[$n]="$res"
  pp_close_log
  printf 'step %s/%s %s ... %s\n' "$n" "$PP_TOTAL" "${PP_NAMES[$n]}" "$res"
  PP_CUR=0
}
# pp_web_deps: install web/node_modules when a new worktree has none, so the web checks run instead of being skipped.
# npm ci empties the folder it installs into, and other worktrees can link to this one. So it installs in a folder of its own and
# renames the finished result into place: an existing folder is never changed, and a stopped install is never taken for a finished one.
# That folder is beside node_modules, because only a rename on the same drive is one step. Its name ends in .tmp, which git ignores.
pp_web_deps() {
  local dir=web/node_modules stage ok=0
  [ ! -d "$dir" ] || return 0
  if [ -L "$dir" ]; then echo "$dir links to a folder that is gone. Remove the link, then run this again"; return 1; fi
  # What a killed run left behind. A day is far longer than any install.
  find web/ -maxdepth 1 -type d -name 'node_modules.*.tmp' -mmin +1440 -exec rm -rf {} +
  stage="$(mktemp -d "$dir.XXXXXX.tmp")" && [ -d "$stage" ] || return 1
  echo "$dir is missing: installing it with npm ci"
  if cp web/package.json web/package-lock.json "$stage/" && { [ ! -f web/.npmrc ] || cp web/.npmrc "$stage/"; } &&
    (cd "$stage" && npm ci --prefer-offline --no-audit --no-fund); then
    # Another run in this worktree may have finished first: then its folder is used.
    if [ -d "$dir" ] || mv -T "$stage/node_modules" "$dir" || [ -d "$dir" ]; then ok=1; fi
  else echo "npm ci failed (see above)"; fi
  rm -rf "$stage"
  [ "$ok" = 1 ]
}
# pp_skip N REASON: this step does not apply to this run; say so.
pp_skip() {
  PP_RESULT[$1]="SKIPPED ($2)"
  PP_STATUS[$1]="${3:-na}"
  printf '\nstep %s/%s %s ... SKIPPED (%s)\n' "$1" "$PP_TOTAL" "${PP_NAMES[$1]}" "$2"
}
# pp_skip_rest REASON: every step that has no result yet is skipped for the same reason (used when the run ends on purpose).
pp_skip_rest() {
  local i
  for ((i=1; i<=PP_TOTAL; i++)); do
    [ -n "${PP_RESULT[$i]:-}" ] || { PP_RESULT[$i]="SKIPPED ($1)"; PP_STATUS[$i]="na"; }
  done
}

# Step state is sent as NUL-separated fields. Node owns JSON, Windows paths, and the atomic replacement.
pp_write_result() {
  local phase="$1" i secs logged
  [ "$phase" = running ] || [ -n "$PP_RESULT_PATH" ] || return 1
  {
    for ((i=1; i<=PP_TOTAL; i++)); do
      secs="${PP_SECS[$i]:-0}"
      [ "$i" != "$PP_CUR" ] || secs=$(( SECONDS - PP_START[i] ))
      logged=""
      if [ -n "$PP_LOG_DIR" ]; then logged="${PP_START[$i]+logged}"; fi
      printf '%s\0' "${PP_IDS[$i]:-$i}" "${PP_STATUS[$i]:-ended-early}" "$secs" "$logged"
    done
  } | node --input-type=module -e '
import fs from "node:fs";
import path from "node:path";
import { spawnSync } from "node:child_process";
import { classify, logDir, logPath, requiredSteps, resultPath, validate, writeHistory } from "./tools/factory/lib/gate-result.mjs";

const [phase, baseRef, tested, startedAt, elapsed, runId, active, scope, dirtyAtStart] = process.argv.slice(1);
const git = (...args) => spawnSync("git", args, { encoding: "utf8", windowsHide: true, maxBuffer: 64 << 20 }).stdout ?? "";
const head = git("rev-parse", "--verify", "--quiet", "HEAD").trim() || "unknown";
const base = git("rev-parse", "--verify", "--quiet", "--end-of-options", `${baseRef}^{commit}`).trim();
const testedHead = tested || head;
const dirty = dirtyAtStart === "1" || Boolean(git("status", "--porcelain", "--untracked-files=no").trim());
const changed = base ? git("diff", "--no-renames", "--name-only", "-z", base, testedHead, "--").split("\0").filter(Boolean) : [];
const required = requiredSteps(changed);
const fields = fs.readFileSync(0, "utf8").split("\0");
const steps = [];
for (let i = 0; i < fields.length - 1; i += 4) {
  const [id, status, secs, logged] = fields.slice(i, i + 4);
  const index = String(steps.length + 1);
  steps.push({ id, status: index === active ? "ended-early" : status, secs: Number(secs), logFile: logged ? logPath(runId, index) : "" });
  if (id !== index) required.push(id);
}
const failed = steps.find((step) => step.status === "failed");
let failing = null;
if (failed) {
  const tail = failed.logFile && fs.existsSync(failed.logFile)
    ? fs.readFileSync(failed.logFile, "utf8").replace(/\r?\n$/, "").split(/\r?\n/).slice(-40)
    : [];
  failing = { step: failed.id, tail, class: classify(tail) };
}
let verdict = phase === "running" ? "running" : "uncertain";
if (phase === "final") {
  if (failing) verdict = "fail";
  else if (scope === "full" && !dirty && steps.every(({ status }) => status === "ok" || status === "na")) verdict = "pass";
}
const result = { schema: "1", head, base: base || baseRef || "unknown", testedHead, startedAt, secs: Number(elapsed), steps, failing, verdict, required, dirty, scope, runId };
if (phase === "ended-early") result.reason = phase;
const file = resultPath();
if (phase === "final" && steps.some(({ id }) => id === "post/10-impact.sh")) {
  try {
    const { preserveFacts } = await import("./tools/factory/lib/gate-impact.mjs");
    Object.assign(result, preserveFacts(file, result));
  } catch (err) { console.error(`prepush: warning: could not preserve gate facts: ${err.message}`); }
}
const errors = validate(result);
if (errors.length) throw new Error(errors.join(", "));
fs.mkdirSync(path.dirname(file), { recursive: true });
const temporary = `${file}.${runId}.tmp`;
try {
  fs.writeFileSync(temporary, `${JSON.stringify(result, null, 2)}\n`);
  fs.renameSync(temporary, file);
} finally {
  fs.rmSync(temporary, { force: true });
}
if (phase === "running") {
  const logs = logDir();
  fs.mkdirSync(logs, { recursive: true });
  fs.accessSync(logs, fs.constants.W_OK);
  try {
    const cutoff = Date.now() - 14 * 86400000;
    for (const entry of fs.readdirSync(logs, { withFileTypes: true })) {
      if (!entry.isFile() || !entry.name.endsWith(".log")) continue;
      const log = path.join(logs, entry.name);
      try {
        if (fs.statSync(log).mtimeMs < cutoff) fs.unlinkSync(log);
      } catch {} // Logs can disappear or be in use by another run.
    }
  } catch {} // Pruning is best effort.
  console.log(file.replaceAll("\\", "/"));
  console.log(logs.replaceAll("\\", "/"));
} else if (head !== "unknown") {
  try { writeHistory(result); }
  catch (err) { console.error(`prepush: could not archive gate result: ${err.message}`); }
}
' -- "$phase" "$base" "$PP_TESTED_HEAD" "$PP_STARTED_AT" "$(( SECONDS - PP_RUN_START ))" "$PP_RUN_ID" "$PP_CUR" "$PP_SCOPE" "$PP_DIRTY"
}

pp_result_init() {
  local paths file warning="could not initialize gate result; continuing without gate evidence."
  if ! command -v node >/dev/null 2>&1 || ! paths="$(pp_write_result running 2>/dev/null)"; then
    if file="$(git rev-parse --git-path factory/gate-result.json 2>/dev/null)" && [ -n "$file" ] && ! rm -f "$file" 2>/dev/null; then
      warning="could not initialize gate result or remove the previous result at $file."
    fi
    printf 'prepush: warning: %s\n' "$warning" >&2
    return 0
  fi
  PP_RESULT_PATH="${paths%%$'\n'*}"
  PP_LOG_DIR="${paths#*$'\n'}"
}

pp_post() {
  local hook first=$(( PP_TOTAL + 1 )) i LC_ALL=C
  local hooks=()
  for hook in tools/ci/prepush-post/*.sh; do
    if [ "${1:-}" = impact ]; then
      [ "$hook" = tools/ci/prepush-post/10-impact.sh ] && [ -f "$hook" ] || continue
    else
      [ -f "$hook" ] && [ -x "$hook" ] || continue
    fi
    hooks+=("$hook")
    PP_TOTAL=$(( PP_TOTAL + 1 ))
    PP_IDS[$PP_TOTAL]="post/${hook##*/}"
    PP_NAMES[$PP_TOTAL]="${PP_IDS[$PP_TOTAL]}"
  done
  for ((i=first; i<=PP_TOTAL; i++)); do
    hook="${hooks[$(( i - first ))]}"
    pp_begin "$i"
    if [ "${1:-}" = impact ]; then
      bash "$hook" || fail "prepush post-hook ${hook##*/}"
    else
      "$hook" || fail "prepush post-hook ${hook##*/}"
    fi
    pp_end
  done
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
#   PREPUSH_LOCK_WAIT_SECS      give up after this many seconds (default 2700; 0 = wait for ever)
#   PREPUSH_LOCK_PROGRESS_SECS  print who holds the lock this often while waiting (default 30)
#   PREPUSH_LOCK_STATE_DIR      the CI store folder whose locks/ folder holds the lock file (default: the agent's own)
# pp_lock_args fills PP_LOCK_ARGS (flags for `homestretch ci exclusive`) and PP_LOCK_WAIT_SECS. A value that is not a whole number is
# ignored with a line saying so.
PP_LOCK_ARGS=(); PP_LOCK_WAIT_SECS=2700
pp_lock_args() {
  local wait="${PREPUSH_LOCK_WAIT_SECS:-2700}" prog="${PREPUSH_LOCK_PROGRESS_SECS:-30}"
  case "$wait" in ''|*[!0-9]*) echo "prepush: PREPUSH_LOCK_WAIT_SECS='$wait' is not a whole number of seconds: using 2700" >&2; wait=2700 ;; esac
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
    ${PP_LOCK_WAIT_SECS}s for it (0 means no limit) and did not run the test. Nothing was removed (a lock whose holder was killed and left nothing running is released on its own).
    To go on: wait for the holder named above and run this again, or raise the limit:  PREPUSH_LOCK_WAIT_SECS=5400 bash tools/ci/prepush.sh
    If the message above says the lock looks stale, remove that one file with the command it printed, then run this again.
HINT
}
