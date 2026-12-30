package cmdtree

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/update"
)

func TestAIReadableTurnOnSaysHowItEnded(t *testing.T) {
	old := aiReadableTurnOn
	t.Cleanup(func() { aiReadableTurnOn = old })
	for _, c := range []struct {
		result string
		ok     bool
		code   int
		words  string
	}{
		{update.TurnOnDone, true, 0, `"on": true`}, {"", false, 2, "not installed just for you"},
		{update.TurnOnCancelled, true, 4, "said yes in Windows"}, {update.TurnOnUpdate, true, 3, "newer Unravis"}, {update.TurnOnOffline, true, 3, "Could not download setup"},
		{update.TurnOnNoSetup, true, 3, "no setup program"}, {update.TurnOnBlocked, true, 3, "fix first"}, {update.TurnOnFailed, true, 1, "did not finish. Nothing changed"}, {update.TurnOnPartly, true, 1, "could not undo everything"},
	} {
		aiReadableTurnOn = func(context.Context, func(string) string) (string, bool, error) { return c.result, c.ok, nil }
		r := run(t, nil, "sources", "ai-readable", "turn-on", "-o", "json")
		if r.code != c.code || !strings.Contains(strings.ReplaceAll(r.out+r.err, `"on":true`, `"on": true`), c.words) {
			t.Errorf("%q: %+v", c.result, r)
		}
	}
}

// BL-1007: turning on for the PC starts a Windows prompt that ends in AI access being possible, so no AI door may name it. Only the page's
// route, the person's command and the setup program do.
func TestOnlyThePageAndThePersonsCommandTurnOnForThisPC(t *testing.T) {
	allowed := []string{"/internal/update/", "/cmd/unravis-setup/", "/internal/server/routes.go", "/internal/server/aireadable.go", "/internal/server/server.go", "/cmd/audit-explorer/main.go",
		"/internal/clicore/cmdtree/sources_aireadable_turnon.go"}
	root, seen := filepath.Join("..", "..", ".."), 0
	for _, dir := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			b, err := os.ReadFile(path) //nolint:gosec,nolintlint // a source file of this repository
			if err != nil {
				return err
			}
			slash := filepath.ToSlash(path)
			for _, name := range []string{"NewTurnOn", "RunForThisPC", "WithAITurnOn", "aiReadableTurnOn", "ai-readable/turn-on", "--for-this-pc"} {
				if !strings.Contains(string(b), name) {
					continue
				}
				seen++
				ok := false
				for _, a := range allowed {
					ok = ok || strings.Contains(slash, a)
				}
				if !ok && !strings.HasSuffix(slash, "/cmdtree/sources_aireadable.go") && !strings.HasSuffix(slash, "/cmdtree/run.go") {
					t.Errorf("%s names %s", slash, name)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if seen < 6 {
		t.Fatal("the scan found too little: the names changed", seen)
	}
}
