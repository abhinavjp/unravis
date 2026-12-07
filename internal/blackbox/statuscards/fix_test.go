package statuscards

import (
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// The fix steps and the service-start script lived only in the window; fix.go is now their Go source. These tests fail when the window copy
// (web/src/lib/copy/blackboxFixHelpCopy.ts, blackboxWhyCopy.ts) and fix.go differ.

func TestFixTextIsTheWindowsText(t *testing.T) {
	for _, steps := range [][]string{stepsGrant, stepsStopped, stepsRedis, stepsMongo} {
		wantIn(t, "copy/blackboxFixHelpCopy.ts", steps...)
	}
	// The script is a JavaScript string with \n escapes; compare it the way it is written there.
	wantIn(t, "copy/blackboxFixHelpCopy.ts", strings.ReplaceAll(stoppedScript, "\n", `\n`))
	for kind, steps := range adminSteps {
		if len(steps) == 0 {
			t.Errorf("no admin steps for %s", kind)
		}
		wantIn(t, "copy/blackboxWhyCopy.ts", steps...)
	}
}

func TestFixForGivesTheRecordersOwnScripts(t *testing.T) {
	want := map[string]string{KindSQL: blackbox.SQLGrantScript, KindRedis: blackbox.RedisAclScript(), KindMongo: blackbox.MongoAclScript()}
	for _, kind := range Kinds {
		f, err := FixFor(kind, "")
		if err != nil || f.Script != want[kind] || f.Kind != kind || len(f.Steps) != 3 {
			t.Errorf("%s: %v %+v", kind, err, f)
		}
		if strings.Contains(strings.ToLower(f.Script), "password") && !strings.Contains(f.Script, "PASTE_A_PASSWORD") && !strings.Contains(f.Script, "passwordPrompt") {
			t.Errorf("%s: the script mentions a password but holds neither a placeholder nor a prompt", kind)
		}
	}
	stopped, err := FixFor(KindSQL, WhyStopped)
	if err != nil || !strings.Contains(stopped.Script, "UnravisBlackboxSql") || stopped.Why != WhyStopped {
		t.Errorf("stopped script: %v %+v", err, stopped)
	}
	for _, bad := range [][2]string{{"oracle", ""}, {KindSQL, "later"}, {KindRedis, WhyStopped}, {KindMongo, WhyGrant}, {"", ""}} {
		if _, err := FixFor(bad[0], bad[1]); err != ErrUnknownFix {
			t.Errorf("%v: want ErrUnknownFix, got %v", bad, err)
		}
	}
}
