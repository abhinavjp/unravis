package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// BL-710: the recorder's own updater starts this program as "update ... --for-marker <word>", and the helper only records what
// became of the attempt when that word reaches Manager.ForMarker. These tests fail if main stops parsing the flag into ForMarker, or
// if the name main parses differs from the one the updater passes.

func TestUpdateParsesForMarkerIntoTheManager(t *testing.T) {
	r := newRig(t)
	const word = "3f1c0d9a"
	// Not installed, so the update itself fails; the flag is parsed into the manager before it runs.
	if c, _, errs := r.do("update", "--json", blackbox.ForMarkerFlag, word); c == exitUsage {
		t.Fatalf("update rejected %s: %s", blackbox.ForMarkerFlag, errs)
	}
	if r.d.mgr.ForMarker != word {
		t.Fatalf("ForMarker = %q, want %q", r.d.mgr.ForMarker, word)
	}
}

func TestUpdateHelperArgsReachForMarker(t *testing.T) {
	dir := t.TempDir()
	// pending.json as the updater writes it just before it starts the helper.
	marker := `{"from":"1.4.0","to":"1.5.0","at":"2026-12-17T09:30:00Z"}`
	if err := os.WriteFile(filepath.Join(dir, "pending.json"), []byte(marker), 0o600); err != nil {
		t.Fatal(err)
	}
	args := blackbox.UpdateHelperArgs(dir, "ab0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcd")
	i := slices.Index(args, blackbox.ForMarkerFlag)
	if i < 0 || i+1 >= len(args) || args[i+1] == "" {
		t.Fatalf("the updater passes no marker word: %q", args)
	}
	word := args[i+1]

	r := newRig(t)
	if c, _, errs := r.do(args...); c == exitUsage {
		t.Fatalf("this program rejects the arguments the updater starts it with %q: %s", args, errs)
	}
	if r.d.mgr.ForMarker != word {
		t.Fatalf("started with %q, ForMarker = %q, want %q", args, r.d.mgr.ForMarker, word)
	}
}
