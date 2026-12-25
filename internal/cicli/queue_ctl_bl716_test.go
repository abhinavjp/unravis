package cicli

import (
	"path/filepath"
	"strings"
	"testing"
)

// BL-716 (a): a second "queue top" on the same request says that nothing changed.
func TestBL716QueueTopSaysWhenNothingChanged(t *testing.T) {
	dir, _, reqs := seedQueue(t)
	_, first, _ := cli(t, nil, "queue", "top", reqs[2].ID, "--state-dir", dir)
	code, again, errOut := cli(t, nil, "queue", "top", reqs[2].ID, "--state-dir", dir)
	if code != exitOK || strings.Contains(first, "already") || !strings.Contains(again, "already first in line, nothing changed") {
		t.Fatalf("top twice: %d first %q again %q %q", code, first, again, errOut)
	}
}

// BL-716 (b): pause, resume and top warn about a state folder that does not exist, and only then.
func TestBL716QueueCommandsNoteAMissingStateFolder(t *testing.T) {
	for _, args := range [][]string{{"queue", "pause"}, {"queue", "resume"}, {"queue", "top", "1"}} {
		dir := filepath.Join(t.TempDir(), "typo")
		_, _, errOut := cli(t, nil, append(args, "--state-dir", dir)...)
		if !strings.Contains(errOut, "does not exist (check --state-dir)") {
			t.Errorf("%v: no note: %q", args, errOut)
		}
	}
	dir, _, _ := seedQueue(t)
	if _, _, errOut := cli(t, nil, "queue", "pause", "--state-dir", dir); strings.Contains(errOut, "does not exist") {
		t.Errorf("note on an existing folder: %q", errOut)
	}
}

// BL-716 (c) and (d): the help of "queue list --json" says what paused counts and what an unset time reads as.
func TestBL716QueueListHelpDocumentsItsJSON(t *testing.T) {
	_, out, errOut := cli(t, nil, "queue", "list", "--help")
	help := out + errOut
	for _, want := range []string{"paused is true only for the PAUSE file", "0001-01-01T00:00:00Z until"} {
		if !strings.Contains(help, want) {
			t.Errorf("help lacks %q: %q", want, help)
		}
	}
}
