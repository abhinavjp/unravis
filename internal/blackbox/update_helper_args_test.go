package blackbox

import (
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// BL-710: the service updater's Apply must start the update helper with the word of the marker it wrote, or the helper never records
// a result and the feature is silently off. These tests drive Apply itself (applyUpdateHelper, as NewServiceUpdater wires it) with a
// recording start function, so nothing is launched and the tests run the same on Windows and elsewhere.

type startCall struct {
	path, sha string
	args      []string
}

func recordStart(calls *[]startCall) func(path, sha string, args ...string) error {
	return func(path, sha string, args ...string) error {
		*calls = append(*calls, startCall{path: path, sha: sha, args: slices.Clone(args)})
		return nil
	}
}

// flagValue returns the argument after name, and whether name is there with a value after it.
func flagValue(args []string, name string) (string, bool) {
	i := slices.Index(args, name)
	if i < 0 || i+1 >= len(args) {
		return "", false
	}
	return args[i+1], true
}

func TestApplyPassesForMarkerWithTheMarkerWord(t *testing.T) {
	prog := t.TempDir()
	p := pending{From: "1.4.0", To: "1.5.0", At: time.Date(2026, 12, 17, 9, 30, 0, 0, time.UTC)}
	bl710WriteMarker(t, prog, p)
	dir := bl710UpdatesDir(prog)

	var calls []startCall
	exe := filepath.Join(prog, "updates", "stage-1.5.0", programName)
	sha := "ab0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcd"
	if err := applyUpdateHelper(dir, recordStart(&calls))(exe, sha); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 {
		t.Fatalf("start called %d times, want 1", len(calls))
	}
	c := calls[0]
	if c.path != exe || c.sha != sha {
		t.Fatalf("started %q with %q, want %q with %q", c.path, c.sha, exe, sha)
	}
	// The literal is pinned on purpose: an old recorder starts the new program with this name, so renaming it breaks updates across
	// versions even when both sides of one build agree.
	if ForMarkerFlag != "--for-marker" {
		t.Fatalf("ForMarkerFlag = %q; the helper flag name is a contract between versions", ForMarkerFlag)
	}
	got, ok := flagValue(c.args, ForMarkerFlag)
	if !ok {
		t.Fatalf("Apply did not pass %s: %q", ForMarkerFlag, c.args)
	}
	if want := markerToken(p); got != want {
		t.Fatalf("Apply passed %s %q, want the marker's word %q", ForMarkerFlag, got, want)
	}
	if c.args[0] != "update" {
		t.Fatalf("helper command %q, want update", c.args[0])
	}
	if v, ok := flagValue(c.args, "--expect-sha256"); !ok || v != sha {
		t.Fatalf("Apply passed --expect-sha256 %q (%v), want %q", v, ok, sha)
	}
}

func TestApplyPassesNoForMarkerWithoutAReadableMarker(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "updates")
	var calls []startCall
	if err := applyUpdateHelper(dir, recordStart(&calls))(filepath.Join(dir, programName), "00"); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 {
		t.Fatalf("start called %d times, want 1", len(calls))
	}
	if slices.Contains(calls[0].args, ForMarkerFlag) {
		t.Fatalf("no marker on disk, yet Apply passed %s: %q", ForMarkerFlag, calls[0].args)
	}
}
