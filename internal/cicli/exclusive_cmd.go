package cicli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"api-audit-explorer/internal/localci"
)

// engineCommand preserves the homestretch "ci" prefix as well as the engine binary.
func engineCommand() []string {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	return append([]string{exe}, ChildPrefix...)
}

// cmdExclusive runs one command while it holds an exclusive resource of the PC, the same lock the agent's jobs take
// (.github/local-ci.yml): `unravis-ci exclusive desktop-first-instance -- go test ./cmd/audit-explorer`. A developer's own
// test run then waits for a CI job that uses the resource, and the job waits for it, instead of both fighting over the
// per-user first-instance name. The command's exit code is returned.
//
// The wait is visible and can be limited, so a person (or a script) can tell stuck from working: the first busy look prints a
// line, --progress-every (default 30s) repeats it with who holds the lock and how long this wait has taken, --max-wait ends the
// wait with exit code exitLockBusy and a message naming the holder, and --no-steal never removes a lock that may still be in use:
// a lock whose holder was killed (its process and everything it started are gone) is released, so a dead pid does not stop a
// run; one whose holder started a program that still runs is waited for, and one that is older than the hold limit while its
// process lives ends the wait, says the lock looks stale and prints the one command that would remove it.
func cmdExclusive(ctx context.Context, args []string, stdout, stderr io.Writer, environ []string) int {
	split := len(args)
	for i, a := range args {
		if a == "--" {
			split = i
			break
		}
	}
	if split == len(args) || split+1 == len(args) {
		_, _ = fmt.Fprintln(stderr, "exclusive: usage: "+EngineProg+" exclusive <resource> [--state DIR] -- <command> [args...]")
		return exitUsage
	}
	fs := flag.NewFlagSet("exclusive", flag.ContinueOnError)
	fs.SetOutput(stderr)
	state := fs.String("state", "", "the CI store folder (default: under LOCALAPPDATA)")
	maxWait := fs.Duration("max-wait", 0, "give up after waiting this long (0 = wait for ever)")
	every := fs.Duration("progress-every", 30*time.Second, "say who holds the lock this often while waiting (0 = once)")
	noSteal := fs.Bool("no-steal", false, "never remove a lock that may still be in use (a killed holder with nothing left running is still released)")
	pos, err := parseInterspersed(fs, args[:split])
	if err != nil || len(pos) != 1 {
		if err == nil {
			_, _ = fmt.Fprintln(stderr, "exclusive: name exactly one resource before --")
		}
		return exitUsage
	}
	dir := stateDirOf(*state, environ)
	resource := pos[0]
	release, err := localci.HoldExclusiveWith(ctx, resource, filepath.Join(dir, "locks"), localci.ExclusiveOptions{
		MaxWait: *maxWait, ProgressEvery: *every, KeepStale: *noSteal,
		OnWait: func(w localci.WaitInfo) { _, _ = fmt.Fprintln(stderr, waitLine(w)) },
		OnRelease: func(h localci.Holder) {
			_, _ = fmt.Fprintf(stderr, "exclusive: the holder of %q (pid %d) was killed and nothing it started is left: its lock was released.\n", resource, h.PID)
		},
	})
	if err != nil {
		var busy *localci.LockWaitError
		var stale *localci.StaleLockError
		switch {
		case errors.As(err, &busy):
			_, _ = fmt.Fprintf(stderr, "exclusive: GAVE UP waiting for %q after %s (the limit): %s.\n", resource, busy.Waited.Round(time.Second), busy.Describe())
			_, _ = fmt.Fprintln(stderr, "exclusive: it is not stuck, someone is using it. Wait for that run to finish and try again, or ask whoever owns it to stop it. Nothing was removed.")
			return exitLockBusy
		case errors.As(err, &stale):
			_, _ = fmt.Fprintf(stderr, "exclusive: the lock on %q looks STALE: %s (%s).\n", resource, stale.Describe(), stale.Reason)
			_, _ = fmt.Fprintln(stderr, "exclusive: nothing was removed. If you are sure that process is gone, remove the lock file yourself with this one command:")
			_, _ = fmt.Fprintf(stderr, "  rm -f \"%s\"\n", filepath.ToSlash(stale.LockFile))
			return exitLockBusy
		}
		_, _ = fmt.Fprintln(stderr, "exclusive:", err)
		return exitFailed
	}
	defer release()
	cmd := exec.CommandContext(ctx, args[split+1], args[split+2:]...) //nolint:gosec // winhide:ok interactive: runs in the caller's terminal with its stdin
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, stdout, stderr
	cmd.Env = environ
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode()
		}
		_, _ = fmt.Fprintln(stderr, "exclusive:", err)
		return exitFailed
	}
	return exitOK
}

// waitLine is the line printed when the resource is busy, first at once and then every --progress-every.
func waitLine(w localci.WaitInfo) string {
	limit := "no limit"
	if w.Limit > 0 {
		limit = "gives up at " + w.Limit.Round(time.Second).String()
	}
	return fmt.Sprintf("exclusive: waiting for %q, waited %s so far (%s): %s", w.Resource, w.Waited.Round(time.Second), limit, w.Describe())
}
