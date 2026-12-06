package ops

import (
	"testing"

	"api-audit-explorer/internal/clicore"
)

func TestCodeForGivesTheExitCodeTheSpecIntends(t *testing.T) {
	cases := []struct {
		name   string
		intent Intent
		code   clicore.Code
		exit   int
	}{
		{"denied", Denied, clicore.CodePermissionDenied, 4},
		{"locked", Locked, clicore.CodeCaseLocked, 4},
		{"not found", NotFound, clicore.CodeNotFound, 5},
		{"cut by a cap", CutByCap, clicore.CodeIncomplete, 7},
		{"busy", Busy, clicore.CodeIncomplete, 7},
		{"bad argument", BadArgument, clicore.CodeInvalidArgument, 2},
	}
	for _, c := range cases {
		if got := CodeFor(c.intent); got != c.code {
			t.Errorf("%s: code %s, want %s", c.name, got, c.code)
		}
		if got := clicore.ExitCode(CodeFor(c.intent)); got != c.exit {
			t.Errorf("%s: exit %d, want %d", c.name, got, c.exit)
		}
	}
	if got := clicore.ExitCode(CodeFor(Intent(0))); got != clicore.ExitInternal {
		t.Errorf("an unknown intent exits %d, want 1", got)
	}
}
