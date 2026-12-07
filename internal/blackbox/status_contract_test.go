package blackbox

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"
	"time"
)

// TestStatusDocHasNoRedisOrMongo pins what a remote Blackbox reports on /status. The fidelity gate treats "another server whose Blackbox
// reports a Redis or MongoDB problem" as a limit it cannot exercise (LIM-2) because no such field exists. The day the recorder sends one,
// this test fails on purpose: retire LIM-2 and build the other-server cards.
func TestStatusDocHasNoRedisOrMongo(t *testing.T) {
	now := time.Now()
	free := 50.0
	raw, err := json.Marshal(StatusDoc{FirstSample: &now, LastSample: &now, FreePercent: &free, Capabilities: []string{"x"}, Update: &UpdateStatus{}})
	if err != nil {
		t.Fatal(err)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(keys))
	for k := range keys {
		got = append(got, k)
	}
	sort.Strings(got)
	want := "bytes capabilities firstSample format freePercent files gaps host intervalSeconds keepDays lastSample manifestOK maxGB minFreePercent name probe run samples sql started state time update version writeOK"
	wantKeys := strings.Fields(want)
	sort.Strings(wantKeys)
	if strings.Join(got, " ") != strings.Join(wantKeys, " ") {
		t.Fatalf("the remote status document changed: a remote Blackbox now reports %v. If Redis or MongoDB facts are in it, retire LIM-2 in tools/prototypes/gates/blackbox-status/deviations.mjs and build the other-server cards; otherwise update this list.", got)
	}
}
