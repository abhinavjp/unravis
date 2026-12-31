package mcp

import (
	"strings"
	"testing"
)

func TestBL1046UpdateHistoryNewestFirstAndOneRelease(t *testing.T) {
	old := releaseNotesJSON
	t.Cleanup(func() { releaseNotesJSON = old })
	releaseNotesJSON = func() []byte {
		return []byte(`{"schema":1,"releases":[{"version":"0.1.0-rc.9","headline":"nine","changes":["c9"]},{"version":"0.1.0-rc.10","headline":"ten","highlights":[{"text":"h10"}],"changes":["c10"]}]}`)
	}
	rows, total, err := updateHistory("", 1)
	if err != nil || total != 2 || len(rows) != 1 || rows[0].Version != "0.1.0-rc.10" || rows[0].Highlights[0] != "h10" || rows[0].Changes != nil {
		t.Fatalf("newest: %+v %d %v", rows, total, err)
	}
	rows, _, err = updateHistory("rc.9", 0)
	if err != nil || len(rows) != 1 || rows[0].Headline != "nine" || strings.Join(rows[0].Changes, ",") != "c9" {
		t.Fatalf("one release: %+v %v", rows, err)
	}
	if _, _, err = updateHistory("rc.99", 0); err == nil {
		t.Fatal("an unknown release was accepted")
	}
}

func TestBL1046BundledReleaseNotesAreReadable(t *testing.T) {
	rows, total, err := updateHistory("", 0)
	if err != nil || len(rows) != upHistoryDefault || total < upHistoryDefault {
		t.Fatalf("bundled notes: %d of %d, %v", len(rows), total, err)
	}
}
