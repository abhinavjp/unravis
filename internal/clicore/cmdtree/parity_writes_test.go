package cmdtree

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// A dry run says so and shows the notice --yes confirms; a set names the fields, never their values.
func TestBL1069BL1071ParityTable(t *testing.T) {
	var b bytes.Buffer
	if err := parityTable(&b, json.RawMessage(`{"action":"cases.sampler.set","applied":false,"case":"c","intervalSec":15,"notice":"NOTICE"}`)); err != nil {
		t.Fatal(err)
	}
	if err := parityTable(&b, json.RawMessage(`{"action":"ledger.set","applied":true,"itemId":"0123456789ab","fields":["notes"]}`)); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Dry run, nothing was changed", "every 15 seconds", "NOTICE", "Done: ledger set, entry 0123456789ab, sets notes."} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("missing %q in %q", want, b.String())
		}
	}
}
