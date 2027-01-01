package server

import (
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// BL-763: a recorder too old to say why it does not update itself (such as rc.62) gets plain words and the step that cures it. One
// that reports its state keeps it, a newer one that says nothing is not guessed at, and a folder (no status) claims nothing.
func TestBL763OldRecorderSaysItIsTooOld(t *testing.T) {
	facts := func(version string, up *blackbox.UpdateStatus) *bbUpdate {
		f := (&blackboxHub{}).facts(&blackbox.Reading{Status: &blackbox.StatusDoc{Version: version, Update: up}}, nil)
		if f == nil {
			t.Fatal("no facts")
		}
		return f.Update
	}
	got := facts("0.1.0-rc.62", nil)
	if got == nil || got.State != "off" || got.Reason != blackbox.OffTooOld || !strings.Contains(got.Result, "too old") || !strings.Contains(got.Result, "unravis-blackbox update") {
		t.Fatalf("rc.62: %+v", got)
	}
	if got := facts("0.1.0-rc.62", &blackbox.UpdateStatus{State: "idle", Mode: "install"}); got == nil || got.State != "idle" {
		t.Errorf("an old recorder that does update itself: %+v", got)
	}
	for _, v := range []string{"0.1.0-rc.116", "0.1.0-rc.125", "dev", ""} {
		if got := facts(v, nil); got != nil {
			t.Errorf("%q: %+v", v, got)
		}
	}
	if f := (&blackboxHub{}).facts(&blackbox.Reading{Manifest: blackbox.Manifest{Version: "0.1.0-rc.62"}}, nil); f.Update != nil {
		t.Errorf("a folder: %+v", f.Update)
	}
}
