package logread

import (
	"encoding/json"
	"strings"
	"testing"
)

// WIN-1223-1: a profile path planted in a setup log never comes out of tail, search, the bundle or the ops route.
func TestWIN12231SetupLogProfilePathsMasked(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "setup-20261209-100000.log",
		"10:00:00 copy C:\\Users\\plantedone\\AppData\\Local\\x\n"+
			"10:00:01 copy C:/Users/plantedone/AppData\n"+
			"10:00:02 {\"dir\":\"C:\\\\Users\\\\plantedone\\\\x\"}\n"+
			"10:00:03 copy c:\\users\\PLANTE~1\\x and C:\\Users\\Planted Person\n"+
			"10:00:04 copy C:\\Users\\plantedone to C:\\Users\\plantedtwo\\x\n")
	// The other kinds are set to "no folder", so the bundle reads nothing of this PC's own logs.
	env := envWith(map[Kind]string{KindSetup: dir, KindApp: "", KindCrash: "", KindBlackbox: "", KindOpsAudit: "", KindKeeperAudit: ""})

	tail, err := Tail(env, RouteUser, Request{Kind: KindSetup}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := BuildBundle(env, RouteUser, 0, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(tail.Lines) != 5 || bundle.Tails[string(KindSetup)] == nil || len(bundle.Tails[string(KindSetup)].Lines) != 5 {
		t.Fatalf("lines not read: tail %d", len(tail.Lines))
	}
	for name, v := range map[string]any{"tail": tail, "bundle": bundle} {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.ToLower(string(b)), "plante") {
			t.Errorf("%s: a user name came out: %s", name, b)
		}
		if !strings.Contains(string(b), "%USERPROFILE%") {
			t.Errorf("%s: no mask: %s", name, b)
		}
	}
	found, err := Search(env, RouteUser, Request{Kind: KindSetup, Text: "plante"}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if found.Matched != 0 {
		t.Errorf("search finds the name in %d line(s)", found.Matched)
	}
}
